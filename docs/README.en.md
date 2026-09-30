# Sentinel (English)

Sentinel is a compact, single-binary host telemetry console backed by DuckDB.
It collects CPU, memory, swap, disk, load, network, and disk I/O metrics; builds a
rolling statistical baseline; detects z-score anomalies; and evaluates
threshold alert rules. Optional Docker Engine telemetry adds per-container CPU,
memory working set, cumulative network counters, and PID counts.

The Go code is split into:

- `cmd/api`: executable entrypoint
- `internal/app`: lifecycle and graceful shutdown
- `internal/auth`: sessions, password hashing, CSRF, and login lockout
- `internal/config`: environment contract
- `internal/httpapi`: router, middleware, and handlers
- `internal/monitor`: collection, anomaly detection, and alert evaluation
- `internal/store`: DuckDB schema and queries
- `web`: embedded responsive UI

## First run

```bash
cp .env.example .env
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
- Session-bound CSRF token for state-changing requests
- bcrypt password hashing
- Persistent 15-minute lockout after five failed attempts per client IP,
  across all usernames; expired counters and successful sign-ins start fresh
- One in-flight login; excess concurrent requests receive `429` immediately
- Global password-check budget: burst of 10, refilling once every 3 seconds
  (20/minute sustained); this short-term budget resets on restart
- `Retry-After` on rate limits; hourly cleanup of expired attempts older than a day
- Password changes revoke all sessions
- Public `/healthz`; authenticated dashboard and API

Set `AUTH_COOKIE_SECURE=true` only when the browser reaches Sentinel over
HTTPS. Keep network deployments behind an HTTPS reverse proxy.

For a single trusted Nginx Proxy Manager hop, set `TRUST_PROXY_HEADERS=true`.
Otherwise all visitors share the proxy IP and its lockout. Sentinel reads the
rightmost `X-Forwarded-For` address appended by standard NPM, ignoring spoofable
prefixes. Only enable this when direct access is restricted to trusted callers.
With an additional CDN/proxy before NPM, verify trusted real-IP handling there
first; otherwise the CDN/proxy address is rate-limited instead of the visitor.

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
cp .env.example .env
chmod 600 .env
stat -c '%g' /var/run/docker.sock
# Edit .env: set ADMIN_PASSWORD, DOCKER_GID to the numeric stat output,
# AUTH_COOKIE_SECURE=true and AUTH_ALLOWED_ORIGINS to your HTTPS origin.
docker network inspect infra_net >/dev/null 2>&1 || docker network create infra_net
docker compose config --quiet
docker compose up -d --build
docker compose exec sentinel /app/sentinel healthcheck
```

Wait for the first collection before checking health. Configure the proxy to
forward to `sentinel:8000` over HTTP, with HTTPS on its public endpoint.
When direct access is restricted to the trusted proxy, set
`TRUST_PROXY_HEADERS=true` to use client IPs for login limits.

`DOCKER_GID` is a Compose setting, not an application setting. Set it from the
socket on the Linux server. The sample leaves it empty to avoid assuming a host
specific group ID. `SYSTEMD_UNITS` is also empty until you choose service names.


Compose exposes port `8000` only on the external `infra_net`; it does not
publish a host port. The container uses a read-only root filesystem, dropped
capabilities, no-new-privileges, and read-only host inspection mounts.

Container telemetry is disabled by default in configuration, but the current
Compose file mounts `docker.sock`. Direct socket access grants highly privileged
daemon access, including when mounted read-only. If using a restricted HTTP
proxy instead, remove the socket mount. No separate override file is included.
See [container metrics](container-metrics.md).

The header interval selector changes the actual Docker collection timer and
persists the selected `15s`, `30s`, `45s`, `1m`, or `2m` value in DuckDB.

## Updating configuration

After editing `.env`, run `docker compose up -d --build --force-recreate sentinel`.
A plain `docker compose restart` does not load updated environment values.
Persistent data lives in `./data`; stop Sentinel before making a database backup.

See the [Turkish quick start](../README.md), [environment reference](configuration.md),
and [Telegram guide](telegram.md) for all options.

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
outbound, and combined byte counters accumulated since the host booted. These
are host-wide interface counters and can include bridge, veth, and loopback
traffic, so they should not be treated as ISP billing measurements.
