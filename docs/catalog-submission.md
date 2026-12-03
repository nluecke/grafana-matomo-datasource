# Catalog submission – prepared texts

Fields for grafana.com → _My Plugins_ → _Submit New Plugin_, for release `v0.9.1` (2026-12-03). For a
later 0.9.x release, replace version, checksum and commit.

- **Plugin ID:** `nluecke-matomo-datasource`
- **Archive URL:** `https://github.com/nluecke/grafana-matomo-datasource/releases/download/v0.9.1/nluecke-matomo-datasource-0.9.1.zip`
- **SHA1:** `a464046cf2ccb6564612a8972e7ad43612b5713b`
- **Source code URL:** `https://github.com/nluecke/grafana-matomo-datasource/tree/v0.9.1` (commit `a069cfd5a9b378be399dee67d76d433f4c765068`)
- **Provenance:** build attestation for the archive (`gh attestation verify nluecke-matomo-datasource-0.9.1.zip --repo nluecke/grafana-matomo-datasource`)

## Testing guidance for reviewers

The plugin needs a Matomo instance with data. A complete local environment starts with one command:

```bash
git clone https://github.com/nluecke/grafana-matomo-datasource && cd grafana-matomo-datasource
make dev   # requires Docker, Go, Node.js, Python 3; first run about 5 minutes
```

`make dev` builds the plugin, starts Matomo 5 and MariaDB, installs Matomo headless, creates three
sites in different time zones, a goal and a view-only user with a token, imports 90 days of synthetic
visits and archives them, and starts Grafana on http://localhost:3000 with the data source and the
bundled dashboard "Matomo Overview" provisioned. `make seed-live` adds visits continuously for the
real-time panels.

Without the dev stack: any Matomo 5 or 6 (e.g. the official `matomo` Docker image) or a Matomo Cloud
trial. Create a user with view access, a token for it (Administration → Personal → Security → Auth
tokens), and configure the data source with the Matomo root URL and the token.

## Notes for the review

- Backend plugin (Go). The Matomo client only calls read methods (`Module.get*`) of report modules plus
  a few listed methods; every call inside `API.getBulkRequest` is checked as well. Enforced and tested
  in `pkg/matomo/allowlist.go`. On Matomo 5 even a view token may create annotations through the API,
  so this allowlist is what keeps the plugin read-only.
- The token is sent only in the POST body, never in URLs or logs; error messages from Matomo are shown
  only when they do not look internal.
- Private Data Source Connect is supported through the SDK HTTP client and was tested locally with a
  SOCKS5 proxy (`make pdc`).
- The visit log hides personal data (IP address, visitor and user IDs, region, city) unless the user
  adds those columns.
- Tested against Matomo 5.14.2, 6.x (pre-release, token scopes) and Matomo Cloud; Grafana 13.2 and 13.3
  (e2e in CI against 13.2.6, 13.3.1 and nightly).
- Name, plugin ID and repository name use "Matomo" with written permission from InnoCraft Limited
  (legal@matomo.org, 2026-12-03; free, non-commercial integration). The plugin uses its own neutral
  logo, not Matomo's. Notice in README and catalog listing, as requested: "This is an independent project. It is not affiliated with, endorsed by or sponsored by InnoCraft Limited or the Matomo project. Matomo is a trade mark used by InnoCraft Limited."
