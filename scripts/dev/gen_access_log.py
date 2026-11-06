#!/usr/bin/env python3
"""Generate synthetic access logs (NCSA extended / Apache combined) for the demo sites.

Deterministic (fixed RNG seed per site), covers DAYS days up to now, with weekly seasonality,
a slight trend, returning visitors, referrers (search, social, websites, campaigns), several
countries and devices, synthetic user ids for part of the returning visitors, and a goal URL
on site 1. Output: one file per site in OUT_DIR.

Addresses are random hosts inside large consumer ISP blocks so that Matomo's GeoIP lookup
yields a country; they do not belong to real visitors and Matomo anonymises them on import.
Timestamps are written in UTC; Matomo maps them to the site time zone.

Usage: gen_access_log.py OUT_DIR [DAYS]
"""
import datetime as dt
import ipaddress
import os
import random
import sys

SITES = {
    # idsite: (host, base visits/day, pages, goal path)
    1: ("shop.example.com", 420, [
        "/", "/products", "/products/espresso-machine", "/products/grinder", "/products/kettle",
        "/products/beans/arabica", "/products/beans/robusta", "/cart", "/checkout", "/about",
        "/blog/how-to-brew", "/blog/latte-art", "/contact", "/search?q=grinder",
    ], "/checkout/thank-you"),
    2: ("docs.example.org", 180, [
        "/", "/getting-started", "/install/linux", "/install/macos", "/install/windows",
        "/api/reference", "/api/authentication", "/guides/dashboards", "/guides/alerts",
        "/faq", "/changelog", "/search?q=token",
    ], None),
    3: ("status.example.net", 45, ["/", "/history", "/incidents/2026-10", "/subscribe"], None),
}

# country → (weight, ISP blocks)
COUNTRIES = {
    "de": (30, ["79.192.0.0/10", "91.0.0.0/10", "84.128.0.0/10"]),
    "us": (22, ["73.0.0.0/8", "24.0.0.0/12", "98.192.0.0/10"]),
    "fr": (10, ["90.0.0.0/9", "86.192.0.0/11"]),
    "gb": (9, ["86.128.0.0/10", "81.128.0.0/11"]),
    "nl": (6, ["84.24.0.0/13", "77.160.0.0/12"]),
    "in": (6, ["117.200.0.0/13", "106.192.0.0/11"]),
    "br": (5, ["177.0.0.0/11", "189.0.0.0/11"]),
    "jp": (5, ["126.0.0.0/9"]),
    "at": (4, ["80.108.0.0/14", "178.112.0.0/13"]),
    "ch": (3, ["85.0.0.0/13", "178.192.0.0/13"]),
}

USER_AGENTS = [  # (weight, UA)
    (30, "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"),
    (10, "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:143.0) Gecko/20100101 Firefox/143.0"),
    (12, "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Safari/605.1.15"),
    (5, "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"),
    (22, "Mozilla/5.0 (iPhone; CPU iPhone OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Mobile/15E148 Safari/604.1"),
    (16, "Mozilla/5.0 (Linux; Android 16; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Mobile Safari/537.36"),
    (5, "Mozilla/5.0 (iPad; CPU OS 19_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/19.0 Mobile/15E148 Safari/604.1"),
]

SEARCH_TERMS = ["espresso machine", "coffee grinder test", "matching docs", "status page", "latte art", "how to brew"]
REFERRERS = [  # (weight, kind)
    (35, "direct"), (30, "search"), (12, "social"), (10, "website"), (13, "campaign"),
]
SOCIAL = ["https://www.facebook.com/", "https://www.linkedin.com/feed/", "https://www.reddit.com/r/coffee/", "https://t.co/abc"]
WEBSITES = ["https://news.example.com/article/42", "https://blog.example.net/review", "https://forum.example.org/t/1"]
CAMPAIGNS = [("newsletter", "email", "autumn-sale"), ("facebook", "cpc", "brand"), ("partner", "referral", "launch")]


def pick(rng, weighted):
    total = sum(w for w, _ in weighted)
    r = rng.uniform(0, total)
    for w, v in weighted:
        r -= w
        if r <= 0:
            return v
    return weighted[-1][1]


def random_ip(rng, country):
    block = ipaddress.ip_network(rng.choice(COUNTRIES[country][1]))
    return str(block.network_address + rng.randrange(1, block.num_addresses - 1))


def make_visitors(rng, n, site=0, logged_in=0.0):
    """(ip, user agent, user id or "-"). A user id makes Matomo derive a stable visitor id, so
    returning visitors are recognised across days (without it the config hash is salted daily)."""
    countries = [(w, c) for c, (w, _) in COUNTRIES.items()]
    out = []
    for i in range(n):
        uid = f"s{site}-user-{i:05d}" if rng.random() < logged_in else "-"
        out.append((random_ip(rng, pick(rng, countries)), pick(rng, USER_AGENTS), uid))
    return out


def referrer_and_landing(rng, host, landing):
    kind = pick(rng, REFERRERS)
    if kind == "search":
        q = rng.choice(SEARCH_TERMS).replace(" ", "+")
        engine = rng.choice(["https://www.google.com/search?q=", "https://www.bing.com/search?q=", "https://duckduckgo.com/?q="])
        return engine + q, landing
    if kind == "social":
        return rng.choice(SOCIAL), landing
    if kind == "website":
        return rng.choice(WEBSITES), landing
    if kind == "campaign":
        src, med, name = rng.choice(CAMPAIGNS)
        sep = "&" if "?" in landing else "?"
        return "-", f"{landing}{sep}utm_source={src}&utm_medium={med}&utm_campaign={name}"
    return "-", landing


def fmt(ts):
    return ts.strftime("%d/%b/%Y:%H:%M:%S +0000")


def hour_weights(site):
    # Rough day curve in UTC; site 3 flat-ish.
    base = [1, 1, 1, 1, 1, 2, 3, 5, 7, 8, 8, 8, 7, 7, 8, 8, 7, 6, 6, 5, 4, 3, 2, 1]
    return [(w + (3 if site == 3 else 0), h) for h, w in enumerate(base)]


def generate(site, days, now, out):
    host, base, pages, goal = SITES[site]
    rng = random.Random(1000 + site)
    pool = make_visitors(rng, base * 6, site, logged_in=0.6)  # returning visitors come from this pool
    hours = hour_weights(site)
    lines = 0
    start = (now - dt.timedelta(days=days)).replace(hour=0, minute=0, second=0, microsecond=0)
    day = start
    while day <= now:
        idx = (day - start).days
        weekend = day.weekday() >= 5
        n = base * (0.6 if weekend else 1.0) * (0.85 + 0.3 * idx / max(days, 1)) * rng.uniform(0.85, 1.15)
        if site == 3 and idx % 29 == 7:
            n *= 6  # incident spike
        for _ in range(int(n)):
            ts = day + dt.timedelta(hours=pick(rng, hours), minutes=rng.randrange(60), seconds=rng.randrange(60))
            if ts > now:
                continue
            ip, ua, uid = rng.choice(pool) if rng.random() < 0.45 else make_visitors(rng, 1)[0]
            ref, landing = referrer_and_landing(rng, host, rng.choice(pages))
            bounce = rng.random() < (0.55 if site == 3 else 0.4)
            path = [landing] + ([] if bounce else rng.sample(pages, k=min(len(pages), rng.randint(1, 5))))
            if goal and not bounce and rng.random() < 0.08:
                path += ["/cart", "/checkout", goal]
            t = ts
            prev = ref
            for p in path:
                if t > now:
                    break
                out.write(f'{ip} - {uid} [{fmt(t)}] "GET {p} HTTP/1.1" 200 {rng.randint(2000, 90000)} "{prev}" "{ua}"\n')
                lines += 1
                prev = f"https://{host}{p}"
                t += dt.timedelta(seconds=rng.randint(8, 240))
        day += dt.timedelta(days=1)
    return lines


def main():
    out_dir = sys.argv[1]
    days = int(sys.argv[2]) if len(sys.argv) > 2 else 90
    os.makedirs(out_dir, exist_ok=True)
    now = dt.datetime.now(dt.timezone.utc).replace(tzinfo=None)
    for site in SITES:
        path = os.path.join(out_dir, f"site{site}.log")
        with open(path, "w") as f:
            n = generate(site, days, now, f)
        print(f"site {site}: {n} lines → {path}")


if __name__ == "__main__":
    main()
