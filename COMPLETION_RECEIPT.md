PRODUCT: NereidSage
START_COMMIT / BRANCH: 92698c162379346cd959e98b4de876eee6417a9c / feat/postgres-store
FILES_CHANGED:
  - README.md: updated status line to document Agentic Foundation v0.0.1 gate packages landed
  - docs/sage-dual-instance.md: comprehensive rewrite documenting cloud/edge decision packages, versions, input/output schemas, reason codes, provisioning, and availability boundaries
CONTRACTS_IMPLEMENTED:
  - Cloud Plan gate: nereid-pilot-plan-gate/v1 with Zen JDM package evaluating schema_version 2 Plan/Mission inputs
  - Edge Mission/capability gate: nereid-agent-mission-gate/v1 with Zen JDM package evaluating normalized capability calls and Mission steps
  - Input schema: decisions/gate-input-v1.schema.json with sage.gate-input/v1 version
  - Canonical hash vectors: internal/engine/testdata/vectors/canonical-hash.json (10 vectors, mirrored from NereidPilot)
  - Gate test vectors: internal/engine/testdata/vectors/gate-cases.json (85+ cases covering read/stop/write/media/maintenance/version/hash/catalog validation)
  - Reason code dictionary: 24 stable codes (OK_READ, OK_STOP_DETERMINISTIC, OK_WRITE_CONFIRMED, CONFIRM_REQUIRED_WRITE, DENY_MALFORMED_INPUT, DENY_UNKNOWN_CAPABILITY, DENY_UNKNOWN_TOOL, DENY_UNSUPPORTED_VERSION, DENY_RISK_SAFETY_FORBIDDEN, DENY_RISK_MISMATCH, DENY_TOOL_MISMATCH, DENY_FLAG_MISMATCH, DENY_INVALID_PARAMS, DENY_BAD_HASH, DENY_CAPABILITY_NOT_DECLARED, DENY_DEVICE_NOT_READY, DENY_BATTERY_LOW, DENY_GRANT_REQUIRED, DENY_BUDGET_EXCEEDED, DENY_AUTHORIZATION_DENIED, plus legacy codes)
  - Output contract: result (allow/deny/confirm_required), reason_codes (always array), trace_ref, decision_ref
TESTS_RUN_AND_RESULT:
  - make test: ALL Gates pass (internal/engine: TestProvisionedDecisionPackages, TestNormalizedInputSchemaDocument, TestCanonicalHashVectorMirror; internal/httpapi: TestEvaluateContractAndDryRun, TestProvisioningBackupArtifactsRestore, TestProvisionedDecisionsRejectMalformedAndHoldSafety, TestEvaluateBearerMiddleware, TestEvaluateWithoutTokenConfiguredRequiresNoAuth; all other packages)
  - go vet ./...: 0 issues
  - gofmt -l: 0 files needing formatting
  - CGO_ENABLED=1 required for Zen FFI binding; local toolchain verified
  - Skipped: PostgreSQL-dependent tests (SAGE_TEST_DATABASE_URL not set) - expected in local dev
NOT_IMPLEMENTED_OR_DEFERRED:
  - NereidAgent input migration to send normalized fields (mode, tool, catalog/media coordinate, device_capabilities, confirmation/grant fields, Mission fields) — owned by NereidAgent repo
  - Operators provisioning nereid-pilot-plan-gate v1 on cloud and nereid-agent-mission-gate v1 on edge — deployment operation, not code change
  - `?version=` pinned evaluation on the REST API — tracked as future enhancement (see §6 of sage-dual-instance.md)
  - Joint smoke: Pilot -> cloud nereid-pilot-plan-gate -> Link -> Agent -> edge nereid-agent-mission-gate, with audit parity — cross-repo integration, not NereidSage-alone scope
  - Legacy decision retirement/migration plan (plan-gate -> nereid-pilot-plan-gate, step-gate -> nereid-agent-mission-gate mapping) — documented in §6 of sage-dual-instance.md, no silent rename
CROSS_REPO_HANDOFFS:
  - NereidAgent: edge input builder at ../NereidAgent/nereid_agent/tools.py:463-482 _sage_input omits normalized fields (mode, mission_schema_version, mission_id, device_capabilities, confirmation/grant fields); new edge gate fails closed on old shape. Handoff: migrate _sage_input to send full normalized contract.
  - NereidPilot: cloud package already aligned; no NereidSage changes needed.
  - NereidEdge/NereidLink: no changes needed to NereidSage.
BLOCKERS_REQUIRING_OWNER_DECISION:
  - None for NereidSage code itself; all blocks are cross-repo (NereidAgent input migration) or deployment operations (provisioning).
SECRETS_OR_CREDENTIALS_ADDED: no
SIBLING_REPOSITORIES_MODIFIED: no