package config

import (
	"os"
	"testing"
)

func TestNew_RequiresPassword(t *testing.T) {
	// Clear all required vars to ensure a clean test state.
	for _, k := range []string{
		"SENTINEL_PG_PASSWORD",
		"SENTINEL_PGBOUNCER_ADMIN_PASSWORD",
		"SENTINEL_PATRONI_URL",
	} {
		os.Unsetenv(k)
	}

	_, err := New()
	if err == nil {
		t.Fatal("expected error when SENTINEL_PG_PASSWORD is unset")
	}
}

func TestNew_SuccessWithAllRequired(t *testing.T) {
	os.Setenv("SENTINEL_PG_PASSWORD", "pgpass")
	os.Setenv("SENTINEL_PGBOUNCER_ADMIN_PASSWORD", "adminpass")
	os.Setenv("SENTINEL_PATRONI_URL", "http://localhost:8008")
	defer func() {
		os.Unsetenv("SENTINEL_PG_PASSWORD")
		os.Unsetenv("SENTINEL_PGBOUNCER_ADMIN_PASSWORD")
		os.Unsetenv("SENTINEL_PATRONI_URL")
	}()

	cfg, err := New()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.PgPassword != "pgpass" {
		t.Errorf("PgPassword = %q, want %q", cfg.PgPassword, "pgpass")
	}
	if cfg.PgBouncerAdminPassword != "adminpass" {
		t.Errorf("PgBouncerAdminPassword = %q, want %q", cfg.PgBouncerAdminPassword, "adminpass")
	}
	if cfg.PatroniURL != "http://localhost:8008" {
		t.Errorf("PatroniURL = %q, want %q", cfg.PatroniURL, "http://localhost:8008")
	}
}

func TestConfig_Defaults(t *testing.T) {
	os.Setenv("SENTINEL_PG_PASSWORD", "pgpass")
	os.Setenv("SENTINEL_PGBOUNCER_ADMIN_PASSWORD", "adminpass")
	os.Setenv("SENTINEL_PATRONI_URL", "http://localhost:8008")
	defer func() {
		os.Unsetenv("SENTINEL_PG_PASSWORD")
		os.Unsetenv("SENTINEL_PGBOUNCER_ADMIN_PASSWORD")
		os.Unsetenv("SENTINEL_PATRONI_URL")
	}()

	cfg, _ := New()
	if cfg.PgHost != "localhost" {
		t.Errorf("PgHost = %q, want %q", cfg.PgHost, "localhost")
	}
	if cfg.PgPort != "5432" {
		t.Errorf("PgPort = %q, want %q", cfg.PgPort, "5432")
	}
	if cfg.PgUser != "postgres" {
		t.Errorf("PgUser = %q, want %q", cfg.PgUser, "postgres")
	}
	if cfg.DefaultPoolSize != 20 {
		t.Errorf("DefaultPoolSize = %d, want %d", cfg.DefaultPoolSize, 20)
	}
}

func TestConfig_PgDSN(t *testing.T) {
	os.Setenv("SENTINEL_PG_PASSWORD", "secret")
	os.Setenv("SENTINEL_PGBOUNCER_ADMIN_PASSWORD", "adminpass")
	os.Setenv("SENTINEL_PATRONI_URL", "http://localhost:8008")
	defer func() {
		os.Unsetenv("SENTINEL_PG_PASSWORD")
		os.Unsetenv("SENTINEL_PGBOUNCER_ADMIN_PASSWORD")
		os.Unsetenv("SENTINEL_PATRONI_URL")
	}()

	cfg, _ := New()
	dsn := cfg.PgDSN()
	if dsn == "" {
		t.Fatal("PgDSN returned empty string")
	}
	// Verify the password is embedded in the DSN.
	wantSub := "password=secret"
	if !contains(dsn, wantSub) {
		t.Errorf("PgDSN does not contain %q: %s", wantSub, dsn)
	}
}

func TestConfig_PgBouncerAdminDSN(t *testing.T) {
	os.Setenv("SENTINEL_PG_PASSWORD", "pgpass")
	os.Setenv("SENTINEL_PGBOUNCER_ADMIN_PASSWORD", "adminsecret")
	os.Setenv("SENTINEL_PATRONI_URL", "http://localhost:8008")
	defer func() {
		os.Unsetenv("SENTINEL_PG_PASSWORD")
		os.Unsetenv("SENTINEL_PGBOUNCER_ADMIN_PASSWORD")
		os.Unsetenv("SENTINEL_PATRONI_URL")
	}()

	cfg, _ := New()
	dsn := cfg.PgBouncerAdminDSN()
	if dsn == "" {
		t.Fatal("PgBouncerAdminDSN returned empty string")
	}
	wantSub := "password=adminsecret"
	if !contains(dsn, wantSub) {
		t.Errorf("PgBouncerAdminDSN does not contain %q: %s", wantSub, dsn)
	}
}

func TestConfig_OverrideEnv(t *testing.T) {
	os.Setenv("SENTINEL_PG_PASSWORD", "pgpass")
	os.Setenv("SENTINEL_PGBOUNCER_ADMIN_PASSWORD", "adminpass")
	os.Setenv("SENTINEL_PATRONI_URL", "http://localhost:8008")
	os.Setenv("SENTINEL_PG_HOST", "pg.example.com")
	os.Setenv("SENTINEL_PG_PORT", "5433")
	defer func() {
		for _, k := range []string{
			"SENTINEL_PG_PASSWORD", "SENTINEL_PGBOUNCER_ADMIN_PASSWORD",
			"SENTINEL_PATRONI_URL", "SENTINEL_PG_HOST", "SENTINEL_PG_PORT",
		} {
			os.Unsetenv(k)
		}
	}()

	cfg, _ := New()
	if cfg.PgHost != "pg.example.com" {
		t.Errorf("PgHost = %q, want %q", cfg.PgHost, "pg.example.com")
	}
	if cfg.PgPort != "5433" {
		t.Errorf("PgPort = %q, want %q", cfg.PgPort, "5433")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && searchSubstring(s, sub)
}

func searchSubstring(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
