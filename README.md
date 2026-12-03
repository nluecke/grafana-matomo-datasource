# Data source for Matomo – development

Grafana data source plugin (`nluecke-matomo-datasource`, Go backend) for Matomo On-Premise and Matomo
Cloud via the Matomo Reporting API. User documentation: [src/README.md](src/README.md) (shown in the
plugin catalog).

Published by Niklas Lücke ([nluecke](https://github.com/nluecke)). This is an independent project. It is not affiliated with, endorsed by or sponsored by InnoCraft Limited or the Matomo project. Matomo is a trade mark used by InnoCraft Limited.

## Repository layout

| Path            | Content                                                                                                                                                |
| --------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `pkg/matomo`    | Read-only Reporting API client: method allowlist (incl. bulk items), error detection, retries, bulk requests, response cache; `matomotest` fake server |
| `pkg/plugin`    | Queries (time model, query types, frames, bulk planning), resources for the editor, health check                                                       |
| `pkg/models`    | Settings model, validation and URL normalisation                                                                                                       |
| `src`           | Config, query, variable and annotation editors; bundled dashboard (`src/dashboards`)                                                                   |
| `tests`         | Playwright e2e tests against the dev stack                                                                                                             |
| `provisioning`  | Data sources and dashboards for the dev stack                                                                                                          |
| `scripts/dev`   | Headless Matomo install, synthetic seed (local and Cloud), live tracking, dashboard generator, Matomo 6 image                                          |
| `scripts/probe` | API probes from the feasibility spike (read-only against non-local targets)                                                                            |
| `docs`          | User guide (`docs/guide`), findings, measurements and design consequences                                                                              |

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

then starts Grafana OSS with the plugin, two provisioned datasources (`Matomo`, `Matomo Cloud`) and the
dashboard _Matomo Overview_.

| Service                       | URL                                    |
| ----------------------------- | -------------------------------------- |
| Grafana (anonymous admin)     | http://localhost:3000 (`GRAFANA_PORT`) |
| Matomo (`admin` / see `.env`) | http://localhost:8080 (`MATOMO_PORT`)  |

Other targets:

| Target                                   | Purpose                                                                                                    |
| ---------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| `make seed-live`                         | Track synthetic visits continuously (real-time panels, alert demo); `ARGS="--rate 20 --minutes 10"`        |
| `make pdc`                               | Grafana with a SOCKS5 proxy, as a PDC agent would route it; enable "Secure Socks Proxy" in the data source |
| `make dashboard`                         | Regenerate `src/dashboards/matomo-overview.json` from `scripts/dev/gen_dashboard.py`                       |
| `make matomo6`                           | Second Matomo with the 6.x pre-release on port 8086 (`.env.matomo6`), for token scopes                     |
| `make reseed`                            | Wipe Matomo and seed 90 days up to today (new tokens in `.env`)                                            |
| `make down` / `make clean` / `make logs` | Stop (keep data) / stop and delete data / follow logs                                                      |

`scripts/dev/seed_cloud.py --site ID` replays the same synthetic profile into a Matomo Cloud trial
through the bulk Tracking API (needs a write token in `MATOMO_CLOUD_SEED_TOKEN`).

## Tests

```bash
make test               # go test, typecheck, lint, jest
make e2e                # Playwright against the running dev stack
make test-integration   # health checks and all query types against the instances in .env / .env.matomo6
make security           # gosec and govulncheck as run by the plugin validator
```

Release archive and validation:

```bash
mage -v buildAll && npm run build
cp -r dist nluecke-matomo-datasource && zip -qr nluecke-matomo-datasource.zip nluecke-matomo-datasource
npx @grafana/plugin-validator@latest -sourceCodeUri file://$PWD nluecke-matomo-datasource.zip
```

## Further reading

- [src/README.md](src/README.md) and [docs/guide](docs/guide) – user documentation
- [docs/findings.md](docs/findings.md) – API behaviour, measurements and Go/No-Go
