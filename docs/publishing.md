# Publishing checklist

Route to a signed plugin on Grafana Cloud: public catalog with a community signature, as for
`nluecke-n8n-datasource`. Grafana Cloud only installs plugins from the catalog; a private signature
(`--rootUrls`) would only help self-hosted Grafana.

Versioning: the plugin stays on **0.9.x** until Grafana has reviewed and approved it. Signing is only
possible after the approval, so the first signed release is **1.0.0** (no 1.0.1 right after 1.0.0 just
for the signature).

## Setup

- [x] Plugin ID `nluecke-matomo-datasource`, grafana.com organisation `nluecke` (the signing token must
      come from the organisation matching the first part of the plugin ID).
- [x] Repository [nluecke/grafana-matomo-datasource](https://github.com/nluecke/grafana-matomo-datasource), Apache-2.0, public since 2026-12-03.
- [x] Release workflow: tag `v*` → `grafana/plugin-actions/build-plugin` builds all platforms with Go
      1.27.4 (`GOTOOLCHAIN=local`), build provenance attestation, draft release. Signs only when the
      repository variable `SIGN_PLUGIN` is `true` (signing before approval fails with
      `409 Field is required: rootUrls`). Release tags are immutable: a failed release needs a new version.
- [x] Own neutral logo (`src/img/logo.svg`); publisher and InnoCraft's required notice in README and
      plugin description; screenshots from the synthetic seed stack only.
- [x] Validator (strict, with source): no errors; warnings only for links into the private repository
      and the missing signature (`docs/findings.md`, Phase 6).
- [x] Trademark: permission from legal@matomo.org on 2026-12-03 (name "Data source for Matomo", plugin
      ID, repository; no Matomo icon; free, non-commercial use only), see `docs/findings.md`.
- [ ] Access policy token in the grafana.com organisation `nluecke` (scope `plugins:write`), stored only
      as repository secret `GRAFANA_ACCESS_POLICY_TOKEN` (needed from 1.0.0 on).

## First release and submission (each step after approval)

1. [x] Make the repository public; then add the branch ruleset for `main` with the aggregate check
       `CI result` (rulesets need a public repository on the free plan).
2. [x] Changelog date, tag, release workflow, checks of the draft release (archive, `.sha1`,
       attestation: `gh attestation verify <zip> --repo nluecke/grafana-matomo-datasource`), publish.
       `v0.9.0` failed in the validator step (new npm advisories, no release); released as **0.9.1**
       on 2026-12-03.
3. [x] Validator against the release archive (image with osv-scanner, source at the tag): no errors,
       only "unsigned plugin" (2026-12-03).
4. [ ] grafana.com → _My Plugins_ → _Submit New Plugin_ with the texts from `docs/catalog-submission.md`.
5. [ ] Automated checks: fix findings in 0.9.x releases and update the submission.
6. [ ] Manual review: fix findings in 0.9.x releases.

## After approval

1. [ ] `gh variable set SIGN_PLUGIN --body true -R nluecke/grafana-matomo-datasource`.
2. [ ] Version 1.0.0 (changelog), tag `v1.0.0`, signed release; verify the signature in Grafana; submit
       the update.
3. [ ] Install from the catalog on a Grafana Cloud stack and test (Phase 7 matrix in `docs/findings.md`):
   - [ ] Matomo Cloud directly,
   - [ ] On-Premise Matomo on a private network through Private Data Source Connect (verified locally
         with `make pdc`),
   - [ ] the bundled dashboard from the data source's _Dashboards_ tab,
   - [ ] an alert rule "tracking stopped" (live, visits of the last 30 minutes = 0).

If Grafana asks for a commercial signature instead of a community one (Matomo Cloud is a commercial
product, Matomo itself is GPL open source), decide then.
