# SentinelPool

Intelligent, self-hosted connection pooling for Patroni-managed PostgreSQL.

## Architecture

SentinelPool has a single credential source: the `config` package. Every
component — Patroni health polling, PgBouncer admin connections, and Phase 2
load-signal collection — reads credentials from the same `*config.Config`
instance. There are no hardcoded passwords anywhere in the source tree.

## Quick Start

```bash
# Required: all three must be set.
export SENTINEL_PG_PASSWORD="your-postgres-password"
export SENTINEL_PGBOUNCER_ADMIN_PASSWORD="your-pgbouncer-admin-password"
export SENTINEL_PATRONI_URL="http://patroni-host:8008"

# Optional overrides (defaults shown).
export SENTINEL_PG_HOST="localhost"
export SENTINEL_PG_PORT="5432"
export SENTINEL_PG_USER="postgres"
export SENTINEL_PG_DATABASE="postgres"
export SENTINEL_PGBOUNCER_ADMIN_HOST="localhost"
export SENTINEL_PGBOUNCER_ADMIN_PORT="6432"
export SENTINEL_PGBOUNCER_ADMIN_USER="pgbouncer"

go build . && ./Sentinelpool-
```

## Environment Variables

| Variable | Required | Default | Description |
|---|---|---|---|
| `SENTINEL_PG_PASSWORD` | **Yes** | — | PostgreSQL password |
| `SENTINEL_PGBOUNCER_ADMIN_PASSWORD` | **Yes** | — | PgBouncer admin password |
| `SENTINEL_PATRONI_URL` | **Yes** | — | Patroni REST API URL |
| `SENTINEL_PG_HOST` | No | `localhost` | PostgreSQL host |
| `SENTINEL_PG_PORT` | No | `5432` | PostgreSQL port |
| `SENTINEL_PG_USER` | No | `postgres` | PostgreSQL user |
| `SENTINEL_PG_DATABASE` | No | `postgres` | PostgreSQL database |
| `SENTINEL_PGBOUNCER_ADMIN_HOST` | No | `localhost` | PgBouncer admin host |
| `SENTINEL_PGBOUNCER_ADMIN_PORT` | No | `6432` | PgBouncer admin port |
| `SENTINEL_PGBOUNCER_ADMIN_USER` | No | `pgbouncer` | PgBouncer admin user |

## Package Layout

- `config/` — Single credential source. `config.New()` reads environment variables
  and is the only constructor. Every package receives a `*config.Config` pointer.
- `patroni/` — Patroni REST API role/health polling (goroutine+channel pattern).
- `pool/` — PgBouncer pool configuration and `GenerateIni()`.
- `main.go` — Entry point. Initializes config once and wires everything together.

## Phase 2 Readiness

The config package is forward-compatible for Phase 2 load-signal collection:
import `config.New()` and use `cfg.PgDSN()` or `cfg.PgBouncerAdminDSN()` —
no new credential plumbing needed.
