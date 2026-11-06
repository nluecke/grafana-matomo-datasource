#!/usr/bin/env python3
"""Measure API response times for dashboard-typical queries.

warm  = archives exist (after core:archive, or a previous identical call)
cold  = archive computed on request; forced with a segment no one has requested before that
        still matches every visit (`referrerName!=probeN`, fresh N per run), so Matomo has to
        aggregate from the log tables.
"""
import os
import random
import statistics
import sys
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import lib  # noqa: E402

SITE = os.environ.get("SITE", "1")
RUNS = int(os.environ.get("RUNS", "3"))
rng = random.Random(time.time())


def fresh_segment():
    # unseen segment definition → no archive exists yet
    return f"referrerName!=probe{rng.randint(1, 10_000_000)}"


def fmt(ms):
    return "/".join(f"{x:.0f}" for x in ms) + f" ms (median {statistics.median(ms):.0f})"


def run(name, params, cold=False):
    times, last = [], None
    for _ in range(RUNS):
        p = dict(params)
        if cold:
            p["segment"] = fresh_segment() if "segment" not in params else params["segment"] + ";" + fresh_segment()
        last = lib.request(p)
        times.append(last.ms)
    status = "ERROR " + last.summary(160) if last.is_error else f"{len(last.body)} B"
    print(f"| {name} | {'cold' if cold else 'warm'} | {fmt(times)} | {status} |")


print(f"site {SITE}, {RUNS} runs each, target {lib.TARGET}\n")
print("| Query | Archive | Time | Result |\n| --- | --- | --- | --- |")
base = {"idSite": SITE}
q = {
    "VisitsSummary.get day last90": {"method": "VisitsSummary.get", "period": "day", "date": "last90"},
    "VisitsSummary.get week last13": {"method": "VisitsSummary.get", "period": "week", "date": "last13"},
    "VisitsSummary.get range last90": {"method": "VisitsSummary.get", "period": "range", "date": "last90"},
    "Actions.getPageUrls day last90 flat limit 10": {"method": "Actions.getPageUrls", "period": "day", "date": "last90", "flat": 1, "filter_limit": 10},
    "Actions.getPageUrls range last90 flat": {"method": "Actions.getPageUrls", "period": "range", "date": "last90", "flat": 1},
    "Referrers.getReferrerType range last90": {"method": "Referrers.getReferrerType", "period": "range", "date": "last90"},
    "UserCountry.getCountry month today": {"method": "UserCountry.getCountry", "period": "month", "date": "today"},
    "Goals.get day last90": {"method": "Goals.get", "period": "day", "date": "last90"},
    "API.getRowEvolution Actions.getPageUrls day last90": {"method": "API.getRowEvolution", "period": "day", "date": "last90", "apiModule": "Actions", "apiAction": "getPageUrls"},
}
for name, p in q.items():
    run(name, {**base, **p})
for name in ("VisitsSummary.get day last90", "VisitsSummary.get range last90", "Actions.getPageUrls range last90 flat"):
    run(name + " + new segment", {**base, **q[name]}, cold=True)
run("VisitsSummary.get day today", {**base, "method": "VisitsSummary.get", "period": "day", "date": "today"})
run("Live.getCounters 30 min", {**base, "method": "Live.getCounters", "lastMinutes": 30})
run("Live.getLastVisitsDetails limit 100", {**base, "method": "Live.getLastVisitsDetails", "period": "day", "date": "today", "filter_limit": 100})
run("API.getReportMetadata", {**base, "method": "API.getReportMetadata", "period": "day", "date": "yesterday"})
run("SitesManager.getSitesWithAtLeastViewAccess", {"method": "SitesManager.getSitesWithAtLeastViewAccess"})
bulk = {"method": "API.getBulkRequest", **{f"urls[{i}]": u for i, u in enumerate([
    f"method=VisitsSummary.get&idSite={SITE}&period=range&date=last90",
    f"method=Actions.getPageUrls&idSite={SITE}&period=range&date=last90&flat=1&filter_limit=10",
    f"method=Referrers.getReferrerType&idSite={SITE}&period=range&date=last90",
    f"method=UserCountry.getCountry&idSite={SITE}&period=range&date=last90&filter_limit=10",
    f"method=DevicesDetection.getType&idSite={SITE}&period=range&date=last90",
    f"method=Goals.get&idSite={SITE}&period=range&date=last90",
])}}
run("API.getBulkRequest 6 × range last90", bulk)
