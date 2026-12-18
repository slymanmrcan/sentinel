<p align="center">
  <img src="web/favicon.svg" width="64" alt="">
</p>

<h1 align="center">Sentinel</h1>

<p align="center">
  Self-hosted Linux monitoring in a single Go binary.
</p>

<p align="center">
  <a href="https://github.com/slymanmrcan/sentinel/actions/workflows/ci.yml"><img src="https://github.com/slymanmrcan/sentinel/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI on main"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/slymanmrcan/sentinel?logo=go&amp;logoColor=white" alt="Go version"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-4ee2c0" alt="MIT license"></a>
</p>

<p align="center">
  <a href="#try-it-locally">Quick start</a> ·
  <a href="docs/README.en.md">Deployment</a> ·
  <a href="docs/api.md">API</a> ·
  <a href="CONTRIBUTING.md">Contributing</a> ·
  <a href="SECURITY.md">Security</a> ·
  <a href="docs/README.tr.md">Türkçe</a>
</p>

Sentinel samples your server every 30 seconds and stores history locally in
DuckDB. Check a CPU spike against disk activity, find memory-heavy processes,
or see which containers are unhealthy. The dashboard and API ship together.

![Sentinel dashboard with one hour of simulated CPU, memory, and swap readings](docs/dashboard.png)

## What you can monitor

| View | What it shows |
| --- | --- |
| Host | CPU, load, memory, swap, filesystem capacity, disk I/O, and network traffic |
| History | Charts from one hour to seven days, rolling baselines, anomalies, and CSV exports |
| Inspector | Processes, listening ports, kernel version, and reboot status |
| Containers | Optional Docker inventory, health, CPU, memory, network counters, and PID counts |
| Services | Selected systemd units, restart counts, and recent journal entries |
| Alerts | Threshold events, optional Telegram notifications, and scheduled summaries |

## Try it locally

This disposable preview requires Docker and Bash. It binds to the loopback
interface and uses a temporary database. It shows what the container can see.
For full host metrics, use the [Linux deployment guide](docs/README.en.md#install-with-docker-compose).

```bash
git clone https://github.com/slymanmrcan/sentinel.git
cd sentinel
docker build -t sentinel:preview .
(
  read -rsp "Temporary admin password (8–72 ASCII characters): " ADMIN_PASSWORD
  echo
  export ADMIN_PASSWORD
  docker run --rm -p 127.0.0.1:8000:8000 --env ADMIN_PASSWORD sentinel:preview
)
```

Open [127.0.0.1:8000](http://127.0.0.1:8000) and sign in as `admin` with
the password you just entered. Allow 30 seconds for the first sample.
Press Ctrl+C to stop the preview and discard its data.

## Run on a server

The [Compose setup](docs/README.en.md#install-with-docker-compose) uses
a non-root user, a persistent `./data` directory, and an HTTPS reverse proxy.
Docker monitoring, systemd checks, and Telegram delivery are optional.
See the [configuration example](.env.example) for the available settings.

> [!IMPORTANT]
> **Upgrading from an older root-based installation?** Follow the
> [migration steps](docs/README.en.md#upgrade-from-a-root-based-installation)
> before recreating Sentinel. The database directory needs the right owner.
> Container metrics now require a restricted Docker API proxy.

## Build from source

Install Go as specified in [go.mod](go.mod), a C/C++ toolchain for DuckDB,
and Make. Run these commands from the repository root.

```sh
make build
make test
```

The binary is at `bin/sentinel`. Tests also require Node.js.
See the [native setup](docs/README.en.md#run-the-native-binary) for the first login
and the [contributor guide](CONTRIBUTING.md) for the test suite and project layout.

## Community

[Report a bug](https://github.com/slymanmrcan/sentinel/issues/new/choose),
[propose a change](CONTRIBUTING.md), or [report a vulnerability privately](SECURITY.md).
For installation instructions in Turkish, see the [Türkçe kurulum rehberi](docs/README.tr.md).

Sentinel is available under the [MIT license](LICENSE).
The embedded Chart.js distribution includes its [own license](web/vendor/chartjs.LICENSE.md).
