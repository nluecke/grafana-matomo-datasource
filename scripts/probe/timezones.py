#!/usr/bin/env python3
"""Verify that Matomo days are site-local days.

Every generated log line is one pageview with a UTC timestamp. Counting lines per date in the
site's time zone must equal Actions.get nb_pageviews per Matomo day (period=day). Also checks
the DST days and what `date=today` means. Uses the superuser token (site 3 is not visible to
the view user)."""
import collections
import datetime as dt
import os
import re
import sys
from zoneinfo import ZoneInfo

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import lib  # noqa: E402

SU = lib.ENV["MATOMO_SUPERUSER_TOKEN"]
OUT = os.path.join(lib.ROOT, "scripts", "dev", "out")
TS = re.compile(r"\[(\d{2}/\w{3}/\d{4}:\d{2}:\d{2}:\d{2}) \+0000\]")
DST_DAYS = {"Europe/Berlin": "2026-10-25", "America/New_York": "2026-11-01"}

sites = {s["idsite"]: s for s in lib.api("SitesManager.getSitesWithAtLeastViewAccess", token=SU).json()}
ok_all = True
for idsite, site in sorted(sites.items()):
    tz = ZoneInfo(site["timezone"])
    counts_local, counts_utc = collections.Counter(), collections.Counter()
    with open(os.path.join(OUT, f"site{idsite}.log")) as f:
        for line in f:
            t = dt.datetime.strptime(TS.search(line).group(1), "%d/%b/%Y:%H:%M:%S").replace(tzinfo=dt.timezone.utc)
            counts_local[t.astimezone(tz).date().isoformat()] += 1
            counts_utc[t.date().isoformat()] += 1
    # /search?q= lines are site searches (nb_searches), not pageviews
    r = lib.api("Actions.get", token=SU, idSite=idsite, period="day", date="last95", showColumns="nb_pageviews,nb_searches")
    matomo = {d: (v.get("nb_pageviews", 0) + v.get("nb_searches", 0)) if isinstance(v, dict) else 0 for d, v in r.json().items()}
    days = sorted(set(counts_local) | {d for d, v in matomo.items() if v})
    mism_local = [d for d in days if matomo.get(d, 0) != counts_local.get(d, 0)]
    mism_utc = [d for d in days if matomo.get(d, 0) != counts_utc.get(d, 0)]
    ok = not mism_local
    ok_all &= ok
    print(f"site {idsite} ({site['timezone']}): {len(days)} days, total log {sum(counts_local.values())} / Matomo {sum(matomo.values())}; "
          f"mismatches vs local days: {len(mism_local)} {mism_local[:5]}; vs UTC days: {len(mism_utc)}")
    dst = DST_DAYS.get(site["timezone"])
    if dst:
        print(f"  DST day {dst}: log(local) {counts_local.get(dst)} / Matomo {matomo.get(dst)}")
    today_local = dt.datetime.now(tz).date().isoformat()
    t = sum(lib.api("Actions.get", token=SU, idSite=idsite, period="day", date="today", showColumns="nb_pageviews,nb_searches").json().values())
    print(f"  date=today → {t}; site-local today {today_local}: log {counts_local.get(today_local, 0)}; "
          f"UTC today {dt.datetime.now(dt.timezone.utc).date()}")
    last3 = list(lib.api("Actions.get", token=SU, idSite=idsite, period="day", date="last3", showColumns="nb_pageviews,nb_searches").json())
    print(f"  date=last3 keys → {last3}")
print("RESULT:", "Matomo days == site-local days" if ok_all else "MISMATCH")
