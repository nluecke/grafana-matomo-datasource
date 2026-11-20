#!/usr/bin/env python3
"""Tracks synthetic visits into the local Matomo continuously (make seed-live).

Feeds the real-time panels ("Visits, last 30 minutes", "Recent visits") and lets you try an
alert rule: stop the script and the live tile drops to 0 after 30 minutes.

Visits use the profile of gen_access_log.py (pages, referrers, countries, devices, the
checkout goal on site 1). Each visit's page views are sent at once through the bulk Tracking
API with timestamps spread over the last minutes. Setting the visitor IP (cip) needs a token
(core/Tracker/Request.php), so the local superuser token from .env (created by bootstrap.sh)
is sent in the request body; it is never printed.

Only for the local dev stack: the target is MATOMO_URL from .env (default
http://localhost:8080/) and must be a local address.

Usage: seed_live.py [--rate VISITS_PER_MINUTE] [--minutes N] [--sites 1,2,3]
"""
import argparse
import datetime as dt
import json
import os
import random
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import gen_access_log as g  # noqa: E402

LOCAL_HOSTS = {"localhost", "127.0.0.1", "::1", "matomo"}


def load_env():
    env = dict(os.environ)
    path = os.path.join(HERE, "..", "..", ".env")
    if os.path.exists(path):
        for line in open(path, encoding="utf-8"):
            k, sep, v = line.strip().partition("=")
            if sep and not k.startswith("#") and k not in env:
                env[k] = v.strip()
    return env


def target(env):
    url = env.get("MATOMO_URL") or "http://localhost:8080/"
    host = urllib.parse.urlparse(url).hostname
    if host not in LOCAL_HOSTS:
        sys.exit(f"seed-live: refusing to track into a non-local Matomo ({host}); use the dev stack")
    token = env.get("MATOMO_SUPERUSER_TOKEN")
    if not token:
        sys.exit("seed-live: MATOMO_SUPERUSER_TOKEN missing in .env; run make matomo first")
    return url.rstrip("/") + "/", token


def visit(rng, site, now):
    """Tracking requests of one visit, ending now."""
    host, _, pages, goal = g.SITES[site]
    ip, ua, uid = g.make_visitors(rng, 1)[0]
    ref, landing = g.referrer_and_landing(rng, host, rng.choice(pages))
    bounce = rng.random() < 0.4
    path = [landing] + ([] if bounce else rng.sample(pages, k=min(len(pages), rng.randint(1, 4))))
    if goal and not bounce and rng.random() < 0.1:
        path += ["/cart", "/checkout", goal]
    steps = [rng.randint(8, 90) for _ in path]
    t = now - dt.timedelta(seconds=sum(steps))
    reqs = []
    prev = ref
    for p, step in zip(path, steps):
        t += dt.timedelta(seconds=step)
        q = {"idsite": str(site), "rec": "1", "apiv": "1", "send_image": "0",
             "url": f"https://{host}{p}", "ua": ua, "cip": ip,
             "cdt": t.strftime("%Y-%m-%d %H:%M:%S")}
        if prev != "-":
            q["urlref"] = prev
        if uid != "-":
            q["uid"] = uid
        reqs.append("?" + urllib.parse.urlencode(q))
        prev = f"https://{host}{p}"
    return reqs


def send(base, token, reqs):
    body = json.dumps({"requests": reqs, "token_auth": token}).encode()
    req = urllib.request.Request(base + "matomo.php", data=body, method="POST")
    req.add_header("Content-Type", "application/json")
    with urllib.request.urlopen(req, timeout=30) as r:
        return json.loads(r.read() or b"{}")


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("--rate", type=float, default=6, help="visits per minute across all sites (default 6)")
    ap.add_argument("--minutes", type=float, default=0, help="stop after N minutes (default: run until Ctrl-C)")
    ap.add_argument("--sites", default="1,2,3", help="site ids (default 1,2,3)")
    args = ap.parse_args()
    sites = [int(s) for s in args.sites.split(",") if s.strip()]
    for s in sites:
        if s not in g.SITES:
            sys.exit(f"seed-live: unknown site {s}")
    base, token = target(load_env())
    rng = random.Random()
    weights = [(g.SITES[s][1], s) for s in sites]
    tick = 10.0
    end = time.monotonic() + args.minutes * 60 if args.minutes else None
    total = 0
    print(f"seed-live: {args.rate:g} visits/min into {base} (sites {args.sites}); Ctrl-C to stop")
    try:
        while end is None or time.monotonic() < end:
            # Poisson-like: on average rate/6 visits per 10 s tick.
            n = sum(1 for _ in range(int(args.rate * 2)) if rng.random() < 1 / 12)
            reqs = []
            now = dt.datetime.now(dt.timezone.utc).replace(tzinfo=None)
            for _ in range(n):
                reqs += visit(rng, g.pick(rng, weights), now)
            if reqs:
                try:
                    res = send(base, token, reqs)
                    total += n
                    if res.get("invalid"):
                        print(f"seed-live: {res['invalid']} invalid requests", file=sys.stderr)
                except urllib.error.HTTPError as e:
                    print(f"seed-live: tracking failed (HTTP {e.code}); retrying", file=sys.stderr)
                except (urllib.error.URLError, TimeoutError) as e:
                    print(f"seed-live: tracking failed ({e.__class__.__name__}); retrying", file=sys.stderr)
            print(f"\rseed-live: {total} visits tracked", end="", flush=True)
            time.sleep(tick)
    except KeyboardInterrupt:
        pass
    print(f"\nseed-live: stopped after {total} visits")


if __name__ == "__main__":
    main()
