#!/usr/bin/env python3
"""Probe Matomo error behaviour: status code, content type and body per failure mode."""
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import lib  # noqa: E402

E = lib.ENV
VIEW, INSECURE, SU = E.get("MATOMO_VIEW_TOKEN", ""), E.get("MATOMO_VIEW_TOKEN_INSECURE", ""), E.get("MATOMO_SUPERUSER_TOKEN", "")
WRONG = "0" * 32

cases = [
    ("ok: getMatomoVersion (view, POST)", lambda: lib.api("API.getMatomoVersion")),
    ("wrong token", lambda: lib.api("API.getMatomoVersion", token=WRONG)),
    ("malformed token (short)", lambda: lib.api("API.getMatomoVersion", token="abc")),
    ("no token → getMatomoVersion", lambda: lib.api("API.getMatomoVersion", token="")),
    ("no token → VisitsSummary.get site 1", lambda: lib.api("VisitsSummary.get", token="", idSite=1, period="day", date="yesterday")),
    ("wrong token → VisitsSummary.get", lambda: lib.api("VisitsSummary.get", token=WRONG, idSite=1, period="day", date="yesterday")),
    ("view token, site 3 without rights", lambda: lib.api("VisitsSummary.get", idSite=3, period="day", date="yesterday")),
    ("view token, site 999 (does not exist)", lambda: lib.api("VisitsSummary.get", idSite=999, period="day", date="yesterday")),
    ("secure-only token via GET", lambda: lib.request({"method": "API.getMatomoVersion"}, token=VIEW, method="GET")),
    ("secure-only token via GET, VisitsSummary", lambda: lib.request({"method": "VisitsSummary.get", "idSite": 1, "period": "day", "date": "yesterday"}, token=VIEW, method="GET")),
    ("insecure token via GET", lambda: lib.request({"method": "API.getMatomoVersion"}, token=INSECURE, method="GET")),
    ("insecure token via POST", lambda: lib.api("API.getMatomoVersion", token=INSECURE)),
    ("unknown method", lambda: lib.api("VisitsSummary.getNope", idSite=1, period="day", date="yesterday")),
    ("unknown module", lambda: lib.api("Nope.get", idSite=1, period="day", date="yesterday")),
    ("write method with view token", lambda: lib.api("SitesManager.addSite", siteName="x", urls="https://x.example")),
    ("write method Annotations.add with view token", lambda: lib.api("Annotations.add", idSite=1, date="2026-11-01", note="x")),
    ("invalid period", lambda: lib.api("VisitsSummary.get", idSite=1, period="hour", date="yesterday")),
    ("invalid date", lambda: lib.api("VisitsSummary.get", idSite=1, period="day", date="2026-13-45")),
    ("invalid segment", lambda: lib.api("VisitsSummary.get", idSite=1, period="day", date="yesterday", segment="nope==1")),
    ("missing idSite", lambda: lib.api("VisitsSummary.get", period="day", date="yesterday")),
    ("format=json lowercase", lambda: lib.request({"method": "API.getMatomoVersion", "format": "json"})),
    ("no format → default", lambda: lib.request({"method": "API.getMatomoVersion", "format": ""})),
    ("module missing", lambda: lib.request({"method": "API.getMatomoVersion", "module": ""})),
    ("root URL without index.php", lambda: lib.request({"method": "API.getMatomoVersion"}, path="")),
    ("wrong sub path", lambda: lib.request({"method": "API.getMatomoVersion"}, path="matomo/index.php")),
]

only = sys.argv[1:]
for name, fn in cases:
    if only and not any(o in name for o in only):
        continue
    try:
        r = fn()
        print(f"- {name}: error={r.is_error} {r.summary(260)}")
    except Exception as ex:  # network-level failure
        print(f"- {name}: EXC {type(ex).__name__}: {lib.mask(str(ex))}")
