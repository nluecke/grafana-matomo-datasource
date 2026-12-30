# Changelog

## 1.0.0 (2026-12-30)

First signed version, with the changes from the catalog review.

- Evolution of reports with a dimension: values outside the top rows of a single day were shown as 0,
  and the number of series changed which series were picked. The plugin now requests up to 100 rows per
  period, sorted by the first metric, and leaves a gap (with a notice) where a value may have been cut off.
- Site time zones work on servers without time zone files.
- Built with Go 1.27.5, `golang.org/x/net` 0.65.0 (security fixes).
- Development dependency `parse5` updated for a new advisory; it is not part of the plugin archive.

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
