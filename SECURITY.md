# Security

## Report a vulnerability

[Submit a private security report](https://github.com/slymanmrcan/sentinel/security/advisories/new)
to the repository maintainers. Keep vulnerability details out of public issues,
pull requests, and discussions.

Include the affected commit, operating system, installation method, and the
smallest steps that reproduce the problem in an isolated environment. Explain
what access is required and what data or actions are exposed. Replace real host
names, process arguments, journal entries, and credentials with synthetic values.

Never attach a DuckDB file, a full Compose configuration, an `.env` file,
cookies, CSRF tokens, or Telegram credentials.

## Running Sentinel

- Put the dashboard behind HTTPS. Limit direct access to the application port
  and only trust forwarded headers from a proxy you control.
- Treat the database and its backups as sensitive. They include account and
  session data. Stop Sentinel before backing up the entire data directory.
- The [Compose deployment](docker-compose.yml) reads the host filesystem,
  process table, and device information. Review who can access the dashboard.
  Grant journal access only when needed.
- Keep Docker metrics disabled unless you can restrict the proxy to the
  [two required reads](docs/README.en.md#docker-metrics). Keep the dashboard
  out of the Docker group and avoid mounting the Docker socket, even read-only.

See the [deployment guide](docs/README.en.md) for setup and upgrade checks.
