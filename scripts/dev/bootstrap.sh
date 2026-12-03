#!/usr/bin/env bash
# Prepares the local Matomo for development (idempotent):
#   1. waits until Matomo answers
#   2. runs the web installer headless on a fresh instance (DB, tables, superuser, first site)
#   3. creates a superuser token (MATOMO_SUPERUSER_TOKEN, for seeding only)
#   4. configures three demo sites with different time zones, a goal on site 1
#   5. creates a view-only user with a "secure only" token (MATOMO_VIEW_TOKEN) and a
#      GET-capable token (MATOMO_VIEW_TOKEN_INSECURE, only for probing the legacy behaviour)
# Tokens are written to .env and never printed. SKIP_GEOIP=1 skips the ~130 MB DB-IP download
# (CI: countries are then unknown).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ENV_FILE="${ENV_FILE:-$ROOT/.env}"
[ -f "$ENV_FILE" ] || { cp "$ROOT/.env.example" "$ENV_FILE"; chmod 600 "$ENV_FILE"; }
set -a; . "$ENV_FILE"; set +a

BASE="${MATOMO_URL:-http://localhost:${MATOMO_PORT:-8080}/}"
BASE="${BASE%/}"
SU_LOGIN="${MATOMO_SUPERUSER_LOGIN:-admin}"
SU_PASSWORD="${MATOMO_SUPERUSER_PASSWORD:-DevPassw0rd!}"
SU_EMAIL="${MATOMO_SUPERUSER_EMAIL:-admin@example.com}"
VIEW_LOGIN="${MATOMO_VIEW_LOGIN:-grafana}"
VIEW_PASSWORD="${MATOMO_VIEW_PASSWORD:-ViewPassw0rd!}"
VIEW_EMAIL="${MATOMO_VIEW_EMAIL:-grafana@example.com}"
# Seed covers 90 days; sites must exist before the first visit or Matomo skips archiving.
START_DATE="$(python3 -I -c 'import datetime as d; print((d.date.today()-d.timedelta(days=100)).isoformat())')"

log() { echo "bootstrap: $*"; }

set_env() { # set_env NAME VALUE  (replace or append in .env without printing the value)
  python3 -I - "$ENV_FILE" "$1" "$2" <<'PY'
import re, sys
path, name, value = sys.argv[1:4]
text = open(path).read()
line = f"{name}={value}"
if re.search(rf"^{name}=.*$", text, flags=re.M):
    text = re.sub(rf"^{name}=.*$", lambda _: line, text, flags=re.M)
else:
    text = text.rstrip("\n") + "\n" + line + "\n"
open(path, "w").write(text)
PY
}

# api METHOD [curl --data-urlencode args...]  → JSON on stdout; token in POST body only.
api() {
  local method="$1"; shift
  curl -sS -X POST "$BASE/index.php" \
    --data-urlencode "module=API" --data-urlencode "method=$method" --data-urlencode "format=JSON" \
    "$@"
}
api_su() { local m="$1"; shift; api "$m" --data-urlencode "token_auth=$MATOMO_SUPERUSER_TOKEN" "$@"; }

is_error() { python3 -I -c 'import json,sys
d=json.load(sys.stdin)
sys.exit(0 if isinstance(d,dict) and d.get("result")=="error" else 1)' 2>/dev/null; }

json_value() { python3 -I -c 'import json,sys; d=json.load(sys.stdin); print(d["value"] if isinstance(d,dict) and "value" in d else d)'; }

token_works() { # token_works TOKEN → 0 if Matomo accepts it
  [ -n "$1" ] || return 1
  ! api API.getMatomoVersion --data-urlencode "token_auth=$1" | is_error
}

new_token() { # new_token LOGIN PASSWORD DESCRIPTION SECURE_ONLY [ACCESS_LEVEL (Matomo 6+)]
  local out extra=()
  [ -n "${5:-}" ] && extra=(--data-urlencode "accessLevel=$5")
  out=$(api UsersManager.createAppSpecificTokenAuth \
    --data-urlencode "userLogin=$1" --data-urlencode "passwordConfirmation=$2" \
    --data-urlencode "description=$3" --data-urlencode "secureOnly=$4" ${extra[@]+"${extra[@]}"})
  if printf '%s' "$out" | is_error; then log "token creation for $1 failed"; return 1; fi
  printf '%s' "$out" | json_value
}

log "waiting for Matomo at $BASE"
for _ in $(seq 1 90); do
  code=$(curl -s -o /dev/null -w '%{http_code}' "$BASE/index.php" || true)
  [ "$code" = 200 ] && break
  sleep 2
done
[ "${code:-}" = 200 ] || { log "Matomo did not become ready"; exit 1; }

needs_install() { local page; page=$(curl -s "$BASE/index.php"); [[ "$page" == *"installation: true"* ]]; }

installer() { # installer ACTION [curl args] → page HTML
  local action="$1"; shift
  curl -sS -L -b "$JAR" -c "$JAR" "$BASE/index.php?module=Installation&action=$action" "$@"
}

if needs_install; then
  JAR="$(mktemp)"; trap 'rm -f "$JAR"' EXIT
  log "running installer"
  installer welcome >/dev/null
  installer systemCheck >/dev/null
  # A valid POST redirects to tablesCreation, which -L follows: that GET creates the tables.
  page=$(installer databaseSetup \
    --data-urlencode "host=mariadb" --data-urlencode "username=matomo" --data-urlencode "password=matomo" \
    --data-urlencode "dbname=matomo" --data-urlencode "tables_prefix=matomo_" \
    --data-urlencode "adapter=PDO\\MYSQL" --data-urlencode "schema=Mariadb")
  [[ "$page" == *"alert-success"* && "$page" != *"alert-warning"* ]] || { log "table creation did not report success"; exit 1; }
  page=$(installer setupSuperUser \
    --data-urlencode "login=$SU_LOGIN" --data-urlencode "password=$SU_PASSWORD" \
    --data-urlencode "password_bis=$SU_PASSWORD" --data-urlencode "email=$SU_EMAIL")
  [[ "$page" == *"alert-danger"* ]] && { log "superuser step failed"; exit 1; }
  installer firstWebsiteSetup \
    --data-urlencode "siteName=Demo Shop" --data-urlencode "url=https://shop.example.com" \
    --data-urlencode "timezone=Europe/Berlin" --data-urlencode "ecommerce=1" >/dev/null
  installer trackingCode >/dev/null
  # setup_geoip2: schedules the DB-IP lite download (default in the UI; without it no countries).
  installer finished --data-urlencode "do_not_track=1" --data-urlencode "anonymise_ip=1" \
    --data-urlencode "setup_geoip2=$([ "${SKIP_GEOIP:-0}" = 1 ] && echo 0 || echo 1)" >/dev/null
  needs_install && { log "installation did not complete"; exit 1; }
  log "installation complete"
fi

# GeoIP: the installer starts the DB-IP lite download (~130 MB) in the background. Wait for it,
# and run the task ourselves if it never started. Without it every visit has country "unknown".
dc() { docker compose -f "${COMPOSE_FILE_PATH:-$ROOT/docker-compose.yaml}" "$@"; }
has_geoip() { dc exec -T matomo sh -c 'ls misc/DBIP-*.mmdb >/dev/null 2>&1'; }
if [ "${SKIP_GEOIP:-0}" = 1 ]; then
  log "SKIP_GEOIP=1: no GeoIP database (countries will be unknown)"
elif ! has_geoip; then
  log "waiting for DB-IP lite database"
  for _ in $(seq 1 150); do has_geoip && break; sleep 2; done
  if ! has_geoip; then
    dc exec -T -u www-data matomo \
      ./console core:run-scheduled-tasks --force 'Piwik\Plugins\GeoIp2\GeoIP2AutoUpdater.update' >/dev/null
  fi
  has_geoip || { log "DB-IP database missing"; exit 1; }
fi

# Grafana uses http://matomo.localhost:PORT/ (see docker-compose.yaml); Matomo's UI must trust that host
# for the dashboard links.
LINK_HOST="matomo.localhost:${MATOMO_PORT:-8080}"
if ! dc exec -T matomo grep -q "trusted_hosts\[\] = \"$LINK_HOST\"" config/config.ini.php; then
  dc exec -T -u www-data matomo ./console config:set "General.trusted_hosts[]=\"$LINK_HOST\"" >/dev/null
  log "trusted host $LINK_HOST added"
fi

if token_works "${MATOMO_SUPERUSER_TOKEN:-}"; then
  log "superuser token from .env works"
else
  log "creating superuser token"
  MATOMO_SUPERUSER_TOKEN=$(new_token "$SU_LOGIN" "$SU_PASSWORD" "dev seed (superuser)" 1)
  set_env MATOMO_SUPERUSER_TOKEN "$MATOMO_SUPERUSER_TOKEN"
fi

# Sites: id 1 from the installer, ids 2 and 3 added here. Different time zones on purpose
# (DST in Europe and the US, and a +05:30 offset without DST).
site_count=$(api_su SitesManager.getAllSitesId | python3 -I -c 'import json,sys; print(len(json.load(sys.stdin)))')
api_su SitesManager.updateSite --data-urlencode "idSite=1" --data-urlencode "siteName=Demo Shop" \
  --data-urlencode "timezone=Europe/Berlin" --data-urlencode "currency=EUR" \
  --data-urlencode "startDate=$START_DATE" --data-urlencode "ecommerce=1" >/dev/null
if [ "$site_count" -lt 2 ]; then
  api_su SitesManager.addSite --data-urlencode "siteName=Docs Portal" \
    --data-urlencode "urls[0]=https://docs.example.org" --data-urlencode "timezone=America/New_York" \
    --data-urlencode "currency=USD" --data-urlencode "startDate=$START_DATE" >/dev/null
fi
if [ "$site_count" -lt 3 ]; then
  api_su SitesManager.addSite --data-urlencode "siteName=Status Page" \
    --data-urlencode "urls[0]=https://status.example.net" --data-urlencode "timezone=Asia/Kolkata" \
    --data-urlencode "currency=INR" --data-urlencode "startDate=$START_DATE" >/dev/null
fi
log "sites: $(api_su SitesManager.getAllSitesId | tr -d '\n')"

if [ "$(api_su Goals.getGoals --data-urlencode idSite=1 | python3 -I -c 'import json,sys; print(len(json.load(sys.stdin)))')" = 0 ]; then
  log "adding goal 'Checkout' to site 1"
  api_su Goals.addGoal --data-urlencode "idSite=1" --data-urlencode "name=Checkout" \
    --data-urlencode "matchAttribute=url" --data-urlencode "pattern=/checkout/thank-you" \
    --data-urlencode "patternType=contains" --data-urlencode "revenue=49" >/dev/null
fi

# View-only user with access to sites 1 and 2 (not 3 → used to probe missing site rights).
if api_su UsersManager.userExists --data-urlencode "userLogin=$VIEW_LOGIN" | grep -q true; then :; else
  log "creating view user $VIEW_LOGIN"
  out=$(api_su UsersManager.addUser --data-urlencode "userLogin=$VIEW_LOGIN" \
    --data-urlencode "password=$VIEW_PASSWORD" --data-urlencode "email=$VIEW_EMAIL" \
    --data-urlencode "passwordConfirmation=$SU_PASSWORD")
  printf '%s' "$out" | is_error && { log "addUser failed"; exit 1; }
fi
api_su UsersManager.setUserAccess --data-urlencode "userLogin=$VIEW_LOGIN" --data-urlencode "access=view" \
  --data-urlencode "idSites=1,2" --data-urlencode "passwordConfirmation=$SU_PASSWORD" >/dev/null

if token_works "${MATOMO_VIEW_TOKEN:-}"; then log "view token from .env works"; else
  log "creating view token (secure only)"
  MATOMO_VIEW_TOKEN=$(new_token "$VIEW_LOGIN" "$VIEW_PASSWORD" "grafana (secure only)" 1)
  set_env MATOMO_VIEW_TOKEN "$MATOMO_VIEW_TOKEN"
fi
if token_works "${MATOMO_VIEW_TOKEN_INSECURE:-}"; then :; else
  log "creating view token (GET allowed, probing only)"
  MATOMO_VIEW_TOKEN_INSECURE=$(new_token "$VIEW_LOGIN" "$VIEW_PASSWORD" "grafana (legacy GET probe)" 0)
  set_env MATOMO_VIEW_TOKEN_INSECURE "$MATOMO_VIEW_TOKEN_INSECURE"
fi
# Matomo 6+: tokens can be scoped. A view-scoped token for the superuser shows whether the scope
# caps a powerful account (MATOMO_SCOPED_TOKEN, probing only).
major=$(api API.getMatomoVersion --data-urlencode "token_auth=$MATOMO_SUPERUSER_TOKEN" | json_value | cut -d. -f1)
if [ "$major" -ge 6 ] && ! token_works "${MATOMO_SCOPED_TOKEN:-}"; then
  log "creating view-scoped superuser token (Matomo $major)"
  MATOMO_SCOPED_TOKEN=$(new_token "$SU_LOGIN" "$SU_PASSWORD" "superuser scoped to view (probe)" 1 view)
  set_env MATOMO_SCOPED_TOKEN "$MATOMO_SCOPED_TOKEN"
fi
log "done"
