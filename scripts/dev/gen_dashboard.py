#!/usr/bin/env python3
"""Generates src/dashboards/matomo-overview.json (bundled with the plugin).

Rows follow Matomo's menu (visitors, acquisition, behaviour, goals, real time); each panel
links to the matching page in Matomo when the dashboard variable "Matomo URL" is set.
Run: make dashboard
"""
import json
import pathlib

DS = {"type": "nluecke-matomo-datasource", "uid": "${datasource}"}
OUT = pathlib.Path(__file__).resolve().parents[2] / "src" / "dashboards" / "matomo-overview.json"

_next_id = 0


def pid():
    global _next_id
    _next_id += 1
    return _next_id


def q(query_type, module=None, action=None, ref="A", **kw):
    base = {"refId": ref, "datasource": DS, "queryType": query_type, "siteId": "$site"}
    if module:
        base.update(module=module, action=action, reportId=f"{module}_{action}")
    base.update(kw)
    return base


def matomo_link(category, subcategory, title="Open in Matomo"):
    """Link to a Matomo report page for the dashboard's site and time range."""
    date = "${__from:date:YYYY-MM-DD},${__to:date:YYYY-MM-DD}"
    params = f"idSite=${{site}}&period=range&date={date}"
    url = (f"${{matomo_url}}index.php?module=CoreHome&action=index&{params}"
           f"#?{params}&category={category}&subcategory={subcategory}")
    return [{"title": title, "url": url, "targetBlank": True}]


def row(title, y):
    return {"type": "row", "id": pid(), "title": title, "collapsed": False,
            "gridPos": {"h": 1, "w": 24, "x": 0, "y": y}, "panels": []}


def stat(title, x, y, w, targets, unit=None, decimals=None, thresholds=None, description="",
         links=None, color_mode="value", no_value=None):
    # Units come from the data source (currency, seconds, percent) unless set here.
    defaults = {"color": {"mode": "thresholds"},
                "thresholds": {"mode": "absolute", "steps": thresholds or [{"color": "blue", "value": None}]}}
    if unit:
        defaults["unit"] = unit
    if decimals is not None:
        defaults["decimals"] = decimals
    if no_value:
        defaults["noValue"] = no_value
    return {
        "type": "stat", "id": pid(), "title": title, "description": description, "datasource": DS,
        "gridPos": {"h": 4, "w": w, "x": x, "y": y}, "targets": targets, "links": links or [],
        "fieldConfig": {"defaults": defaults, "overrides": []},
        "options": {"colorMode": color_mode, "graphMode": "none", "justifyMode": "auto", "textMode": "value",
                    "wideLayout": True, "showPercentChange": False,
                    "reduceOptions": {"calcs": ["lastNotNull"], "fields": "", "values": False}},
    }


def timeseries(title, x, y, w, h, targets, unit=None, draw="line", stack=False, description="",
               links=None, overrides=None):
    return {
        "type": "timeseries", "id": pid(), "title": title, "description": description, "datasource": DS,
        "gridPos": {"h": h, "w": w, "x": x, "y": y}, "targets": targets, "links": links or [],
        "fieldConfig": {
            "defaults": {
                **({"unit": unit} if unit else {}), "color": {"mode": "palette-classic"},
                "custom": {"drawStyle": draw, "fillOpacity": 70 if draw == "bars" else 10, "lineWidth": 2,
                           "stacking": {"mode": "normal" if stack else "none", "group": "A"},
                           "spanNulls": False, "showPoints": "auto", "axisSoftMin": 0},
            },
            "overrides": overrides or [],
        },
        "options": {"legend": {"displayMode": "list", "placement": "bottom", "showLegend": True},
                    "tooltip": {"mode": "multi", "sort": "desc"}},
    }


def table(title, x, y, w, h, targets, label="Label", description="", links=None, bar=None, overrides=None):
    ov = [{"matcher": {"id": "byName", "options": "label"}, "properties": [{"id": "displayName", "value": label}]}]
    if bar:
        ov.append({"matcher": {"id": "byName", "options": bar}, "properties": [
            {"id": "custom.cellOptions", "value": {"type": "gauge", "mode": "basic", "valueDisplayMode": "text"}},
            {"id": "color", "value": {"mode": "fixed", "fixedColor": "blue"}}]})
    return {
        "type": "table", "id": pid(), "title": title, "description": description, "datasource": DS,
        "gridPos": {"h": h, "w": w, "x": x, "y": y}, "targets": targets, "links": links or [],
        "fieldConfig": {"defaults": {"custom": {"align": "auto", "filterable": False}},
                        "overrides": ov + (overrides or [])},
        "options": {"showHeader": True, "cellHeight": "sm", "footer": {"show": False}},
    }


def piechart(title, x, y, w, h, targets, metric, description="", links=None):
    # Matomo lists every device type, also those without visits.
    hide_zero = {"id": "filterByValue", "options": {"type": "exclude", "match": "any", "filters": [
        {"fieldName": metric, "config": {"id": "lowerOrEqual", "options": {"value": 0}}}]}}
    return {
        "transformations": [hide_zero],
        "type": "piechart", "id": pid(), "title": title, "description": description, "datasource": DS,
        "gridPos": {"h": h, "w": w, "x": x, "y": y}, "targets": targets, "links": links or [],
        "fieldConfig": {"defaults": {"unit": "short", "color": {"mode": "palette-classic"}}, "overrides": []},
        "options": {"pieType": "donut", "displayLabels": ["percent"],
                    "legend": {"displayMode": "table", "placement": "right", "values": ["value", "percent"]},
                    "reduceOptions": {"calcs": ["lastNotNull"], "fields": f"/^{metric}$/", "values": True},
                    "tooltip": {"mode": "single"}},
    }


def display_names(names):
    return [{"matcher": {"id": "byName", "options": k}, "properties": [{"id": "displayName", "value": v}]}
            for k, v in names.items()]


VISITORS = matomo_link("General_Visitors", "General_Overview")
UNIQUES_HELP = ("Matomo computes unique visitors for a day, a calendar week or a calendar month only, "
                "e.g. Today, This week, This month or Last month. For other time ranges the tile stays empty.")

panels = []
y = 0

panels.append(row("Visitors", y)); y += 1
summary = {"module": "VisitsSummary", "action": "get"}
panels += [
    stat("Visits", 0, y, 4, [q("summary", **summary, metrics=["nb_visits"])], links=VISITORS),
    stat("Uniques", 4, y, 4, [q("summary", **summary, metrics=["nb_uniq_visitors"])],
         description=UNIQUES_HELP, links=VISITORS, no_value="Day, week or month only"),
    stat("Actions / visit", 8, y, 4, [q("summary", **summary, metrics=["nb_actions_per_visit"])],
         decimals=1, links=VISITORS),
    stat("Avg. duration", 12, y, 4, [q("summary", **summary, metrics=["avg_time_on_site"])],
         unit="s", links=VISITORS),
    stat("Bounce rate", 16, y, 4, [q("summary", **summary, metrics=["bounce_rate"])],
         unit="percentunit", decimals=1, links=VISITORS),
    stat("Live", 20, y, 4, [q("live", lastMinutes=30, metrics=["visits"])],
         color_mode="background", links=matomo_link("General_Visitors", "General_RealTime"),
         thresholds=[{"color": "red", "value": None}, {"color": "green", "value": 1}],
         description="Visits in the last 30 minutes. Red when no visit was tracked: a hint that tracking is broken. "
                     "Good for an alert rule."),
]
y += 4
panels += [
    timeseries("Visits and unique visitors", 0, y, 16, 8,
               [q("evolution", **summary, metrics=["nb_visits", "nb_uniq_visitors"])], links=VISITORS,
               overrides=display_names({"nb_visits": "Visits", "nb_uniq_visitors": "Unique visitors"}),
               description="Per day, week or month depending on the time range. Unique visitors are per period "
                           "and must not be added up."),
    timeseries("Bounce rate and actions per visit", 16, y, 8, 8,
               [q("evolution", **summary, metrics=["bounce_rate", "nb_actions_per_visit"])], links=VISITORS,
               overrides=display_names({"bounce_rate": "Bounce rate", "nb_actions_per_visit": "Actions per visit"}) + [
                   {"matcher": {"id": "byName", "options": "bounce_rate"}, "properties": [{"id": "unit", "value": "percentunit"}]},
                   {"matcher": {"id": "byName", "options": "nb_actions_per_visit"},
                    "properties": [{"id": "custom.axisPlacement", "value": "right"}]}]),
]
y += 8

panels.append(row("Acquisition", y)); y += 1
channels = {"module": "Referrers", "action": "getReferrerType"}
panels += [
    table("Channels", 0, y, 8, 8,
          [q("report", **channels, metrics=["nb_visits", "nb_actions", "bounce_rate", "nb_conversions"], limit=10)],
          label="Channel", bar="nb_visits", links=matomo_link("Referrers_Referrers", "Referrers_WidgetGetAll"),
          overrides=display_names({"nb_visits": "Visits", "nb_actions": "Actions", "bounce_rate": "Bounce rate",
                                   "nb_conversions": "Conversions"})),
    timeseries("Visits by channel", 8, y, 16, 8,
               [q("evolution", **channels, metrics=["nb_visits"], limit=5)], draw="bars", stack=True,
               links=matomo_link("Referrers_Referrers", "General_Overview")),
]
y += 8
panels += [
    table("Websites", 0, y, 12, 8,
          [q("report", "Referrers", "getWebsites", metrics=["nb_visits", "nb_actions"], limit=10)],
          label="Website", bar="nb_visits", links=matomo_link("Referrers_Referrers", "Referrers_SubmenuWebsitesOnly"),
          overrides=display_names({"nb_visits": "Visits", "nb_actions": "Actions"})),
    table("Campaigns", 12, y, 12, 8,
          [q("report", "Referrers", "getCampaigns", metrics=["nb_visits", "nb_conversions", "revenue"], limit=10)],
          label="Campaign", bar="nb_visits", links=matomo_link("Referrers_Referrers", "Referrers_Campaigns"),
          overrides=display_names({"nb_visits": "Visits", "nb_conversions": "Conversions", "revenue": "Revenue"})),
]
y += 8

panels.append(row("Behaviour", y)); y += 1
panels += [
    table("Top pages", 0, y, 12, 10,
          [q("report", "Actions", "getPageUrls", flat=True,
             metrics=["nb_hits", "nb_visits", "avg_time_on_page", "bounce_rate", "exit_rate"], limit=15)],
          label="Page", bar="nb_hits", links=matomo_link("General_Actions", "General_Pages"),
          overrides=display_names({"nb_hits": "Pageviews", "nb_visits": "Visits", "avg_time_on_page": "Avg. time",
                                   "bounce_rate": "Bounce rate", "exit_rate": "Exit rate"})),
    table("Entry pages", 12, y, 12, 10,
          [q("report", "Actions", "getEntryPageUrls", flat=True,
             metrics=["entry_nb_visits", "entry_bounce_count", "bounce_rate"], limit=15)],
          label="Page", bar="entry_nb_visits", links=matomo_link("General_Actions", "Actions_SubmenuPagesEntry"),
          overrides=display_names({"entry_nb_visits": "Entrances", "entry_bounce_count": "Bounces",
                                   "bounce_rate": "Bounce rate"})),
]
y += 10

panels.append(row("Audience", y)); y += 1
panels += [
    piechart("Device type", 0, y, 8, 8, [q("report", "DevicesDetection", "getType", metrics=["nb_visits"], limit=10)],
             "nb_visits", links=matomo_link("General_Visitors", "DevicesDetection_Devices")),
    table("Countries", 8, y, 8, 8, [q("report", "UserCountry", "getCountry", metrics=["nb_visits", "nb_conversions"], limit=10)],
          label="Country", bar="nb_visits", links=matomo_link("General_Visitors", "UserCountry_SubmenuLocations"),
          overrides=display_names({"nb_visits": "Visits", "nb_conversions": "Conversions"})),
    table("Browsers", 16, y, 8, 8, [q("report", "DevicesDetection", "getBrowsers", metrics=["nb_visits"], limit=10)],
          label="Browser", bar="nb_visits", links=matomo_link("General_Visitors", "DevicesDetection_Software"),
          overrides=display_names({"nb_visits": "Visits"})),
]
y += 8

panels.append(row("Goals", y)); y += 1
goals = {"module": "Goals", "action": "get"}
GOALS = matomo_link("Goals_Goals", "General_Overview")
panels += [
    stat("Conversions", 0, y, 4, [q("summary", **goals, metrics=["nb_conversions"])], links=GOALS),
    stat("Conversion rate", 4, y, 4, [q("summary", **goals, metrics=["conversion_rate"])],
         unit="percentunit", decimals=2, links=GOALS),
    stat("Revenue", 8, y, 4, [q("summary", **goals, metrics=["revenue"])], links=GOALS,
         description="In the site's currency."),
    timeseries("Conversions", 12, y, 12, 10, [q("evolution", **goals, metrics=["nb_conversions"])], draw="bars",
               links=GOALS, overrides=display_names({"nb_conversions": "Conversions"})),
]
y += 4
panels.append(table("Conversions by channel", 0, y, 12, 6,
                    [q("report", **channels, metrics=["nb_conversions", "revenue"], limit=5)],
                    label="Channel", bar="nb_conversions", links=GOALS,
                    overrides=display_names({"nb_conversions": "Conversions", "revenue": "Revenue"})))
y += 6

panels.append(row("Real time", y)); y += 1
LIVE = matomo_link("General_Visitors", "Live_VisitorLog")
live = stat("Last 30 minutes", 0, y, 8, [q("live", lastMinutes=30)], links=LIVE)
live["gridPos"]["h"] = 8
live["options"]["textMode"] = "value_and_name"
live["options"]["orientation"] = "horizontal"
live["fieldConfig"]["overrides"] = display_names(
    {"visits": "Visits", "actions": "Actions", "visitors": "Visitors", "visitsConverted": "Converted visits"})
panels += [
    live,
    table("Recent visits", 8, y, 16, 8, [q("visits", limit=20)], links=LIVE,
          description="The latest visits of the time range, without personal data. Add columns in the query editor."),
]
y += 8

dashboard = {
    "uid": "matomo-overview",
    "title": "Matomo Overview",
    "description": "Visitors, acquisition, behaviour, goals and real-time data of a Matomo site.",
    "tags": ["matomo", "web analytics"],
    "editable": True,
    "graphTooltip": 1,
    "time": {"from": "now/M", "to": "now"},
    "refresh": "",
    "schemaVersion": 41,
    "version": 1,
    "links": [],
    "annotations": {"list": [
        {"name": "Matomo annotations", "enable": True, "iconColor": "purple", "datasource": DS,
         "target": {"refId": "Anno", "queryType": "annotations", "siteId": "$site"}},
    ]},
    "templating": {"list": [
        {"name": "datasource", "label": "Matomo", "type": "datasource", "query": "nluecke-matomo-datasource",
         "current": {}, "hide": 0, "refresh": 1},
        {"name": "site", "label": "Site", "type": "query", "datasource": DS,
         "query": {"refId": "site", "type": "sites"}, "definition": "Sites",
         "current": {}, "refresh": 1, "sort": 0, "hide": 0},
        # Hidden: the Matomo URL of the selected data source, for the "Open in Matomo" links.
        {"name": "matomo_url", "label": "Matomo URL", "type": "query", "datasource": DS,
         "query": {"refId": "matomo_url", "type": "matomoUrl"}, "definition": "Matomo URL",
         "current": {}, "refresh": 1, "sort": 0, "hide": 2,
         "description": "Root URL of the selected data source, for the panel links."},
    ]},
    "panels": panels,
}

OUT.parent.mkdir(parents=True, exist_ok=True)
OUT.write_text(json.dumps(dashboard, indent=2) + "\n")
print(f"wrote {OUT.relative_to(OUT.parents[2])} with {len(panels)} panels")
