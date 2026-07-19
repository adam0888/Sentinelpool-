package pool

import (
	"strings"
	"testing"

	"github.com/adam0888/Sentinelpool-/config"
)

func TestGenerateIni_HasRequiredSections(t *testing.T) {
	cfg := &config.Config{
		PgHost:                 "db.example.com",
		PgPort:                 "5432",
		PgDatabase:             "mydb",
		PgBouncerAdminUser:     "admin",
		PgBouncerAdminPort:     "6432",
	}
	pc := NewPoolConfig(cfg)

	ini := GenerateIni(pc, cfg)

	// Must have [pgbouncer] and [databases] sections.
	if !strings.Contains(ini, "[pgbouncer]") {
		t.Error("missing [pgbouncer] section")
	}
	if !strings.Contains(ini, "[databases]") {
		t.Error("missing [databases] section")
	}
}

func TestGenerateIni_ContainsPoolConfig(t *testing.T) {
	cfg := &config.Config{
		PgHost:             "localhost",
		PgPort:             "5432",
		PgDatabase:         "testdb",
		PgBouncerAdminUser: "pgbouncer",
		PgBouncerAdminPort: "6432",
		DefaultPoolSize:    25,
		MaxConnections:     200,
		ReservePoolSize:    10,
	}
	pc := NewPoolConfig(cfg)

	ini := GenerateIni(pc, cfg)

	if !strings.Contains(ini, "default_pool_size = 25") {
		t.Error("missing or wrong default_pool_size")
	}
	if !strings.Contains(ini, "max_client_conn = 200") {
		t.Error("missing or wrong max_client_conn")
	}
}

func TestGenerateIni_DatabaseSectionHasHost(t *testing.T) {
	cfg := &config.Config{
		PgHost:             "pg.internal",
		PgPort:             "5433",
		PgDatabase:         "appdb",
		PgBouncerAdminUser: "admin",
		PgBouncerAdminPort: "6432",
	}
	pc := NewPoolConfig(cfg)

	ini := GenerateIni(pc, cfg)

	expected := "* = host=pg.internal port=5433 dbname=appdb"
	if !strings.Contains(ini, expected) {
		t.Errorf("missing expected [databases] entry: %s", expected)
	}
}

func TestNewPoolConfig_UsesConfigDefaults(t *testing.T) {
	cfg := &config.Config{
		DefaultPoolSize: 30,
		MaxConnections:  150,
		ReservePoolSize: 8,
	}
	pc := NewPoolConfig(cfg)

	if pc.DefaultPoolSize != 30 {
		t.Errorf("DefaultPoolSize = %d, want 30", pc.DefaultPoolSize)
	}
	if pc.MaxConnections != 150 {
		t.Errorf("MaxConnections = %d, want 150", pc.MaxConnections)
	}
	if pc.PoolMode != "transaction" {
		t.Errorf("PoolMode = %q, want transaction", pc.PoolMode)
	}
}
