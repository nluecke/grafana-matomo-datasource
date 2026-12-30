# Limitations

[Overview](../../src/README.md) · [Configuration](configuration.md) · [Query types](query-types.md) · [Troubleshooting](troubleshooting.md) · [Limitations](limitations.md)

- **Resolution:** Matomo's smallest period is a day. Hourly distributions are reports
  (_Visits per hour in the site's timezone_, _Visits per local time_) and can be shown with the query
  type _Report_, not as a time series.
- **Unique visitors and users** are only computed for days, calendar weeks and calendar months
  (Matomo's defaults `enable_processing_unique_visitors_range` / `_year` = 0). They are not summed up
  from days by the plugin, as that would count returning visitors several times.
- **Rates and averages** per period in time series are values of that period; do not sum them in
  Grafana. Use the query type _Summary_ for the time range.
- **Time series per dimension value:** Matomo limits rows per period, not per time range. The plugin
  requests the top 100 rows of every period (fewer for ranges of more than 200 periods). A value
  outside of them has a gap in that period, with a notice, because its number is unknown; 0 means that
  Matomo has no row for it.
- **Archiving:** reports exist once Matomo has archived them. Instances without browser-triggered
  archiving, including Matomo Cloud, show new data and new segments only after the next archiving run.
- **Segments on Matomo Cloud** must be pre-processed (saved in Matomo's segment editor).
- **Visit log:** at most 100 visits per query; on Matomo Cloud 20 visits take about 2 seconds.
- **Annotations** are per day; Matomo stores no time of day.
- **Panel links** in the bundled dashboard use the data source URL; if Grafana reaches Matomo under an
  internal address, the links do not work in the browser.
- **Read-only:** writing to Matomo (annotations, goals, segments) is not supported by design.
