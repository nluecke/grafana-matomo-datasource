"""Shared helpers for the Matomo API probes.

Tokens come from .env and are only ever sent in the POST body; they are masked in any
output (mask()). Use TARGET=local (default) or TARGET=cloud.
"""
import json
import os
import re
import ssl
import time
import urllib.error
import urllib.parse
import urllib.request

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))


def load_env(path=None):
    env = {}
    path = path or os.environ.get("ENV_FILE") or os.path.join(ROOT, ".env")
    for line in open(path):
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        k, v = line.split("=", 1)
        env[k] = v.strip().strip('"')
    return env


ENV = load_env()
TARGET = os.environ.get("TARGET", "local")
if TARGET == "cloud":
    BASE = ENV.get("MATOMO_CLOUD_URL", "")
    TOKEN = ENV.get("MATOMO_CLOUD_TOKEN", "")
else:
    BASE = ENV.get("MATOMO_URL", "http://localhost:8080/")
    TOKEN = ENV.get("MATOMO_VIEW_TOKEN", "")
BASE = BASE.rstrip("/") + "/"
SECRETS = [v for k, v in ENV.items() if "TOKEN" in k and v]


_HEX32 = re.compile(r"\b[0-9a-f]{32}\b")


def mask(text):
    for s in SECRETS:
        text = text.replace(s, "***")
    return _HEX32.sub("***", text)  # any token-shaped value, e.g. a token returned by the API


class Resp:
    def __init__(self, status, headers, body, ms):
        self.status, self.headers, self.body, self.ms = status, headers, body, ms

    def json(self):
        return json.loads(self.body)

    @property
    def is_error(self):
        try:
            d = self.json()
        except ValueError:
            return True
        return isinstance(d, dict) and d.get("result") == "error"

    def summary(self, n=300):
        ctype = self.headers.get("Content-Type", "")
        return f"HTTP {self.status} [{ctype}] {self.ms:.0f} ms: {mask(self.body[:n])}"


READ_METHOD = re.compile(r"^[A-Za-z]+\.get[A-Za-z]*$")


def _guard(params):
    """Against a non-local target only read methods may leave this machine (incl. bulk items)."""
    if TARGET == "local":
        return
    outer = params.get("method", "")
    inner = []
    for k, v in params.items():
        if k.startswith("urls["):
            q = urllib.parse.parse_qs(v)
            if "token_auth" in q:
                raise PermissionError("inner token_auth not allowed")
            inner.append(q.get("method", [""])[0])
    if inner and outer != "API.getBulkRequest":
        raise PermissionError("urls[] only allowed with API.getBulkRequest")
    for m in [outer] + inner:
        if not READ_METHOD.match(m) or (m == "API.getBulkRequest" and m in inner):
            raise PermissionError(f"method {m!r} blocked for TARGET={TARGET}")


def request(params, token=None, method="POST", base=None, path="index.php", timeout=120):
    """Call the Matomo HTTP API. token=None → default token; token='' → no token."""
    _guard(params)
    base = base or BASE
    params = {"module": "API", "format": "JSON", **params}
    tok = TOKEN if token is None else token
    url = base + path
    data = None
    if method == "GET":
        q = dict(params)
        if tok:
            q["token_auth"] = tok  # only used to probe the legacy/insecure behaviour
        url += "?" + urllib.parse.urlencode(q, doseq=True)
    else:
        body = dict(params)
        if tok:
            body["token_auth"] = tok
        data = urllib.parse.urlencode(body, doseq=True).encode()
    req = urllib.request.Request(url, data=data, method=method)
    req.add_header("Accept", "application/json")
    if data is not None:
        req.add_header("Content-Type", "application/x-www-form-urlencoded")
    ctx = ssl.create_default_context()
    t0 = time.perf_counter()
    try:
        with urllib.request.urlopen(req, timeout=timeout, context=ctx) as r:
            body = r.read().decode("utf-8", "replace")
            status, headers = r.status, dict(r.headers)
    except urllib.error.HTTPError as e:
        body = e.read().decode("utf-8", "replace")
        status, headers = e.code, dict(e.headers)
    return Resp(status, headers, body, (time.perf_counter() - t0) * 1000)


def api(method, token=None, **params):
    return request({"method": method, **params}, token=token)


def timed(fn, runs=3):
    """Run fn() `runs` times, return (list of ms, last response)."""
    out, last = [], None
    for _ in range(runs):
        last = fn()
        out.append(last.ms)
    return out, last
