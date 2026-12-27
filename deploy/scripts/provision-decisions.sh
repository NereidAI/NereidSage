#!/bin/sh
# Copyright (C) 2026 NereidAI
# SPDX-License-Identifier: Apache-2.0
#
# Provision one role's canonical normalized decision package through the
# NereidSage management API.
#
# Usage (placeholders only; never commit a real host, token, or credential):
#   SAGE_BASE_URL="http://<sage-host>:59752" \
#   SAGE_TOKEN="<NEREIDSAGE_API_TOKEN>" \
#     ./deploy/scripts/provision-decisions.sh cloud
#
#   SAGE_BASE_URL="http://<sage-host>:59752" \
#   SAGE_TOKEN="<NEREIDSAGE_API_TOKEN>" \
#     ./deploy/scripts/provision-decisions.sh edge
#
# Roles:
#   cloud -> decisions/nereid-pilot-plan-gate.json   (nereid-pilot-plan-gate, v1)
#   edge  -> decisions/nereid-agent-mission-gate.json (nereid-agent-mission-gate, v1)
#
# The script is repeatable: if the canonical package is already stored at
# any version it activates that exact version; if the decision id exists
# with different JDM it aborts fail-closed instead of adding a new version.
# It requires curl and python3.

set -eu

ROLE="${1:-}"
case "$ROLE" in
  cloud)
    DECISION_ID="nereid-pilot-plan-gate"
    PACKAGE_NAME="nereid-pilot-plan-gate.json"
    ;;
  edge)
    DECISION_ID="nereid-agent-mission-gate"
    PACKAGE_NAME="nereid-agent-mission-gate.json"
    ;;
  *)
    echo "usage: $0 cloud|edge" >&2
    exit 2
    ;;
esac

: "${SAGE_BASE_URL:?SAGE_BASE_URL is required (e.g. http://<sage-host>:59752)}"
: "${SAGE_TOKEN:?SAGE_TOKEN is required (the instance NEREIDSAGE_API_TOKEN)}"

REPO_ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)"
PACKAGE="$REPO_ROOT/decisions/$PACKAGE_NAME"
BASE="${SAGE_BASE_URL%/}"
AUTH="Authorization: Bearer $SAGE_TOKEN"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

if [ ! -f "$PACKAGE" ]; then
  echo "missing canonical package: $PACKAGE" >&2
  exit 1
fi

echo "Reading current decisions from ${BASE} ..."
code="$(curl -sS -o "$TMP/backup.json" -w '%{http_code}' \
  -H "$AUTH" "$BASE/api/v1/sage/backup")"
if [ "$code" != "200" ]; then
  echo "GET backup failed with HTTP $code:" >&2
  cat "$TMP/backup.json" >&2
  echo >&2
  exit 1
fi

# Decide whether to create v1 or reuse an existing identical version.
TARGET_VERSION="$(python3 - "$TMP/backup.json" "$PACKAGE" "$DECISION_ID" <<'PYEOF'
import json, sys
backup = json.load(open(sys.argv[1]))
package = json.load(open(sys.argv[2]))
did = sys.argv[3]
versions = [d for d in backup.get("decisions", []) if d.get("id") == did]
if not versions:
    print("create")
    raise SystemExit(0)
matches = sorted(d["version"] for d in versions if d.get("jdm") == package)
if not matches:
    sys.exit(
        f"FAIL-CLOSED: decision {did!r} already exists with non-matching JDM; "
        "refusing to add a new version automatically"
    )
print(matches[-1])
PYEOF
)"

if [ "$TARGET_VERSION" = "create" ]; then
  python3 - "$PACKAGE" "$TMP/create.json" <<'PYEOF'
import json, sys
with open(sys.argv[2], "w") as out:
    json.dump({"jdm": json.load(open(sys.argv[1]))}, out, separators=(",", ":"))
PYEOF
  echo "Creating ${DECISION_ID} ..."
  code="$(curl -sS -o "$TMP/create-response.json" -w '%{http_code}' \
    -X POST -H "$AUTH" -H "Content-Type: application/json" \
    -H "X-Decision-ID: $DECISION_ID" \
    --data-binary @"$TMP/create.json" \
    "$BASE/api/v1/sage/decisions")"
  if [ "$code" != "201" ]; then
    echo "create ${DECISION_ID} failed with HTTP $code:" >&2
    cat "$TMP/create-response.json" >&2
    echo >&2
    exit 1
  fi
  TARGET_VERSION="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["version"])' \
    "$TMP/create-response.json")"
else
  echo "Canonical ${DECISION_ID} JDM already stored at v${TARGET_VERSION}; re-activating it."
fi

echo "Activating ${DECISION_ID} v${TARGET_VERSION} ..."
code="$(curl -sS -o "$TMP/activate-response.json" -w '%{http_code}' \
  -X POST -H "$AUTH" -H "Content-Type: application/json" \
  --data-binary "{\"version\":${TARGET_VERSION}}" \
  "$BASE/api/v1/sage/decisions/${DECISION_ID}/activate")"
if [ "$code" != "200" ]; then
  echo "activate ${DECISION_ID} v${TARGET_VERSION} failed with HTTP $code:" >&2
  cat "$TMP/activate-response.json" >&2
  echo >&2
  exit 1
fi

code="$(curl -sS -o "$TMP/verify.json" -w '%{http_code}' \
  -H "$AUTH" "$BASE/api/v1/sage/decisions/${DECISION_ID}")"
if [ "$code" != "200" ]; then
  echo "verify ${DECISION_ID} failed with HTTP $code:" >&2
  cat "$TMP/verify.json" >&2
  echo >&2
  exit 1
fi
python3 - "$TMP/verify.json" "$PACKAGE" "$DECISION_ID" "$TARGET_VERSION" <<'PYEOF'
import json, sys
decision = json.load(open(sys.argv[1]))
package = json.load(open(sys.argv[2]))
did = sys.argv[3]
want_version = int(sys.argv[4])
if decision.get("id") != did:
    sys.exit(f"verify failed: id={decision.get('id')!r} want {did!r}")
if decision.get("status") != "active":
    sys.exit(f"verify failed: status={decision.get('status')!r} want 'active'")
if decision.get("version") != want_version:
    sys.exit(f"verify failed: active version={decision.get('version')} want {want_version}")
if decision.get("jdm") != package:
    sys.exit("verify failed: active JDM differs from canonical package")
print(f"provisioned {did} v{want_version} active")
PYEOF
