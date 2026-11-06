#!/usr/bin/env python3
"""Probe response shapes: single vs multi period, flat, processed report, metadata, bulk."""
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import lib  # noqa: E402

SITE = os.environ.get("SITE", "1")


def show(title, r, n=500):
    print(f"\n## {title}\n{r.summary(0)}")
    try:
        d = r.json()
    except ValueError:
        print(lib.mask(r.body[:n]))
        return None
    print(lib.mask(json.dumps(d, ensure_ascii=False)[:n]))
    return d


def shape(d):
    if isinstance(d, dict):
        return f"dict({len(d)}) keys={list(d)[:4]}"
    if isinstance(d, list):
        return f"list({len(d)})" + (f" of {type(d[0]).__name__}" if d else "")
    return type(d).__name__


# --- VisitsSummary: single vs multi period
d = show("VisitsSummary.get day yesterday", lib.api("VisitsSummary.get", idSite=SITE, period="day", date="yesterday"))
d = show("VisitsSummary.get day last7", lib.api("VisitsSummary.get", idSite=SITE, period="day", date="last7"), 700)
print("shape:", shape(d))
d = show("VisitsSummary.get week last3", lib.api("VisitsSummary.get", idSite=SITE, period="week", date="last3"), 400)
print("shape:", shape(d))
d = show("VisitsSummary.get month range of dates", lib.api("VisitsSummary.get", idSite=SITE, period="month", date="2026-08-01,2026-11-05"), 400)
print("shape:", shape(d))
d = show("VisitsSummary.get range 90 days", lib.api("VisitsSummary.get", idSite=SITE, period="range", date="last90"), 400)
d = show("VisitsSummary.get day, two sites", lib.api("VisitsSummary.get", idSite="1,2", period="day", date="yesterday"), 300)
print("shape:", shape(d))
d = show("VisitsSummary.get day last3, two sites", lib.api("VisitsSummary.get", idSite="1,2", period="day", date="last3"), 300)
print("shape:", shape(d), "inner:", shape(next(iter(d.values()))) if isinstance(d, dict) else "")
d = show("VisitsSummary.get day, empty day (future)", lib.api("VisitsSummary.get", idSite=SITE, period="day", date="2027-01-01"), 300)
d = show("VisitsSummary.get day, before site creation", lib.api("VisitsSummary.get", idSite=SITE, period="day", date="2025-01-01"), 300)
d = show("VisitsSummary.get last3 with showColumns", lib.api("VisitsSummary.get", idSite=SITE, period="day", date="last3", showColumns="nb_visits,nb_uniq_visitors"), 300)

# --- Report with dimension
d = show("Actions.getPageUrls day yesterday (hierarchical)", lib.api("Actions.getPageUrls", idSite=SITE, period="day", date="yesterday"), 600)
print("shape:", shape(d), "row keys:", sorted(d[0].keys()) if isinstance(d, list) and d else "")
d = show("Actions.getPageUrls flat=1", lib.api("Actions.getPageUrls", idSite=SITE, period="day", date="yesterday", flat=1), 400)
print("shape:", shape(d), "row keys:", sorted(d[0].keys()) if isinstance(d, list) and d else "")
d = show("Actions.getPageUrls flat=1 last3", lib.api("Actions.getPageUrls", idSite=SITE, period="day", date="last3", flat=1, filter_limit=3), 400)
print("shape:", shape(d))
d = show("Referrers.getReferrerType day yesterday", lib.api("Referrers.getReferrerType", idSite=SITE, period="day", date="yesterday"), 500)
d = show("UserCountry.getCountry month", lib.api("UserCountry.getCountry", idSite=SITE, period="month", date="today"), 500)
d = show("DevicesDetection.getType month", lib.api("DevicesDetection.getType", idSite=SITE, period="month", date="today"), 400)
d = show("Goals.get day last3", lib.api("Goals.get", idSite=SITE, period="day", date="last3"), 400)
d = show("Referrers.getCampaigns month", lib.api("Referrers.getCampaigns", idSite=SITE, period="month", date="today"), 400)
d = show("Actions.getPageUrls default limit (range 90d, flat)", lib.api("Actions.getPageUrls", idSite=SITE, period="range", date="last90", flat=1), 100)
print("rows:", len(d) if isinstance(d, list) else shape(d))
d = show("Actions.getPageUrls filter_limit=-1 (range 90d, flat)", lib.api("Actions.getPageUrls", idSite=SITE, period="range", date="last90", flat=1, filter_limit=-1), 100)
print("rows:", len(d) if isinstance(d, list) else shape(d))

# --- Processed report
d = show("API.getProcessedReport Referrers.getReferrerType day yesterday", lib.api("API.getProcessedReport", idSite=SITE, period="day", date="yesterday", apiModule="Referrers", apiAction="getReferrerType"), 400)
if isinstance(d, dict):
    print("top keys:", list(d))
    print("metadata keys:", list(d.get("metadata", {})))
    print("columns:", d.get("columns"))
    print("first row:", json.dumps(d.get("reportData", [None])[0])[:300])
    print("first rowMetadata:", json.dumps((d.get("reportMetadata") or [None])[0])[:300])
d = show("API.getProcessedReport VisitsSummary.get day last3", lib.api("API.getProcessedReport", idSite=SITE, period="day", date="last3", apiModule="VisitsSummary", apiAction="get"), 300)
if isinstance(d, dict):
    print("reportData shape:", shape(d.get("reportData")))

# --- Metadata
r = lib.api("API.getReportMetadata", idSite=SITE, period="day", date="yesterday")
d = r.json()
print(f"\n## API.getReportMetadata: {r.summary(0)} reports={len(d)} bytes={len(r.body)}")
cats = {}
for rep in d:
    cats.setdefault(rep.get("category"), []).append(f"{rep.get('module')}.{rep.get('action')}" + (f"[{rep.get('parameters')}]" if rep.get("parameters") else ""))
for c, reps in cats.items():
    print(f"- {c}: {len(reps)}: {', '.join(reps[:6])}{' …' if len(reps) > 6 else ''}")
keys = set()
for rep in d:
    keys |= set(rep)
print("report keys:", sorted(keys))
sample = next((x for x in d if x.get("module") == "Referrers" and x.get("action") == "getReferrerType"), d[0])
print("sample:", json.dumps(sample, ensure_ascii=False)[:1200])
goal_reports = [x for x in d if x.get("module") == "Goals"]
print("goal reports:", [(x["action"], x.get("parameters"), x["name"]) for x in goal_reports][:8])

r = lib.api("API.getReportPagesMetadata", idSite=SITE)
d = r.json()
print(f"\n## API.getReportPagesMetadata: {r.summary(0)} pages={len(d) if isinstance(d, list) else shape(d)} bytes={len(r.body)}")
if isinstance(d, list) and d:
    print("page keys:", sorted(d[0]))
    print("first:", json.dumps({k: d[0][k] for k in ("uniqueId", "category", "subcategory") if k in d[0]}, ensure_ascii=False)[:300])

r = lib.api("API.getSegmentsMetadata", idSites=SITE)
d = r.json()
print(f"\n## API.getSegmentsMetadata: {r.summary(0)} segments={len(d)}")
print("keys:", sorted(d[0]))
print("sample:", [x["segment"] for x in d[:25]])
r = lib.api("API.getSuggestedValuesForSegment", idSite=SITE, segmentName="countryCode")
show("API.getSuggestedValuesForSegment countryCode", r, 300)
show("API.getSuggestedValuesForSegment pageUrl", lib.api("API.getSuggestedValuesForSegment", idSite=SITE, segmentName="pageUrl"), 300)
show("SegmentEditor.getAll", lib.api("SegmentEditor.getAll", idSite=SITE), 300)

# --- Row evolution
show("API.getRowEvolution Actions.getPageUrls day last7 (top rows)", lib.api("API.getRowEvolution", idSite=SITE, period="day", date="last7", apiModule="Actions", apiAction="getPageUrls"), 400)
show("API.getRowEvolution UserCountry.getCountry label=de", lib.api("API.getRowEvolution", idSite=SITE, period="day", date="last7", apiModule="UserCountry", apiAction="getCountry", label="Germany"), 500)

# --- Live
show("Live.getCounters lastMinutes=30", lib.api("Live.getCounters", idSite=SITE, lastMinutes=30))
show("Live.getCounters lastMinutes=1440", lib.api("Live.getCounters", idSite=SITE, lastMinutes=1440))
d = show("Live.getLastVisitsDetails filter_limit=1", lib.api("Live.getLastVisitsDetails", idSite=SITE, period="day", date="today", filter_limit=1), 200)
if isinstance(d, list) and d:
    print("visit keys:", sorted(d[0]))
    print("action keys:", sorted(d[0].get("actionDetails", [{}])[0]))

# --- Sites
d = show("SitesManager.getSitesWithAtLeastViewAccess", lib.api("SitesManager.getSitesWithAtLeastViewAccess"), 200)
if isinstance(d, list) and d:
    print("site keys:", sorted(d[0]))

# --- Bulk
def bulk(urls, token=None):
    return lib.request({"method": "API.getBulkRequest", **{f"urls[{i}]": u for i, u in enumerate(urls)}}, token=token)


show("bulk: 2 ok calls", bulk([
    f"method=VisitsSummary.get&idSite={SITE}&period=day&date=yesterday",
    f"method=Goals.get&idSite={SITE}&period=day&date=yesterday",
]), 600)
show("bulk: ok + unknown method + no access + invalid period", bulk([
    f"method=VisitsSummary.get&idSite={SITE}&period=day&date=yesterday",
    "method=VisitsSummary.getNope&idSite=1&period=day&date=yesterday",
    "method=VisitsSummary.get&idSite=3&period=day&date=yesterday",
    "method=VisitsSummary.get&idSite=1&period=hour&date=yesterday",
]), 900)
show("bulk: wrong token", bulk(["method=API.getMatomoVersion"], token="0" * 32), 300)
show("bulk: nested write (Annotations.add) with view token", bulk([
    "method=Annotations.add&idSite=1&date=2026-11-02&note=bulk-probe",
]), 300)
show("bulk: nested bulk", bulk(["method=API.getBulkRequest&urls[0]=method%3DAPI.getMatomoVersion"]), 300)
show("bulk: inner token_auth override (wrong)", bulk(["method=API.getMatomoVersion&token_auth=" + "0" * 32]), 300)
show("bulk: inner format=xml", bulk(["method=API.getMatomoVersion&format=xml"]), 300)

# clean up the bulk annotation if it was created
r = lib.api("Annotations.getAll", idSite=1, period="range", date="2026-10-01,2026-11-30")
for group in r.json():
    for a in group:
        if a.get("note") == "bulk-probe":
            print("cleanup:", lib.api("Annotations.delete", idSite=1, idNote=a["idNote"]).summary(80))
