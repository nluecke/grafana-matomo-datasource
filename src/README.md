# Data source for Matomo

Web analytics from [Matomo](https://matomo.org/) in Grafana, for **Matomo On-Premise** and
**Matomo Cloud**, through the Matomo Reporting API. A URL and a view token are all it needs: no
database access, no exporter.

- **Any Matomo report** chosen from the instance's own report metadata, including goals, ecommerce,
  custom dimensions and premium plugins, as tables
- **Time series** per day, week or month, also one series per page, country, channel, …
- **Totals of the time range** with correct unique visitors and rates, for stat panels and alerting
- **Real time**: visitors of the last minutes and the visit log
- **Matomo annotations** in Grafana panels
- **Segments**, saved or typed, and **template variables** for sites, segments and dimension values
- **Bundled dashboard** _Matomo Overview_

## Requirements

- Grafana 13.2 or later
- Matomo 5 or later, or Matomo Cloud
- Network access from Grafana to Matomo. Grafana Cloud reaches a Matomo on a private network through
  [Private Data Source Connect](https://grafana.com/docs/grafana-cloud/connect-externally-hosted/private-data-source-connect/).

## Get started

1. In Matomo, create a user with **view** access to the sites for Grafana. Log in as that user and open
   **Administration → Personal → Security → Auth tokens → Create new token**. On Matomo 6 and Matomo
   Cloud choose the access level **View**. "Only allow secure requests" is supported.
2. In Grafana, add a **Matomo** data source with the Matomo root URL (e.g. `https://<name>.matomo.cloud/`
   or `https://<host>/<path-to-matomo>/`) and the token. Optionally set a default site. Click
   **Save & test**.
3. On the data source's **Dashboards** tab, import **Matomo Overview**.

## Good to know

- **Data appears once Matomo has archived it.** Matomo serves pre-processed reports. On Matomo Cloud
  and on instances with browser-triggered archiving disabled, new data and new segments show up after
  the next archiving run; the real-time queries are not affected.
- **Segments on Matomo Cloud** must be saved in Matomo's segment editor as _pre-processed_; segments
  typed only in Grafana return zeros there. The plugin shows a hint when that happens.
- **Unique visitors and users** exist in Matomo for a day, a calendar week or a calendar month
  (including Grafana's _Today_, _This week_, _This month_ and _Last month_), not for other ranges.
  Rates and averages are never added up by the plugin; totals always come from Matomo.
- **Days are days in the site's time zone.** Daily values are placed at local midnight of the site.
- **Read-only:** the plugin only calls read methods of report modules, also inside bulk requests.
  On Matomo 5, where even a view token may create annotations, this allowlist is what keeps it
  read-only.
- **Privacy:** the visit log hides IP addresses, visitor and user IDs and the location below country
  unless you add those columns explicitly.

## Documentation

- [Configuration and provisioning](https://github.com/nluecke/grafana-matomo-datasource/blob/main/docs/guide/configuration.md)
- [Query types](https://github.com/nluecke/grafana-matomo-datasource/blob/main/docs/guide/query-types.md)
- [Troubleshooting](https://github.com/nluecke/grafana-matomo-datasource/blob/main/docs/guide/troubleshooting.md)
- [Limitations in detail](https://github.com/nluecke/grafana-matomo-datasource/blob/main/docs/guide/limitations.md)

---

Published by Niklas Lücke ([nluecke](https://github.com/nluecke)). This is an independent project. It is not affiliated with, endorsed by or sponsored by InnoCraft Limited or the Matomo project. Matomo is a trade mark used by InnoCraft Limited.

Report issues on
[GitHub](https://github.com/nluecke/grafana-matomo-datasource/issues).
