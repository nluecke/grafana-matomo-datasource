#!/usr/bin/env bash
# Seeds the local Matomo with synthetic history and archives it:
#   1. generates access logs for sites 1-3 (gen_access_log.py, deterministic, SEED_DAYS days)
#   2. imports them with Matomo's import_logs.py (from the Matomo image) in a python container
#   3. runs core:archive
# Requires bootstrap.sh to have run (superuser token in .env). Re-running imports again and
# duplicates visits — use `make clean` for a clean seed, or --if-empty to skip a seeded instance.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
set -a; . "${ENV_FILE:-$ROOT/.env}"; set +a
[ -n "${MATOMO_SUPERUSER_TOKEN:-}" ] || { echo "seed: run bootstrap.sh first" >&2; exit 1; }
DAYS="${SEED_DAYS:-90}"
OUT="$ROOT/scripts/dev/out"
PROJECT="grafana-matomo"
PY_IMAGE="${SEED_PYTHON_IMAGE:-python:3.13-alpine}"
# Parallel recorders make concurrent bulk requests fail with HTTP 500 ("There is no active
# transaction"); import_logs then retries the whole payload and duplicates hits. One recorder
# keeps the seed exact and deterministic.
RECORDERS="${SEED_RECORDERS:-1}"

log() { echo "seed: $*"; }
dc() { docker compose -f "$ROOT/docker-compose.yaml" "$@"; }

# --if-empty: skip when site 1 already has visits (used by `make dev`).
if [ "${1:-}" = "--if-empty" ]; then
  BASE="${MATOMO_URL:-http://localhost:${MATOMO_PORT:-8080}/}"
  visits=$(curl -sS -X POST "${BASE%/}/index.php" --data-urlencode module=API \
    --data-urlencode method=VisitsSummary.get --data-urlencode idSite=1 --data-urlencode period=range \
    --data-urlencode "date=last$((DAYS + 10))" --data-urlencode format=JSON \
    --data-urlencode showColumns=nb_visits,nb_actions \
    --data-urlencode "token_auth=$MATOMO_SUPERUSER_TOKEN" \
    | python3 -I -c 'import json,sys; print(json.load(sys.stdin).get("nb_visits", 0))' 2>/dev/null || echo 0)
  if [ "${visits:-0}" -gt 0 ]; then
    log "site 1 already has $visits visits, skipping (run without --if-empty to import again)"
    exit 0
  fi
fi

log "generating $DAYS days of access logs"
rm -rf "$OUT"
python3 -I "$ROOT/scripts/dev/gen_access_log.py" "$OUT" "$DAYS"

for site in 1 2 3; do
  log "importing site $site"
  start=$(date +%s)
  # Token is inherited from the environment (-e TOKEN without value), never on a command line.
  TOKEN="$MATOMO_SUPERUSER_TOKEN" docker run --rm --network "${PROJECT}_default" \
    -v "${PROJECT}_matomo_data:/matomo:ro" -v "$OUT:/logs:ro" \
    -e TOKEN "$PY_IMAGE" \
    sh -c 'python /matomo/misc/log-analytics/import_logs.py --url=http://matomo --token-auth="$TOKEN" \
      --idsite='"$site"' --recorders='"$RECORDERS"' --recorder-max-payload-size=200 \
      --log-format-name=ncsa_extended /logs/site'"$site"'.log' 2>&1 \
    | grep -E 'requests imported successfully|Total time|Requests imported per second|ERROR|Fatal' || true
  log "site $site took $(( $(date +%s) - start )) s"
done

log "archiving"
start=$(date +%s)
dc exec -T -u www-data matomo ./console core:archive --url=http://localhost/ 2>&1 | tail -3
log "core:archive took $(( $(date +%s) - start )) s"
