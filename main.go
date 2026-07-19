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
	"syscall"
	"time"

	"github.com/adam0888/Sentinelpool-/config"
	"github.com/adam0888/Sentinelpool-/patroni"
	"github.com/adam0888/Sentinelpool-/pool"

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
