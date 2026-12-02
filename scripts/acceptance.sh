#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DATA="${ACCEPTANCE_DATA:-$(mktemp -d)}"
TOKEN="${RUNLEDGER_TOKEN:-dev-token}"
ADDR="${ACCEPTANCE_ADDR:-127.0.0.1:18081}"
BIN="${ROOT}/bin/runledger"
TMP=$(mktemp -d)

echo "Building..."
mkdir -p "${ROOT}/bin"
(cd "$ROOT" && go build -o "$BIN" ./cmd/runledger)

echo "Data dir: $DATA"
"$BIN" import --data "$DATA" --source "$ROOT/testdata/synthetic/cohort-5m" --cohort 5m >"$TMP/imp1.json"
"$BIN" import --data "$DATA" --source "$ROOT/testdata/synthetic/cohort-5m" --cohort 5m >"$TMP/imp2.json"
N1=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["AttemptsInserted"])' "$TMP/imp1.json")
N2=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["AttemptsInserted"])' "$TMP/imp2.json")
test "$N1" = "3"
test "$N2" = "0"
RUN5=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["RunID"])' "$TMP/imp1.json")

"$BIN" import --data "$DATA" --source "$ROOT/testdata/synthetic/cohort-15m" --cohort 15m >"$TMP/imp15.json"
RUN15=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["RunID"])' "$TMP/imp15.json")

set +e
"$BIN" import --data "$DATA" --source "$ROOT/testdata/synthetic/cohort-5m" --cohort 5m --fail-after 1 >"$TMP/imp-inc.json" 2>"$TMP/imp-inc.err"
set -e
INC_STATUS=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["Status"])' "$TMP/imp-inc.json")
test "$INC_STATUS" = "import_incomplete"

echo "Starting server on $ADDR"
"$BIN" serve --data "$DATA" --token "$TOKEN" --addr "$ADDR" &
PID=$!
cleanup() { kill "$PID" 2>/dev/null || true; }
trap cleanup EXIT
for _ in $(seq 1 50); do
  if curl -sf "http://$ADDR/healthz" >/dev/null; then break; fi
  sleep 0.1
done

AUTH=(-H "Authorization: Bearer $TOKEN")

curl -sf "${AUTH[@]}" "http://$ADDR/api/runs/$RUN5" >"$TMP/run5.json"
python3 - <<PY
import json
d=json.load(open("$TMP/run5.json"))
dual=[a for a in d["attempts"] if a["TaskID"]=="dual"][0]
assert dual["AgentExit"]==124 and dual["JudgeExit"]==0 and dual["Clean"] is False
print("dual-outcome ok")
PY

curl -sf "${AUTH[@]}" "http://$ADDR/api/compare?a=$RUN5&b=$RUN15" >"$TMP/cmp.json"
python3 - <<PY
import json
d=json.load(open("$TMP/cmp.json"))
assert "shared" in d["SharedTaskIDs"]
assert "only5" in d["OnlyInA"]
assert "only15" in d["OnlyInB"]
assert "cohort" in d["ConfigDiff"]
print("compare ok")
PY

curl -sf "${AUTH[@]}" -H "Content-Type: application/json" \
  -d "{\"run_id\":\"$RUN5\"}" "http://$ADDR/api/runs/clone" >"$TMP/clone.json"
CLONE_RUN=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["run"]["ID"])' "$TMP/clone.json")
"$BIN" mock-worker --url "http://$ADDR" --token "$TOKEN" --worker-id mock-acc >"$TMP/mock.json"
MOCK_RUN=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["run_id"])' "$TMP/mock.json")
test "$MOCK_RUN" = "$CLONE_RUN"

curl -sf "${AUTH[@]}" "http://$ADDR/runs/$MOCK_RUN" | grep -q mock-task

curl -sf "${AUTH[@]}" -H "Content-Type: application/json" \
  -d "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"get_run\",\"arguments\":{\"run_id\":\"$MOCK_RUN\"}}}" \
  "http://$ADDR/mcp" >"$TMP/mcp.json"
python3 - <<PY
import json
d=json.load(open("$TMP/mcp.json"))
body=json.loads(d["result"]["content"][0]["text"])
assert body["run"]["ID"]=="$MOCK_RUN"
assert any(a["TaskID"]=="mock-task" for a in body["attempts"])
print("mcp ok")
PY

echo "ACCEPTANCE PASSED"
