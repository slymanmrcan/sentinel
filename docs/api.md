# HTTP API

[Overview](../README.md) · [Deployment](README.en.md) · [Route definitions](../internal/httpapi/server.go) · [Türkçe](reference.md#api)

## Sign in and read a sample

1. Send `POST /api/auth/login` with a JSON object containing `login` and
   `password`. Use HTTPS for a deployed instance.
2. Keep the `sentinel_session` cookie in a cookie jar. The JSON response
   contains `user` and `csrf_token`. Do not log the response or cookie.
3. Send `GET /api/metrics/realtime` with the cookie. Check `ts` and
   `unavailable` before interpreting a reading. A missing reading can have
   a numeric placeholder of zero.
4. For authenticated `POST`, `PUT`, and `DELETE` requests, include the same
   session cookie and send the session's token in `X-CSRF-Token`. Browser
   requests must come from an allowed origin.

Use `Content-Type: application/json` for requests with JSON bodies.
Only the health check and sign-in routes below are public.

## Health and sessions

| Method | Path | Behavior |
| --- | --- | --- |
| GET | `/healthz` | Plain text `OK` with status 200, or 503 on database or collection failure |
| POST | `/api/auth/login` | Create a session |
| GET | `/api/auth/me` | Return the current user and CSRF token |
| POST | `/api/auth/logout` | Sign out of the current session |
| POST | `/api/auth/password` | Send `current_password` and `new_password`. Success revokes all sessions for the account |

A missing or expired session returns `401`. An invalid CSRF token or rejected
origin returns `403`. On `429`, wait for the interval in `Retry-After`.
See [session behavior](README.en.md#authentication-and-api) for lockout and
revocation details.

## Monitoring

| Method | Path | Data |
| --- | --- | --- |
| GET | `/api/metrics/realtime` | Latest host sample |
| GET | `/api/metrics/history` | Averages over the selected `range` |
| GET | `/api/metrics/summary` | Rolling baselines |
| GET | `/api/system/details` | Processes, listening ports, kernel, and reboot status |
| GET | `/api/system/services` | Status of the configured systemd units |
| GET | `/api/system/services/{unit}/logs` | Recent journal entries for one configured unit |
| GET | `/api/containers` | Latest container snapshot and its availability |
| PUT | `/api/containers/settings` | Save `interval_seconds` as 15, 30, 45, 60, or 120 |

For example, `GET /api/metrics/history?range=6h` returns one-minute averages.
The other ranges are `1h` (default, 10-second buckets), `24h` (five minutes)
and `7d` (30 minutes). Each timestamp marks the start of a bucket. A shorter
bucket does not increase the 30-second sampling frequency. Empty buckets
are omitted.

## Events and notifications

| Method | Path | Behavior |
| --- | --- | --- |
| GET | `/api/anomalies` | Up to 100 anomalies |
| GET | `/api/alerts/rules` | Alert rules and thresholds |
| GET | `/api/alerts/events` | Up to 100 alert events |
| GET | `/api/logs` | Up to 100 events, optionally filtered by `level` and `query` |
| POST | `/api/logs` | Add a `message` with optional `source` and `level` (`INFO`, `WARN`, `ERROR`) |
| DELETE | `/api/logs` | Clear event history and record the clear action |
| GET | `/api/notifications/telegram` | Delivery and queue status |
| POST | `/api/notifications/telegram/test` | Admin only. Queue a real test message. Check delivery separately after `202` |

## CSV downloads

| Method | Path | Scope |
| --- | --- | --- |
| GET | `/api/export/metrics.csv` | Seven days of 30-minute averages |
| GET | `/api/export/anomalies.csv` | Up to 500 anomalies |
| GET | `/api/export/alerts.csv` | Up to 500 alert events |
| GET | `/api/export/logs.csv` | Up to 500 events |
