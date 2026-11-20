#!/usr/bin/env python3
"""Seed a remote Matomo (e.g. a Matomo Cloud trial) with the synthetic history of one demo site.

There is no shell or log importer on Matomo Cloud, so the access log from gen_access_log.py is
replayed through the bulk Tracking API (POST <base>/matomo.php, JSON body, token in the body).
Hits older than 24 h need a token with write, admin or superuser access on the target site
(core/Tracker/Request.php); the read-only token used by the probes is not enough. The seed token
comes from MATOMO_CLOUD_SEED_TOKEN in .env and is never printed.

Matomo moves the site's creation date back by itself when it receives older hits
(SitesManagerRequestProcessor), and invalidates the affected archives; archiving then happens
by the instance's own cron.

Usage:
  seed_cloud.py --site ID [--source-site 1] [--days 90] [--skip N] [--dry-run] [--force]
--source-site picks the generator profile (1 = shop with goal URL, 2 = docs, 3 = status page).
Without --force the script refuses to seed a site that already has visits in the period.
"""
import argparse
import datetime as dt
import io
import json
import os
import re
import ssl
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
sys.path.insert(0, os.path.join(os.path.dirname(HERE), "probe"))
os.environ["TARGET"] = "cloud"
import gen_access_log  # noqa: E402
import lib  # noqa: E402  (loads .env, masks secrets, read-only guard for API calls)

LINE = re.compile(
    r'^(?P<ip>\S+) - (?P<uid>\S+) \[(?P<ts>[^\]]+)\] "GET (?P<path>\S+) HTTP/1\.1" \d+ \d+ '
    r'"(?P<ref>[^"]*)" "(?P<ua>[^"]*)"$'
)
BATCH = 200


def hits(source_site, days):
    """Yield tracking parameters for each generated log line, in log order."""
    buf = io.StringIO()
    now = dt.datetime.now(dt.timezone.utc).replace(tzinfo=None)
    gen_access_log.generate(source_site, days, now, buf)
    host = gen_access_log.SITES[source_site][0]
    for line in buf.getvalue().splitlines():
        m = LINE.match(line)
        if not m:
            raise ValueError("unparsable generated line")
        ts = dt.datetime.strptime(m["ts"], "%d/%b/%Y:%H:%M:%S +0000")
        p = {
            "rec": "1",
            "apiv": "1",
            "send_image": "0",
            "url": f"https://{host}{m['path']}",
            "ua": m["ua"],
            "cip": m["ip"],
            "cdt": ts.strftime("%Y-%m-%d %H:%M:%S"),  # UTC
        }
        if m["ref"] != "-":
            p["urlref"] = m["ref"]
        if m["uid"] != "-":
            p["uid"] = m["uid"]
        yield p


def post_bulk(base, token, requests_, timeout=120):
    body = json.dumps({"requests": requests_, "token_auth": token}).encode()
    req = urllib.request.Request(base + "matomo.php", data=body, method="POST")
    req.add_header("Content-Type", "application/json")
    for attempt in range(5):
        try:
            with urllib.request.urlopen(req, timeout=timeout, context=ssl.create_default_context()) as r:
                return r.status, r.read().decode("utf-8", "replace")
        except urllib.error.HTTPError as e:
            text = e.read().decode("utf-8", "replace")
            if e.code in (429, 502, 503, 504) and attempt < 4:
                time.sleep(2 ** attempt * 2)
                continue
            return e.code, text
        except (urllib.error.URLError, TimeoutError):
            if attempt < 4:
                time.sleep(2 ** attempt * 2)
                continue
            raise
    raise RuntimeError("unreachable")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--site", type=int, required=True, help="target idSite on the remote instance")
    ap.add_argument("--source-site", type=int, default=1, choices=sorted(gen_access_log.SITES))
    ap.add_argument("--days", type=int, default=90)
    ap.add_argument("--dry-run", action="store_true")
    ap.add_argument("--force", action="store_true")
    ap.add_argument("--skip", type=int, default=0, help="skip the first N hits (resume)")
    a = ap.parse_args()

    all_hits = list(hits(a.source_site, a.days))[a.skip:]
    days_seen = {h["cdt"][:10] for h in all_hits}
    print(f"seed: {len(all_hits)} pageviews over {len(days_seen)} days "
          f"(profile {a.source_site}) → site {a.site}, {-(-len(all_hits) // BATCH)} bulk requests")
    if a.dry_run:
        print("seed: dry run, nothing sent; first hit:", lib.mask(json.dumps(all_hits[0])))
        return

    token = lib.ENV.get("MATOMO_CLOUD_SEED_TOKEN", "")
    if not token:
        sys.exit("seed: MATOMO_CLOUD_SEED_TOKEN missing in .env (token with write access on the site)")

    existing = lib.api("VisitsSummary.get", idSite=a.site, period="range",
                       date=f"last{a.days + 10}", language="en")
    if existing.is_error:
        sys.exit("seed: pre-check failed: " + existing.summary(200))
    if existing.json().get("nb_visits", 0) and not a.force:
        sys.exit(f"seed: site {a.site} already has {existing.json()['nb_visits']} visits "
                 "(archived); use --force to add more")

    tracked = invalid = 0
    t0 = time.perf_counter()
    for i in range(0, len(all_hits), BATCH):
        chunk = all_hits[i:i + BATCH]
        reqs = ["?" + urllib.parse.urlencode({"idsite": a.site, **h}) for h in chunk]
        status, text = post_bulk(lib.BASE, token, reqs)
        try:
            res = json.loads(text)
        except ValueError:
            sys.exit(f"seed: batch {i // BATCH}: HTTP {status}, non-JSON: {lib.mask(text[:200])}")
        if status != 200 or res.get("status") != "success":
            sys.exit(f"seed: batch {i // BATCH}: HTTP {status}: {lib.mask(text[:300])}")
        tracked += res.get("tracked", 0)
        invalid += res.get("invalid", 0)
        if (i // BATCH) % 50 == 0:
            el = time.perf_counter() - t0
            print(f"seed: {i + len(chunk)}/{len(all_hits)} sent, {tracked} tracked, "
                  f"{invalid} invalid, {el:.0f} s")
    el = time.perf_counter() - t0
    print(f"seed: done – {tracked} tracked, {invalid} invalid in {el:.0f} s "
          f"({tracked / max(el, 1):.0f} hits/s)")


if __name__ == "__main__":
    main()
