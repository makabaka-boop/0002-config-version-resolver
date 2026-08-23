#!/usr/bin/env bash
# Smoke test: starts the service, exercises the API end-to-end, then cleans up.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

PORT="${PORT:-18080}"
DB_FILE="$(mktemp -u /tmp/resolver-smoke-XXXXXX.db)"
SERVER_PID=""

cleanup() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -f "$DB_FILE" "$DB_FILE-wal" "$DB_FILE-shm"
}
trap cleanup EXIT

echo "==> building server"
go build -o /tmp/resolver-smoke-bin ./cmd/server

echo "==> starting server on :$PORT"
PORT="$PORT" SQLITE_PATH="$DB_FILE" /tmp/resolver-smoke-bin &
SERVER_PID=$!

BASE="http://127.0.0.1:$PORT"

# Wait for health.
echo "==> waiting for /healthz"
for i in $(seq 1 50); do
  if curl -fsS "$BASE/healthz" >/tmp/health.json 2>/dev/null; then
    break
  fi
  sleep 0.2
done
HEALTH="$(curl -fsS "$BASE/healthz")"
echo "healthz: $HEALTH"
grep -q '"status":"ok"' <<<"$HEALTH" || { echo "healthz failed"; exit 1; }

# Submit a valid manifest and capture the id.
VALID='{"packages":[{"name":"app","version":"1.0.0","dependencies":[{"name":"lib","constraint":">=1.2.0,<2.0.0"}]},{"name":"lib","version":"1.5.0"}]}'
echo "==> submitting valid manifest"
RESP="$(curl -fsS -X POST -H 'Content-Type: application/json' -d "$VALID" "$BASE/api/v1/parses")"
echo "submit: $RESP"
ID="$(python3 -c "import sys,json;print(json.load(sys.stdin)['id'])" <<<"$RESP")"

# Poll until RESOLVED.
echo "==> polling status"
for i in $(seq 1 50); do
  STATUS="$(curl -fsS "$BASE/api/v1/parses/$ID" | python3 -c "import sys,json;print(json.load(sys.stdin)['status'])")"
  if [[ "$STATUS" == "RESOLVED" ]]; then break; fi
  sleep 0.2
done
[[ "$STATUS" == "RESOLVED" ]] || { echo "expected RESOLVED, got $STATUS"; exit 1; }

echo "==> checking locked results"
RESULTS="$(curl -fsS "$BASE/api/v1/parses/$ID/result")"
echo "$RESULTS" | grep -q '"locked_version":"1.0.0"' || { echo "missing app result"; exit 1; }
echo "$RESULTS" | grep -q '"locked_version":"1.5.0"' || { echo "missing lib result"; exit 1; }

# Repeat same manifest -> identical id (idempotency).
echo "==> checking idempotent resubmission"
RESP2="$(curl -fsS -X POST -H 'Content-Type: application/json' -d "$VALID" "$BASE/api/v1/parses")"
ID2="$(python3 -c "import sys,json;print(json.load(sys.stdin)['id'])" <<<"$RESP2")"
[[ "$ID" == "$ID2" ]] || { echo "idempotency failed: $ID != $ID2"; exit 1; }

# Conflicting manifest -> CONFLICTED with conflict detail.
CONFLICT='{"packages":[{"name":"a","version":"1.0.0","dependencies":[{"name":"c","constraint":">=1.0.0,<2.0.0"}]},{"name":"b","version":"1.0.0","dependencies":[{"name":"c","constraint":">=3.0.0"}]},{"name":"c","version":"1.5.0"}]}'
echo "==> submitting conflicting manifest"
CRESP="$(curl -fsS -X POST -H 'Content-Type: application/json' -d "$CONFLICT" "$BASE/api/v1/parses")"
CID="$(python3 -c "import sys,json;print(json.load(sys.stdin)['id'])" <<<"$CRESP")"
for i in $(seq 1 50); do
  CST="$(curl -fsS "$BASE/api/v1/parses/$CID" | python3 -c "import sys,json;print(json.load(sys.stdin)['status'])")"
  if [[ "$CST" == "CONFLICTED" ]]; then break; fi
  sleep 0.2
done
[[ "$CST" == "CONFLICTED" ]] || { echo "expected CONFLICTED, got $CST"; exit 1; }
CONF="$(curl -fsS "$BASE/api/v1/parses/$CID/conflicts")"
echo "$CONF" | grep -q '"target_package":"c"' || { echo "missing conflict detail"; exit 1; }

# Invalid SemVer -> 400.
echo "==> checking invalid version -> 400"
CODE="$(curl -sS -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' -d '{"packages":[{"name":"a","version":"1.0"}]}' "$BASE/api/v1/parses")"
[[ "$CODE" == "400" ]] || { echo "expected 400, got $CODE"; exit 1; }

# Lockfile export/import -> valid round trip.
echo "==> checking lockfile export/import"
LOCK="$(curl -fsS "$BASE/api/v1/parses/$ID/lockfile")"
echo "$LOCK" | grep -q '"format": 1' || { echo "lockfile missing format"; exit 1; }
curl -fsS -X POST -H 'Content-Type: application/json' -d "$LOCK" "$BASE/api/v1/parses/$ID/lockfile" | grep -q '"valid":true' || { echo "lockfile import mismatch"; exit 1; }

# Dependency graph -> nodes + edges.
echo "==> checking dependency graph"
GRAPH="$(curl -fsS "$BASE/api/v1/parses/$ID/graph")"
echo "$GRAPH" | grep -q '"nodes"' || { echo "graph missing nodes"; exit 1; }
echo "$GRAPH" | grep -q '"edges"' || { echo "graph missing edges"; exit 1; }

# Approval workflow -> create then approve.
echo "==> checking approval workflow"
APPROVAL="$(curl -fsS -X POST -H 'Content-Type: application/json' -d '{"requester":"smoke"}' "$BASE/api/v1/parses/$ID/approval")"
AID="$(python3 -c "import sys,json;print(json.load(sys.stdin)['id'])" <<<"$APPROVAL")"
curl -fsS -X POST -H 'Content-Type: application/json' -d '{"reviewer":"smoke"}' "$BASE/api/v1/approvals/$AID/approve" | grep -q '"APPROVED"' || { echo "approval not approved"; exit 1; }

echo "==> smoke test passed"
