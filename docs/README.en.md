# Running Sentinel

[Overview](../README.md) · [Configuration example](../.env.example) · [Security](../SECURITY.md) · [Türkçe](README.tr.md)

Use Docker Compose to monitor a Linux host. For a disposable preview without
host mounts, follow the [local quick start](../README.md#try-it-locally).
For an existing installation that ran as root, start with the
[upgrade checklist](#upgrade-from-a-root-based-installation).

## Install with Docker Compose

You need Docker Engine, Compose, and a reverse proxy that terminates HTTPS.
The production configuration exposes port `8000` on the external `infra_net`
network. It does not publish a host port. Limit membership of that network to
trusted containers.

### 1. Prepare a new installation

```sh
git clone https://github.com/slymanmrcan/sentinel.git
cd sentinel
test -f .env || cp .env.example .env
chmod 600 .env
test -e ./data || sudo install -d -m 0700 -o 65532 -g 65532 ./data
docker network inspect infra_net >/dev/null 2>&1 || docker network create infra_net
```

These IDs assume standard Linux Docker. If you use rootless Docker or user
namespace remapping, use the mapped host IDs for the directory. Check that the
IDs do not grant access to unrelated accounts or privileged groups.

### 2. Configure sign-in

Edit `.env` locally. Set `ADMIN_PASSWORD` to a unique password of at least
8 characters and no more than 72 bytes. Use your actual browser origin below,
including the scheme and any nonstandard port.

```dotenv
ADMIN_LOGIN=admin
AUTH_COOKIE_SECURE=true
AUTH_ALLOWED_ORIGINS=https://sentinel.example.com
TRUST_PROXY_HEADERS=false
```

**A nonempty `ADMIN_PASSWORD` resets the admin password on every start.**
After the first successful sign-in, clear the value and recreate the container
if you want dashboard password changes to survive a restart. To recover access,
set a new value temporarily. Check legacy `AUTH_PASSWORD` settings for native
installations. The native binary also accepts `ADMIN_EMAIL` and `AUTH_USER`
as fallback login names.

Leave proxy trust off unless only your trusted proxy can reach Sentinel and
you have verified its forwarded headers. With proxy trust on, Sentinel uses
the last `X-Forwarded-For` value for client IP and the first forwarded host
and protocol for origin checks. With trust off, users behind one proxy can
share a sign-in lockout.

### 3. Start and verify

Attach your reverse proxy to `infra_net`. Forward your HTTPS hostname to
`http://sentinel:8000` and redirect public HTTP requests to HTTPS.
Honor Sentinel's `Cache-Control` headers. The dashboard, sign-in page and API
use `no-store`. Only static files under `/assets/` have content-specific URLs
that browsers can reuse across deployments.

```sh
docker compose config --quiet
docker compose up -d --build
docker compose ps
```

Allow 30 seconds for the first sample. Then run

```sh
docker compose exec sentinel /app/sentinel healthcheck
```

Sign in and check that the host timestamp advances. The public `GET /healthz`
checks database availability and host collection freshness. An optional integration
can be unavailable even when this endpoint returns `200`.

## Optional monitoring

### Docker metrics

Provide a restricted HTTP(S) proxy that Sentinel can reach. Compose disables
direct socket access and does not install a proxy. Replace the example URL
with your own endpoint.

```dotenv
CONTAINER_METRICS_ENABLED=true
CONTAINER_API_URL=https://docker-metrics.example.com
CONTAINER_COLLECTION_INTERVAL=30s
```

Restrict access to Sentinel and allow only the following requests, including
their query parameters. Validate the container ID and deny all other paths
and methods.

- `GET /containers/json?all=true`
- `GET /containers/{id}/stats?stream=false&one-shot=true`

Sentinel does not follow redirects or send client certificates or authorization
headers. Do not put credentials, a query string, or a fragment in the URL.
Never expose an unprotected Docker daemon over TCP.

A missing proxy URL leaves host monitoring running and shows a warning under
**Containers**. CPU percentages need two samples. The dashboard saves the
selected interval (`15s`, `30s`, `45s`, `1m`, or `2m`) in DuckDB. A saved
selection overrides the environment value.

### Host interfaces and systemd

Linux selects hardware-backed interfaces by default. On a virtual server,
use `ip -br link` to find the correct names and set `NETWORK_INTERFACES`
explicitly if needed. Disk throughput counts whole hardware-backed disks,
excluding partitions and software layers.

Set a comma-separated list of service names to enable read-only checks.

```dotenv
SYSTEMD_UNITS=ssh.service,docker.service
SYSTEMD_LOG_LINES=8
```

Service status is cached for one minute. Journal entries load on demand.
If required, use the numeric output of `getent group systemd-journal | cut -d: -f3`
for `JOURNAL_GID`. Membership can grant read access to the entire journal.
Leave this unset when you do not need logs. Never use group 0 or the Docker group.

### Telegram

Start a conversation with your bot. Set `TELEGRAM_ENABLED=true`, the bot token
in `TELEGRAM_BOT_TOKEN`, and a numeric `TELEGRAM_CHAT_ID`. Set `TELEGRAM_TIMEZONE`
to your IANA time zone. Scheduled summaries default to `09:00,15:00,21:00`
in `Europe/Istanbul`. Set `TELEGRAM_SUMMARY_TIMES=` to disable summaries.
SSH failure monitoring also needs `TELEGRAM_SSH_ENABLED=true` and journal access.

Review the [threshold settings](../.env.example) before enabling notifications.
The dashboard test button sends a real message. The Telegram interface and
notification text currently include Turkish.

## Upgrade from a root-based installation

**Before stopping the old service**, record its image ID, configuration, and
data directory ownership. Check which disks, interfaces, containers, and
service logs you can see. Prepare the [Docker proxy](#docker-metrics) if needed.
`DOCKER_GID` is no longer used. Verify journal access and build the replacement
while the current container is still running.

```sh
docker inspect --format '{{.Image}}' sentinel
docker compose config --quiet
docker compose build sentinel
```

### DuckDB permission denied

If Sentinel cannot open `/data/metrics.db`, inspect the existing container
and the host directory before changing permissions.

```sh
docker inspect sentinel --format '{{.Config.User}} {{range .Mounts}}{{if eq .Destination "/data"}}{{.Source}} rw={{.RW}}{{end}}{{end}}'
sudo stat -c '%u:%g %a %n' ./data ./data/metrics.db
```

The new container runs as `65532:65532`. The old one may still run as root.
Use the following steps only for standard Linux Docker with a writable bind
mount of this project's dedicated `./data` directory. For rootless Docker or
user namespace remapping, determine the mapped host IDs first.

During a maintenance window, run `docker compose stop sentinel`. Back up the
entire `./data` directory with its permissions to a secure location outside
the repository. Check the backup before changing ownership. Keep any
[DuckDB write-ahead log](https://www.duckdb.org/docs/current/operations_manual/footprint_of_duckdb/files_created_by_duckdb)
for recovery.

```sh
(
  set -eu
  test -d ./data
  test ! -L ./data
  sudo test -f ./data/metrics.db
  sudo test ! -L ./data/metrics.db
  sudo chmod 0700 ./data
  sudo find ./data -maxdepth 1 -type f -links 1 \( -name metrics.db -o -name metrics.db.wal \) \
    -exec chmod 0600 {} + -exec chown 65532:65532 {} +
  sudo chown 65532:65532 ./data
)
```

After a successful repair, use `docker compose start sentinel` to restart
the existing container. When upgrading from the old image, use
`docker compose up -d --no-build sentinel` to apply the new build.

Check health, previous history, two fresh samples, and every enabled integration.
If you need to roll back, stop the new container and use the previous image,
Compose file, configuration, and original permissions. Keep the backup intact.

The container runs as `65532:65532` with a private PID namespace. Read-only
host mounts still expose readable files and sockets. The startup check rejects
access to standard Docker socket paths. Check any custom daemon paths and ACLs
separately. Some protected volumes and per-process port details may be hidden.

## Routine operations

| Task | Command or location |
| --- | --- |
| Apply changed environment settings | `docker compose up -d --force-recreate sentinel` |
| Inspect recent logs locally | `docker compose logs --tail=100 sentinel` |
| Check health | `docker compose exec sentinel /app/sentinel healthcheck` |
| Back up data | Stop Sentinel and copy the entire `./data` directory, including any WAL files |

Compose keeps up to three 10 MB container logs. Recreating the container removes
its previous Docker logs. Metrics, anomalies, and alert events are retained for
30 days. System events are retained for seven days.

## Run the native binary

Use a fresh development checkout with Go, CGO, a C/C++ toolchain, and Make.
The binary listens on all interfaces on `PORT` (default `8000`). Use an
isolated environment with inbound access restricted.

```sh
make build
test -f .env || cp .env.example .env
chmod 600 .env
```

Set a unique `ADMIN_PASSWORD` in `.env`, then run `./bin/sentinel`. For local
HTTP, leave `AUTH_COOKIE_SECURE=false`. The native binary reads `.env` from
its working directory. Exported variables take precedence. `DB_PATH` defaults
to `metrics.db`. A native installation needs `systemctl` and `journalctl` on
the executable path for service checks.

## Authentication and API

Sessions use an opaque HttpOnly cookie with SameSite=Strict. The server stores
the token hash. Use the session's `csrf_token` in the `X-CSRF-Token` header
for authenticated writes. Password changes revoke all sessions for the account.
Signing out revokes only the current session. If the database cannot delete
a session, the running process rejects it in memory and retries at hourly
cleanup and graceful shutdown. An abrupt restart before a successful delete
can leave that session valid until expiry.

After five failed sign-ins, the client IP is locked for 15 minutes. Sentinel
allows one sign-in at a time. The global budget starts at ten attempts and
replenishes one every three seconds. Check `Retry-After` on a `429` response.

See the [HTTP API reference](api.md) for routes, history intervals, and exports.
