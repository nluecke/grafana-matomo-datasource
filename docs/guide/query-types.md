# Query types

[Overview](../../src/README.md) · [Configuration](configuration.md) · [Query types](query-types.md) · [Troubleshooting](troubleshooting.md) · [Limitations](limitations.md)

Every query has a **site** (a site ID or a dashboard variable such as `$site`) and, except annotations,
an optional **segment**.

| Type        | Matomo API                                     | Result                                                                                                                                                                                                       |
| ----------- | ---------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Summary     | report, one period                             | One row with the totals of the time range: stat panels, gauges, alerting. Only reports without a dimension (e.g. _Visits Summary_, _Goals_).                                                                 |
| Evolution   | report, `period=day/week/month` over the range | Time series. _Auto_ follows the panel interval (never finer than a day, coarser when there are too many points). Reports with a dimension give one series per value for the top _Series_ values.             |
| Report      | report, one period                             | Table with the dimension (`label`) and the metrics, top _Rows_ sorted by the first metric. _Flat_ flattens hierarchical reports such as page URLs.                                                           |
| Live        | `Live.getCounters`                             | Visits, actions, visitors and converted visits of the last _Minutes_ (1–2880), independent of archiving. Good for "tracking stopped" alerts.                                                                 |
| Visits      | `Live.getLastVisitsDetails`                    | Visit log of the time range, newest first, default 20 / max 100 visits. Columns without personal data by default; IP address, visitor ID, user ID, region and city only when added. Page columns are slower. |
| Annotations | `Annotations.getAll`                           | Matomo annotations as Grafana annotations at local midnight of the site, tagged `Matomo` (and `starred`). Option _Starred only_. Available in the dashboard's annotation settings.                           |

**Reports** come from the instance's `API.getReportMetadata`: every report Matomo offers for the site,
including goals (one entry per goal), ecommerce, custom dimensions and premium plugins. **Metrics** empty
means all metrics of the report.

## Periods

Summary and report use `day`, `week` or `month` when the time range is exactly one of them, also when
it ends today (_Today_, _This week_, _This month_, _… so far_, _Yesterday_, _Last month_); otherwise
`range`. Only `day`, `week` and `month` have unique visitors and users; for other ranges they are
omitted with a notice instead of showing a wrong value. Weeks start on Monday, as in Matomo.

## Segments

A saved segment from the list, or a definition such as `deviceType==smartphone;countryCode==de`
([Matomo segment reference](https://developer.matomo.org/api-reference/reporting-api-segmentation)).
Variables inside a definition are URL-encoded, e.g. `countryCode==$country`; a multi-value variable
becomes `de,at` (Matomo's OR). A segment that is only a variable (`$segment`) is inserted unchanged, for
variables that list saved segments.

## Template variables

Query variables with this data source list:

| Values         | Text / value              | Options                                                                                                  |
| -------------- | ------------------------- | -------------------------------------------------------------------------------------------------------- |
| Sites          | site name / site ID       |                                                                                                          |
| Saved segments | segment name / definition | Site (may be another variable)                                                                           |
| Segment values | value                     | Site, dimension (e.g. `countryCode`, `deviceType`). Matomo suggests up to 30 values of the last 60 days. |
| Matomo URL     | root URL of Matomo        | The URL configured in the data source, ending with `/`; for links into Matomo.                           |

## Requests to Matomo

All uncached queries of a panel are sent as one `API.getBulkRequest`; an error in one query does not
affect the others. The visit log is requested separately, as it is slow on large sites.
