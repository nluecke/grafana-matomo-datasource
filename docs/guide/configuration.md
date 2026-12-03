# Configuration

[Overview](../../src/README.md) · [Configuration](configuration.md) · [Query types](query-types.md) · [Troubleshooting](troubleshooting.md) · [Limitations](limitations.md)

## Token

Use a dedicated Matomo user for Grafana with **view** access to the sites Grafana should show
(_Administration → System → Users_). Log in as that user and create a token under
**Administration → Personal → Security → Auth tokens → Create new token**.

| Matomo                 | Token                                                                                                                                                                                                                                                                |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Matomo 6, Matomo Cloud | Tokens have an access level. Choose **View**; a view token cannot change anything, whatever rights its user has.                                                                                                                                                     |
| Matomo 5               | A token has all rights of its user, so the user should only have view access. Matomo 5 lets even a view user create and delete annotations through the API; the plugin never does, because it only calls read methods of report modules (also inside bulk requests). |

"Only allow secure requests" is supported: the plugin sends the token only in the POST body, never in
a URL. The health check notes when the token has more rights than needed.

## Data source settings

Add a data source of type **Matomo** under _Connections → Data sources_.

| Field                       | Description                                                                                                                                                                                                                    |
| --------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| URL                         | Root URL of Matomo, the address you open Matomo with: `https://<name>.matomo.cloud/`, `https://<host>/` or `https://<host>/<path-to-matomo>/`. `index.php` may be included. No user or password in the URL.                    |
| Token                       | The token created above. Stored encrypted, only used by the Grafana backend.                                                                                                                                                   |
| Default site ID             | Site preselected in new queries (`idSite`, shown in Matomo under _Websites → Manage_). Optional.                                                                                                                               |
| Skip TLS verify             | Do not verify the server certificate. For testing only.                                                                                                                                                                        |
| With CA cert / CA cert      | Verify against a custom CA, e.g. an internal PKI.                                                                                                                                                                              |
| Cache TTL (seconds)         | How long answers for periods that include today are cached. Default 300, range 0–86400, 0 disables the cache. Closed periods are cached for at least 6 hours, real-time counters for 30 seconds, the visit log for 60 seconds. |
| Timeout (seconds)           | Maximum time for one request to Matomo. Default 60, range 1–300. Raise it for large sites whose reports are archived on request.                                                                                               |
| Private data source connect | Grafana Cloud: reach an On-Premise Matomo on a private network through a PDC agent. Shown under _Additional settings_ when PDC is enabled for the stack.                                                                       |

**Save & test** calls `API.getMatomoVersion` and `SitesManager.getSitesWithAtLeastViewAccess` and reports
the Matomo version and the number of visible sites, or a specific message for a wrong URL, an invalid
token, a missing site, TLS or network problems.

## Provisioning

```yaml
apiVersion: 1
datasources:
  - name: Matomo
    type: nluecke-matomo-datasource
    access: proxy
    url: https://example.matomo.cloud/
    jsonData:
      defaultSiteId: 1
      cacheTtlSeconds: 300
      timeoutSeconds: 60
    secureJsonData:
      tokenAuth: ${MATOMO_TOKEN}
```

Further `jsonData` keys: `tlsSkipVerify`, `tlsAuthWithCACert` (with `secureJsonData.tlsCACert`),
`enableSecureSocksProxy`.

## Dashboard

The data source ships the dashboard **Matomo Overview** (_Dashboards_ tab of the data source). Pick the
site at the top. The panel links open the matching Matomo report for the dashboard's site and time
range; they use the URL configured in the data source (hidden variable `matomo_url`), so that URL must
also be reachable from the browser.
