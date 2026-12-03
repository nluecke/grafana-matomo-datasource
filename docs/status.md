# Status (2026-12-03)

legal@matomo.org answered on 2026-12-03 (see findings, Phase 7): name, ID and repository approved,
own logo, fixed notice. Ready to continue with the release steps. Details of every
finding: [findings.md](findings.md); release steps: [publishing.md](publishing.md).

## Done

| Phase                   | Result                                                                                                                                                                                                                                                | PRs           |
| ----------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------- |
| 1 Spike, Go/No-Go       | Go (2026-11-06): API fast enough with archives and cache, time zones mapped, On-Premise and Cloud behave the same; Cloud measurements with seeded data on 2026-11-20                                                                                  | –             |
| 2 Scaffold & config     | Settings, URL validation, config editor, health check with specific messages, CI, Dependabot, `make security`                                                                                                                                         | –             |
| 3 Backend queries       | Time model (site time zones, DST, periods), cache, query types summary/evolution/report/live/visits/annotations, resources, bulk requests, read-only allowlist incl. bulk items                                                                       | #22, #26      |
| 4 Frontend              | Query editor, variables (sites, saved segments, segment values), annotation editor, `onChange(undefined)` guarded                                                                                                                                     | #22, #25, #26 |
| 5 Dev stack & dashboard | `make dev`, `make seed-live`, `make pdc`, `make dashboard`; dashboard "Matomo Overview" (24 panels, links into Matomo); fixes found on the way (processed metrics for dimension reports, uniques for "This week/month", legends, `annotations: true`) | #27           |
| 6 Quality               | Validator without errors (warnings: links into the private repo, unsigned); catalog README, user guide `docs/guide/`, changelog, screenshots from the seed stack                                                                                      | #28           |
| Dependencies            | Go 1.27.4 (GO-2026-6859), all Dependabot updates bundled; `@stylistic/eslint-plugin` held at 5 (incompatible with `@grafana/eslint-config` 10)                                                                                                        | #23, #24      |

Tests: Go (`-race`), Jest 44, e2e 15 tests in CI against Grafana 13.2.6, 13.3.1 and nightly, integration
against Matomo 5.14.2, 6.1.0-b2 (local) and Matomo Cloud. `main` is green; no open PRs.

## Trademark answer applied (uncommitted, branch `chore/release-prep`)

- Display name in `plugin.json`: "Data source for Matomo" (Grafana's trademark policy discourages
  "Grafana" in product names, so no Grafana mark in the title).
- Plugin ID `nluecke-matomo-datasource` and repository `nluecke/grafana-matomo-datasource` unchanged.
- Own neutral logo stays; the Matomo icon would need separate written permission.
- Publisher and the exact notice from InnoCraft in `README.md`, `src/README.md`,
  `docs/catalog-submission.md`; shortened form in the `plugin.json` description.
- Permission covers the free, non-commercial plugin only; ask legal@matomo.org before commercialising.

## Next steps

1. ~~Apply the answer~~ done 2026-12-03.
2. Branch `chore/release-prep` (not committed yet): version 0.9.0, changelog, `docs/publishing.md`,
   `docs/catalog-submission.md`, Phase 7 matrix and this file → commit, PR, merge.
3. Make the repository public, add the branch ruleset with `CI result`.
4. Tag `v0.9.0` → release workflow → check archive and attestation → publish → validator against the
   archive → submit in the catalog (texts in `catalog-submission.md`). Target: before 2026-12-20.
5. Review findings → 0.9.x releases. After approval: `SIGN_PLUGIN=true`, signed **1.0.0**, Grafana Cloud
   tests (Matomo Cloud direct, On-Premise via PDC, dashboard, alert rule).

Every step that commits, publishes or submits needs Niklas's go.

## Other open points

- **Matomo Cloud trial** started about 2026-11-06 (21 days) → ends about 2026-11-27. Re-check Cloud
  correctness after the cron catch-up before then; afterwards the Cloud integration target fails (clear
  `MATOMO_CLOUD_URL` in `.env`). The Grafana Cloud test with Matomo Cloud later needs a new trial.
- Delete the Cloud **seed token** (write access) in Matomo Cloud if not done yet.
- Local dev stack was reseeded on 2026-11-20 (new local tokens in `.env`); it and the Matomo 6 stack are
  still running (`make down` / `make matomo6-down` to stop).
- Dependabot keeps opening PRs; bundle them as before.
