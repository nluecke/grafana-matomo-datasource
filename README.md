# Matomo data source for Grafana – development

Grafana data source plugin (`nluecke-matomo-datasource`, Go backend) for Matomo On-Premise and Matomo
Cloud via the Matomo Reporting API. User documentation: [src/README.md](src/README.md) (shown in the
plugin catalog).

Community project, not affiliated with or endorsed by InnoCraft Ltd or the Matomo project.

## Repository layout

| Path            | Content                                                                                                                 |
| --------------- | ----------------------------------------------------------------------------------------------------------------------- |
| `pkg/matomo`    | Read-only Reporting API client: method allowlist (incl. bulk items), error detection, retries; `matomotest` fake server |
| `pkg/plugin`    | Data source instance, health check                                                                                      |
| `pkg/models`    | Settings model, validation and URL normalisation                                                                        |
| `src`           | Config editor (query editor follows)                                                                                    |
| `provisioning`  | Datasources for the dev stack                                                                                           |
| `scripts/dev`   | Headless Matomo install (`bootstrap.sh`), synthetic access logs and import (`seed.sh`), Matomo 6 image                  |
| `scripts/probe` | API probes from the feasibility spike (read-only against non-local targets)                                             |
| `docs`          | Findings, measurements and design consequences                                                                          |

## Prerequisites

Go (version from `go.mod`), Node.js (see `.nvmrc`), Docker with Compose v2.24+, Python 3.

## Dev stack

```bash
cp .env.example .env    # optional: MATOMO_CLOUD_URL / MATOMO_CLOUD_TOKEN for a Matomo Cloud instance
make dev
```

`make dev` builds frontend and backend, starts Matomo 5 + MariaDB and, on a fresh instance,

1. runs the Matomo web installer headless (Matomo has no console installer) and downloads the
   DB-IP lite GeoIP database,
2. creates three sites in different time zones (Europe/Berlin, America/New_York, Asia/Kolkata),
   a goal, a view-only user `grafana` (sites 1 and 2) and tokens, written to `.env`,
3. imports 90 days of synthetic access logs (~150k pageviews) with Matomo's `import_logs.py` and
   runs `core:archive` (first run ≈ 5 minutes),

then starts Grafana OSS with the plugin and two provisioned datasources (`Matomo`, `Matomo Cloud`).

| Service                       | URL                                    |
| ----------------------------- | -------------------------------------- |
| Grafana (anonymous admin)     | http://localhost:3000 (`GRAFANA_PORT`) |
| Matomo (`admin` / see `.env`) | http://localhost:8080 (`MATOMO_PORT`)  |

Other targets: `make down` (keep data), `make clean` (delete data), `make reseed`, `make logs`,
`make matomo6` (second Matomo with the 6.x pre-release on port 8086, `.env.matomo6`).

## Tests

```bash
make test               # go test, typecheck, lint, jest
make e2e                # Playwright against the running dev stack
make test-integration   # health checks against the instances in .env / .env.matomo6
make security           # gosec and govulncheck as run by the plugin validator
```

Release archive and validation:

```bash
mage -v buildAll && npm run build
cp -r dist nluecke-matomo-datasource && zip -qr nluecke-matomo-datasource.zip nluecke-matomo-datasource
npx @grafana/plugin-validator@latest -sourceCodeUri file://$PWD nluecke-matomo-datasource.zip
```

## Further reading

- [docs/findings.md](docs/findings.md) – API behaviour, measurements and Go/No-Go
