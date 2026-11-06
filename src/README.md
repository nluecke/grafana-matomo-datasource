# Matomo data source for Grafana

Brings web analytics from [Matomo](https://matomo.org/) into Grafana: reports, time series, period
totals and real-time visitors, for Matomo On-Premise and Matomo Cloud, through the Matomo
Reporting API.

> Community plugin. Not affiliated with or endorsed by InnoCraft Ltd or the Matomo project.
> "Matomo" is a trademark of InnoCraft Ltd.

**Status:** under development. This version provides the data source configuration and health
check; query types follow.

## Requirements

- Grafana 13.2 or later
- Matomo 5 or later (On-Premise) or Matomo Cloud
- A Matomo auth token (`token_auth`)

## Setup

1. In Matomo, create a dedicated user with **view** access to the sites you want to see in
   Grafana (Administration > System > Users).
2. Log in as that user and create a token under Administration > Personal > Security > Auth
   tokens. "Only allow secure requests" is supported and recommended.
   - **Matomo 6 and Matomo Cloud:** tokens have an access level; choose **view**.
   - **Matomo 5:** a token has all rights of its user. Matomo 5 lets even view users create
     annotations through the API, so the plugin enforces read-only access itself: it only
     calls read methods (`*.get*`) of reporting modules and checks every call inside bulk
     requests.
3. In Grafana, add the data source and enter
   - **URL**: the Matomo root URL, e.g. `https://<name>.matomo.cloud/` or
     `https://<host>/<path-to-matomo>/`
   - **Token**: the token from step 2
   - optionally a **Default site ID**
4. Click **Save & test**. The check reports the Matomo version, the number of visible sites,
   and a note if the token has more rights than needed.

The token is stored encrypted by Grafana, sent only in the POST body (never in a URL), and never
shown in health-check messages or logs.

## Archiving and data freshness

Matomo serves pre-processed reports ("archives"). Reports are usually built by a cron job
(`core:archive`); otherwise Matomo builds them when they are first requested. Reports for today
are rebuilt at most every 900 seconds by default.

- Archived reports load in milliseconds.
- Reports that are not archived yet (new segments, custom date ranges for page reports, data
  just re-imported) can take several seconds or longer on large sites the first time.
- Recommended: run `core:archive` by cron and mark segments used in dashboards as
  "pre-processed".

The plugin caches responses for periods that include today for the configured cache TTL
(default 300 seconds).

## Time zones

Matomo days are days in the **site's time zone**. The plugin maps the Grafana time range to the
site's dates and places each daily value at local midnight of the site, so daylight-saving days
are 23 or 25 hours long.

## Unique visitors and other non-additive metrics

Unique visitors, users, bounce rate and averages cannot be summed across days. Totals for a time
range are always taken from Matomo, never summed by the plugin. With Matomo's default
configuration, unique visitors and users are only available for days, weeks and months, not for
custom date ranges or years.

## Privacy

The visit log can contain personal data (IP addresses, visitor IDs, user IDs). Fields that
identify visitors are hidden by default.
