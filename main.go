// Package main is the SentinelPool entry point. It initializes the single
// config source, starts the Patroni poller, and manages the PgBouncer
// connection pool lifecycle.
//
// Credential architecture: this package calls config.New() exactly once
// on startup. Every downstream package (patroni, pool, and Phase 2
// load-signal collection) receives the same *config.Config pointer.
// There is no second credential source.
package main

import (
    "context"
    "database/sql"
    "fmt"
    "log"
    "os"
    "os/signal"
    "sync/atomic"
    "syscall"
    "time"

    "github.com/adam0888/Sentinelpool-/config"
    "github.com/adam0888/Sentinelpool-/engine"
    "github.com/adam0888/Sentinelpool-/patroni"
    "github.com/adam0888/Sentinelpool-/pool"
    "github.com/adam0888/Sentinelpool-/signals"

    _ "github.com/lib/pq"
)

func main() {
    // Single credential source: config.New() reads from the environment
    // and is the only place credentials enter the process.
    cfg, err := config.New()
    if err != nil {
        log.Fatalf("config: %v", err)
    }

    ctx, cancel := context.WithCancel(context.Background())
    defer cancel()

    // Pool configuration derived from the central config.
    poolCfg := pool.NewPoolConfig(cfg)

    // Generate and write pgbouncer.ini (regenerated fresh on every boot).
    iniContent := pool.GenerateIni(poolCfg, cfg)
    log.Printf("pgbouncer.ini:\n%s", iniContent)

    // PgBouncer admin connection — DSN sourced from config, not hardcoded.
    if err := verifyPgBouncerAdmin(ctx, cfg); err != nil {
        log.Printf("WARNING: PgBouncer admin connection check failed: %v", err)
    }

    // Patroni poller: goroutine+channel pattern per project convention.
    poller := patroni.NewPoller(cfg, 5*time.Second)
    poller.Start(ctx)
    defer poller.Shutdown()

    // Drain status channel (async per project pattern).
    go drainStatus(ctx, poller)

    // Load-signal collector: polls Patroni + Postgres every 1s, pushes
    // LoadSnapshots into a buffered channel. Follows the same
    // goroutine+channel pattern as the Patroni poller above.
    collector := signals.NewCollector(cfg, signals.DefaultCollectorInterval)
    collector.Start(ctx)
    defer collector.Shutdown()

    // Rolling window aggregator: 30 snapshots (30s at 1s poll rate).
    // Thread-safe data structure consumed by the decision engine (Phase 2).
    window := signals.NewWindow(signals.DefaultWindowSize)

    // Drain collector snapshots into the rolling window (async goroutine,
    // matching the project drain pattern).
    go drainCollector(ctx, collector, window)

    // Periodic load metrics logging (every 10s) for operational visibility.
    go logLoadMetrics(ctx, window, collector)

    // Decision engine: reads aggregated load signals from the rolling window
    // and adjusts PgBouncer pool sizes live via the admin console. Combines
    // dynamic pool sizing and failover awareness in a single control loop.
    eng, err := engine.New(cfg, window)
    if err != nil {
        log.Fatalf("engine: %v", err)
    }
    eng.Start(ctx)
    defer eng.Shutdown()

    log.Println("SentinelPool running. Press Ctrl+C to stop.")

    sig := make(chan os.Signal, 1)
    signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
    <-sig
    log.Println("Shutting down...")
}

// verifyPgBouncerAdmin attempts to connect to PgBouncer's admin console
// to verify connectivity at startup. Admin DSN is sourced from config.
func verifyPgBouncerAdmin(ctx context.Context, cfg *config.Config) error {
    dsn := cfg.PgBouncerAdminDSN()
    db, err := sql.Open("postgres", dsn)
    if err != nil {
        return fmt.Errorf("opening pgbouncer admin: %w", err)
    }
    defer db.Close()

    ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
    defer cancel()

    return db.PingContext(ctx)
}

// drainStatus reads from the poller's Status channel asynchronously.
// This follows the project-standard pattern: poll loop → buffered channel
// → async drain. In Phase 2, this will feed the load-signal aggregator.
func drainStatus(ctx context.Context, p *patroni.Poller) {
    for {
        select {
        case <-ctx.Done():
            return
        case status, ok := <-p.Status:
            if !ok {
                return
            }
            log.Printf("patroni role=%s state=%s", status.Role, status.State)
        case err, ok := <-p.Errors:
            if !ok {
                return
            }
            log.Printf("patroni poll error: %v", err)
        }
    }
}

// drainCollector reads LoadSnapshots from the collector's buffered channel
// and pushes them into the rolling window. This follows the project-standard
// async drain pattern: poll loop → buffered channel → drain goroutine.
// The window is the data sink — the decision engine (Phase 2) reads from it.
func drainCollector(ctx context.Context, c *signals.Collector, w *signals.Window) {
    for {
        select {
        case <-ctx.Done():
            return
        case snap, ok := <-c.Snapshots:
            if !ok {
                return
            }
            w.Push(snap)
        case err, ok := <-c.Errors:
            if !ok {
                return
            }
            log.Printf("load-signal collector error: %v", err)
        }
    }
}

// logLoadMetrics periodically logs aggregated load metrics for operational
// visibility. Runs every 10s, logging the rolling-window averages, p95,
// and current role. Also reports dropped snapshots if any.
func logLoadMetrics(ctx context.Context, w *signals.Window, c *signals.Collector) {
    ticker := time.NewTicker(10 * time.Second)
    defer ticker.Stop()

    for {
        select {
        case <-ctx.Done():
            return
        case <-ticker.C:
            avgActive := w.AvgActiveConns()
            avgTotal := w.AvgTotalConns()
            p95Active := w.P95ActiveConns()
            role := w.CurrentRole()
            dropped := atomic.LoadInt64(&c.DroppedSnapshots)

            log.Printf("load: active=%.1f avg_total=%.1f p95=%d role=%s window=%d dropped=%d",
                avgActive, avgTotal, p95Active, role, w.Len(), dropped)
        }
    }
}
