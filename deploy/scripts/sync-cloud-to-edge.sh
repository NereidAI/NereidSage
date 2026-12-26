#!/bin/sh
# Copyright (C) 2026 NereidAI
# SPDX-License-Identifier: Apache-2.0
#
# Sync decisions from a cloud (standalone) NereidSage instance to an edge
# (EdgeX) instance via the backup/restore API.
#
# Usage:
#   CLOUD_BASE_URL=http://cloud:59752 EDGE_BASE_URL=http://edge:59752 \
#   CLOUD_TOKEN=... EDGE_TOKEN=... \
#   EXPECTED="step-gate:1" \
#     ./deploy/scripts/sync-cloud-to-edge.sh
#
# EXPECTED lists decision ids with the minimum version each must carry
# (id:version, comma-separated). The backup is validated, then filtered
# to EXPECTED ids before restore: the edge database holds only what the
# edge evaluates (step-gate), never the cloud's plan-gate. A missing or
# stale version aborts the sync (fail-closed). Restore is a whole-set
# replace of the filtered set.
# Requires curl and python3.

set -eu

: "${CLOUD_BASE_URL:?CLOUD_BASE_URL is required}"
: "${EDGE_BASE_URL:?EDGE_BASE_URL is required}"
: "${CLOUD_TOKEN:?CLOUD_TOKEN is required}"
: "${EDGE_TOKEN:?EDGE_TOKEN is required}"
: "${EXPECTED:?EXPECTED is required (e.g. plan-gate:1,step-gate:1)}"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

echo "Fetching backup from $CLOUD_BASE_URL ..."
curl -fsS -H "Authorization: Bearer $CLOUD_TOKEN" \
  "$CLOUD_BASE_URL/api/v1/sage/backup" -o "$TMP/backup.json"

echo "Validating expected decision ids + versions ..."
python3 - "$TMP/backup.json" "$EXPECTED" <<'PYEOF'
import json, sys
doc = json.load(open(sys.argv[1]))
expected = {}
for item in sys.argv[2].split(","):
    if ":" not in item:
        sys.exit(f"bad EXPECTED entry {item!r} (want id:version)")
    k, v = item.split(":", 1)
    expected[k.strip()] = int(v)
if doc.get("format") != "nereidsage-decisions" or doc.get("format_version") != 1:
    sys.exit(f"unsupported backup format: {doc.get('format')} v{doc.get('format_version')}")
versions = {}
for d in doc.get("decisions", []):
    versions.setdefault(d["id"], set()).add(d["version"])
for did, minv in expected.items():
    if not any(v >= minv for v in versions.get(did, set())):
        sys.exit(f"FAIL-CLOSED: {did} missing or stale (want >= v{minv}, have {sorted(versions.get(did, set()))})")
    if doc.get("active", {}).get(did) not in versions.get(did, set()):
        sys.exit(f"FAIL-CLOSED: {did} has no active pointer to a backed-up version")
print("backup OK: " + ", ".join(f"{k} v{doc['active'][k]}" for k in sorted(expected)))
PYEOF

# Filter the backup to EXPECTED ids only: the edge database must hold
# only the decisions it evaluates (step-gate), not the cloud's plan-gate.
# Restore replaces the edge decision set, so non-EXPECTED decisions are
# dropped from the edge instance on purpose.
echo "Filtering backup to EXPECTED decision ids ..."
python3 - "$TMP/backup.json" "$TMP/filtered.json" "$EXPECTED" <<'PYEOF'
import json, sys
doc = json.load(open(sys.argv[1]))
keep = {item.strip().split(":", 1)[0] for item in sys.argv[3].split(",")}
filtered = {
    "format": doc["format"],
    "format_version": doc["format_version"],
    "exported_at": doc.get("exported_at"),
    "decisions": [d for d in doc["decisions"] if d["id"] in keep],
    "active": {k: v for k, v in doc.get("active", {}).items() if k in keep},
}
json.dump(filtered, open(sys.argv[2], "w"))
print(f"filtered: {sorted(keep)} ({len(filtered['decisions'])} versions)")
PYEOF

echo "Restoring to $EDGE_BASE_URL (whole-set replace of the filtered set) ..."
curl -fsS -X POST -H "Authorization: Bearer $EDGE_TOKEN" \
  -H "Content-Type: application/json" \
  --data-binary @"$TMP/filtered.json" \
  "$EDGE_BASE_URL/api/v1/sage/backup/restore?confirm=true" -o "$TMP/restore.json"

echo "Verifying edge state ..."
python3 - "$TMP/restore.json" "$EDGE_BASE_URL" "$EDGE_TOKEN" "$EXPECTED" <<'PYEOF'
import json, sys, urllib.request
restore = json.load(open(sys.argv[1]))
edge, token, expected = sys.argv[2], sys.argv[3], sys.argv[4]
for item in expected.split(","):
    did, minv = item.split(":", 1)
    req = urllib.request.Request(f"{edge}/api/v1/sage/decisions/{did}",
                                 headers={"Authorization": f"Bearer {token}"})
    with urllib.request.urlopen(req) as resp:
        d = json.load(resp)
    if d.get("version", 0) < int(minv) or d.get("status") != "active":
        sys.exit(f"VERIFY FAILED: {did} on edge is v{d.get('version')} status={d.get('status')} (want >= v{minv} active)")
    print(f"  {did}: v{d['version']} active")
print(f"sync complete: {restore.get('restored', '?')} decisions, {restore.get('active', '?')} active")
PYEOF
