// Package pool manages PgBouncer connection pool configuration.
// It reads pool sizing parameters from the single config source and
// provides the GenerateIni function that produces pgbouncer.ini content.
//
// GenerateIni regenerates from scratch every boot — it has no skip-if-exists
// guard by design. Any persistent state across restarts (suppression mode,
// dynamic pool overrides) MUST live in its own storage, not in this file.
package pool

import (
	"fmt"
	"strings"

	"github.com/adam0888/Sentinelpool-/config"
)

// PoolConfig holds the computed PgBouncer pool parameters derived from
// the central config. Phase 2 dynamic sizing will replace the static
// values with live load-signal calculations.
type PoolConfig struct {
	DefaultPoolSize int
	MaxConnections   int
	ReservePoolSize  int
	PoolMode         string
}

// NewPoolConfig creates a PoolConfig from the central config. It is the
// single point where pool parameters are derived — there is no other
// location that computes pool sizes.
func NewPoolConfig(cfg *config.Config) *PoolConfig {
	return &PoolConfig{
		DefaultPoolSize: cfg.DefaultPoolSize,
		MaxConnections:   cfg.MaxConnections,
		ReservePoolSize:  cfg.ReservePoolSize,
		PoolMode:         "transaction",
	}
}

// GenerateIni produces a complete pgbouncer.ini configuration. It is
// regenerated from scratch on every call — no skip-if-exists guard.
// Persistent state (suppression mode, dynamic overrides) belongs in a
// separate store, not in the INI file content.
//
// Credentials for the [database] section are read from config.Config —
// there is no second credential source.
func GenerateIni(pc *PoolConfig, cfg *config.Config) string {
	var b strings.Builder

	b.WriteString("[pgbouncer]\n")
	b.WriteString(fmt.Sprintf("listen_addr = 0.0.0.0\n"))
	b.WriteString(fmt.Sprintf("listen_port = %s\n", cfg.PgBouncerAdminPort))
	b.WriteString(fmt.Sprintf("auth_type = md5\n"))
	b.WriteString(fmt.Sprintf("auth_file = /etc/pgbouncer/userlist.txt\n"))
	b.WriteString(fmt.Sprintf("admin_users = %s\n", cfg.PgBouncerAdminUser))
	b.WriteString(fmt.Sprintf("pool_mode = %s\n", pc.PoolMode))
	b.WriteString(fmt.Sprintf("default_pool_size = %d\n", pc.DefaultPoolSize))
	b.WriteString(fmt.Sprintf("max_client_conn = %d\n", pc.MaxConnections))
	b.WriteString(fmt.Sprintf("reserve_pool_size = %d\n", pc.ReservePoolSize))
	b.WriteString(fmt.Sprintf("max_db_connections = %d\n", pc.MaxConnections))
	b.WriteString("\n")

	// [database] section — credentials sourced from config, not hardcoded.
	b.WriteString("[databases]\n")
	b.WriteString(fmt.Sprintf(
		"* = host=%s port=%s dbname=%s\n",
		cfg.PgHost, cfg.PgPort, cfg.PgDatabase,
	))

	return b.String()
}
