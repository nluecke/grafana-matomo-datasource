# Changelog

## 0.9.1 (2026-12-03)

First version for the catalog review (unsigned); 0.9.0 was not released.

- Development dependencies updated for new advisories (`cross-spawn`, `websocket-driver`, `ws`); none of
  them is part of the plugin archive.

## 0.9.0 (not released)

First feature set; 1.0.0 follows with the community signature after Grafana's approval.

- Data source for Matomo On-Premise (5.x, 6.x) and Matomo Cloud via the Reporting API: URL, token
  (sent only in the request body), default site, TLS, cache TTL, timeout, Private Data Source Connect;
  health check with specific messages.
- Query types: summary (totals of the time range), evolution (time series, optionally one series per
  dimension value), report (tables of any report from Matomo's report metadata), live (real-time
  counters), visits (visit log without personal data by default) and annotations.
- Site time zones, Matomo periods (day/week/month, range), unique visitors only where Matomo computes
  them, no summing of rates.
- Segments (saved or typed, with variables), template variables for sites, saved segments, segment
  values and the Matomo URL of the data source.
- Bulk requests, response cache, read-only method allowlist (also for every call inside bulk requests).
- Bundled dashboard "Matomo Overview".
