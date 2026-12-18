# Sentinel (English)

Sentinel is a compact, single-binary host telemetry console backed by DuckDB.
It collects CPU, memory, swap, disk, load, network, and disk I/O metrics; builds a
rolling statistical baseline; detects z-score anomalies; and evaluates
threshold alert rules. Optional Docker Engine telemetry adds per-container CPU,
memory working set, cumulative network counters, and PID counts.

![Sentinel dashboard showing one hour of simulated host metrics](dashboard.png)

The Go code is split into:

- `cmd/api`: executable entrypoint
- `internal/app`: lifecycle and graceful shutdown
- `internal/auth`: sessions, password hashing, CSRF, and login lockout
- `internal/config`: environment contract
- `internal/httpapi`: router, middleware, and handlers
- `internal/monitor`: collection, anomaly detection, and alert evaluation
- `internal/notify`: Telegram delivery, alert state and scheduled summaries
- `internal/store`: DuckDB schema and queries
- `web`: embedded responsive UI

## First run

Use an isolated development checkout with disposable data for this test.

```bash
test -f .env || cp .env.example .env
# Replace ADMIN_PASSWORD with a value of at least 8 characters.
make run
```

Open `http://localhost:8000`.

Sentinel creates and synchronizes the administrator from `ADMIN_LOGIN`,
`ADMIN_NAME`, and `ADMIN_PASSWORD`. This makes the environment values the
recovery/reset mechanism for an existing database. If `ADMIN_PASSWORD` remains
configured, a password changed from the account menu will return to the
environment value after restart.

Legacy `ADMIN_EMAIL`, `AUTH_USER`, and `AUTH_PASSWORD` values remain accepted
as fallbacks when the new variables are absent.

## Authentication and security

- Opaque server-side sessions; only the token hash is persisted
- HttpOnly, SameSite=Strict session cookie
- Session-bound CSRF token for authenticated writes
- bcrypt password hashing
- Persistent 15-minute lockout after five failed attempts per client IP,
  across all usernames; expired counters and successful sign-ins start fresh
- One in-flight login; excess concurrent requests receive `429` immediately
- Global password-check budget: burst of 10, refilling once every 3 seconds
  (20/minute sustained); this short-term budget resets on restart
- `Retry-After` on rate limits; hourly cleanup of expired attempts older than a day
- Password changes and session revocation commit together. Profile-only changes preserve sessions.
  [Session handling (Turkish)](assessment.md#s03-parola-değişimi-ve-oturum-iptali)
- Public `/healthz` and login. The dashboard and remaining API routes require a session.

Set `AUTH_COOKIE_SECURE=true` for HTTPS. Keep network deployments behind an HTTPS reverse proxy.

Enable `TRUST_PROXY_HEADERS` only after restricting access to the trusted
proxy and checking how it sets forwarded headers. Sentinel reads the final
`X-Forwarded-For` entry for the client IP. It uses the first forwarded host
and protocol for origin checks. Without proxy trust, visitors behind a single
proxy can share one IP lockout.
If a CDN sits in front of Nginx Proxy Manager, verify that the proxy
passes the actual client IP to Sentinel.

When the proxy rewrites the upstream Host header, set the public browser origin
explicitly:

```env
AUTH_COOKIE_SECURE=true
AUTH_ALLOWED_ORIGINS=https://sentinel.example.com
```

## Docker

Requirements: a Linux host, Docker Engine with Compose, and an HTTPS reverse
proxy on the shared Docker network. Go is only needed for native development.

```bash
test -f .env || cp .env.example .env
chmod 600 .env
test -e ./data || sudo install -d -m 0700 -o 65532 -g 65532 ./data
# Edit .env: set ADMIN_PASSWORD,
# AUTH_COOKIE_SECURE=true and AUTH_ALLOWED_ORIGINS to your HTTPS origin.
docker network inspect infra_net >/dev/null 2>&1 || docker network create infra_net
docker compose config --quiet
docker compose up -d --build
docker compose exec sentinel /app/sentinel healthcheck
```

Wait for the first collection before checking health. Configure the proxy to
forward to `sentinel:8000` over HTTP, with HTTPS on its public endpoint.
Check the proxy trust conditions above before enabling forwarded headers.

**Upgrading from a root-based installation** requires a maintenance window.
Before stopping Sentinel, check the proxy and journal settings below. Stop
Sentinel and back up the entire data directory with permissions. On standard
Linux Docker, use `sudo chown -R 65532:65532 ./data` and `sudo chmod 0700 ./data`
on the dedicated directory before starting the new image. Use the mapped host
IDs for user namespaces. Confirm two fresh samples and all enabled features.

Compose exposes port `8000` only on the external `infra_net`; it does not
publish a host port. The container uses a read-only root filesystem, dropped
capabilities, no-new-privileges, and read-only host inspection mounts.

Compose runs as `65532:65532` with a private PID namespace. It no longer uses
`DOCKER_GID` or a direct Docker socket mount. Container telemetry is opt-in.
Set `CONTAINER_METRICS_ENABLED=true` and `CONTAINER_API_URL` to an existing
restricted proxy allowing only the [two GET requests](container-metrics.md#docker-api-erişimi).
If the URL is missing, host collection continues and Containers shows a warning.

For service or SSH logs, set `JOURNAL_GID` to the numeric host `systemd-journal`
group ID if needed. Never use group 0 or the Docker group. The host root mount
is still required for disk discovery and systemd. Check socket permissions
including nonstandard daemon paths. Some protected mounts and port owners may
be unavailable to the unprivileged user.

The interval selector in **Containers** changes the Docker collection timer and
persists the selected `15s`, `30s`, `45s`, `1m`, or `2m` value in DuckDB.

## Updating configuration

After editing `.env`, run `docker compose up -d --build --force-recreate sentinel`.
A plain `docker compose restart` does not load updated environment values.
Docker keeps at most 3 × 10 MB of container logs; recreating the container
also removes its old logs.
Persistent data lives in `./data`; stop Sentinel before making a database backup.

See the [Turkish quick start](../README.md), [environment reference](configuration.md),
[Telegram guide](telegram.md), [production review](assessment.md) and
[task board](../KANBAN.md). The [development workflow](development.md) is in Turkish.

## Validation

```bash
make test
make vet
make build
docker compose config --quiet
```

CI also runs the race detector and builds the Docker image. Use the
[Linux validation checklist](linux-validation.md) for real host and cgroup
verification.

Metrics, anomalies, and alerts are retained for 30 days; system events for 7
days. Database files, `.env`, WAL files, and binaries are ignored by Git.

Optional systemd monitoring is configured with a comma-separated allowlist:

```env
SYSTEMD_UNITS=fail2ban.service,ssh.service,docker.service
SYSTEMD_LOG_LINES=8
```

The Services section reports active/failed state, enablement, the configured
restart policy, and restart count from a 60-second status cache. A bounded
recent journal excerpt is loaded on demand for one allowlisted unit. It is
read-only and exposes no service-control endpoint.

The network card shows live inbound/outbound throughput and the inbound,
outbound, and combined byte counters accumulated since the respective interface counters were last reset.
Linux defaults to hardware-backed interfaces. Set `NETWORK_INTERFACES` to
select specific interfaces, including virtual ones. If Linux cannot find
any hardware-backed interface and the list is empty, network data is unavailable.
Other platforms still default to all interfaces. Linux disk throughput counts
hardware-backed whole disks once, excluding partitions and software layers.
