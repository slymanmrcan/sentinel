# Contributing to Sentinel

Thanks for helping improve Sentinel. A useful bug report can be as small as
a single missed sample, its timestamp, and the expected value.

- [Report a bug](https://github.com/slymanmrcan/sentinel/issues/new?template=bug_report.yml)
  or [suggest a feature](https://github.com/slymanmrcan/sentinel/issues/new?template=feature_request.yml).
- Use [private reporting](SECURITY.md) for security issues.
- For changes to authentication, data storage, the API, or host permissions,
  describe the compatibility and upgrade implications before implementing them.

## Development

Use the Go version in [go.mod](go.mod), a C/C++ toolchain for DuckDB, Make,
and a Node.js version with `node --test`. The dashboard is embedded by Go.
There is no JavaScript dependency installation step.

Fork the repository, clone your fork, and create a branch. From the project root run

```sh
make test
make build
```

For an interactive session, follow the [local preview](README.md#try-it-locally).
Use disposable data and test credentials. The native executable reads `.env`
from its working directory, opens the configured database, and can update the
admin password on startup. Keep production data and real notification tokens
out of tests.

## Where to work

| Area | Files |
| --- | --- |
| Startup and configuration | [cmd/api](cmd/api), [internal/app](internal/app), [internal/config](internal/config) |
| HTTP routes and sessions | [internal/httpapi](internal/httpapi), [internal/auth](internal/auth) |
| Host and container sampling | [internal/monitor](internal/monitor) |
| Storage and alerts | [internal/store](internal/store), [internal/notify](internal/notify) |
| Dashboard and browser tests | [web](web), [tests](tests) |

## Before opening a pull request

```sh
make check
go test -race ./...
make build
git diff --check
```

`make check` checks formatting, runs the Go and Node tests, and runs vet, lint,
and govulncheck. It requires network access for tool downloads and vulnerability
data. Use `make fmt` to format Go changes. For a faster dashboard check, run
`node --test tests/dashboard.test.cjs`.

Keep each pull request focused. Include a regression test when fixing a bug.
For metrics, describe the sampling interval, platform, and comparison source.
For dashboard changes, include a screenshot with simulated data. For deployment
changes, test a fresh installation and describe how an existing instance can
upgrade or roll back. State which checks you could not run.
