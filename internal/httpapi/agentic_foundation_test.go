// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/NereidAI/NereidSage/internal/binding"
	"github.com/NereidAI/NereidSage/internal/engine"
	"github.com/NereidAI/NereidSage/internal/httpapi"
	"github.com/NereidAI/NereidSage/internal/store"
)

const testSageToken = "test-sage-token"

func loadPackageJDM(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "decisions", name))
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(b) {
		t.Fatalf("%s is not valid JSON", name)
	}
	return string(b)
}

func newAgenticHandler(t *testing.T, token string) (http.Handler, store.Store, func()) {
	t.Helper()
	c := engine.NewZenCompiler()
	r := engine.NewRegistry()
	st := store.New()
	h := httpapi.New(st, binding.NewMemoryStore(), c, r, token).Handler()
	cleanup := func() {
		r.Close()
		_ = c.Close()
	}
	return h, st, cleanup
}

func createDecisionViaHTTP(t *testing.T, h http.Handler, id, jdm, token string) {
	t.Helper()
	body, err := json.Marshal(map[string]json.RawMessage{"jdm": json.RawMessage(jdm)})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sage/decisions", strings.NewReader(string(body)))
	req.Header.Set("X-Decision-ID", id)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %s: %d %s", id, rec.Code, rec.Body.String())
	}
}

func postEvaluate(t *testing.T, h http.Handler, id, body, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sage/decisions/"+id+"/evaluate", strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type evaluateResponse struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	Output  struct {
		Result      string          `json:"result"`
		ReasonCodes json.RawMessage `json:"reason_codes"`
		TraceRef    string          `json:"trace_ref"`
		DecisionRef string          `json:"decision_ref"`
	} `json:"output"`
	Trace json.RawMessage `json:"trace"`
}

func TestEvaluateContractAndDryRun(t *testing.T) {
	h, st, cleanup := newAgenticHandler(t, "")
	defer cleanup()

	createDecisionViaHTTP(t, h, "nereid-pilot-plan-gate", loadPackageJDM(t, "nereid-pilot-plan-gate.json"), "")
	createDecisionViaHTTP(t, h, "nereid-agent-mission-gate", loadPackageJDM(t, "nereid-agent-mission-gate.json"), "")

	planInput := `{"plan_id":"plan-vector-001","schema_version":2,"issued_by":"nereidpilot","sage_evaluation":{"decision_id":"nereid-pilot-plan-gate","version":1,"result":"allow","trace_ref":"plan/plan-vector-001"},"steps":[{"step_id":"step-1","tool":"query_device","args":{"device_id":"dev-neutral-01","capability":"status.battery","args":{}},"read_only":true,"confirmation_required":false}],"constraints":{"max_steps":3,"deadline":"2026-12-26T11:00:00+08:00","local_model_only":true},"confirmed":false}`
	rec := postEvaluate(t, h, "nereid-pilot-plan-gate",
		`{"input":`+planInput+`,"dry_run":true,"trace":true}`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("dry-run evaluate: %d %s", rec.Code, rec.Body.String())
	}
	var resp evaluateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID != "nereid-pilot-plan-gate" || resp.Version != 1 {
		t.Fatalf("response id/version: %+v", resp)
	}
	if resp.Output.Result != "allow" || resp.Output.TraceRef != "plan/plan-vector-001" ||
		resp.Output.DecisionRef != "nereid-pilot-plan-gate/v1" {
		t.Fatalf("unexpected output: %s", rec.Body.String())
	}
	if !strings.HasPrefix(strings.TrimSpace(string(resp.Output.ReasonCodes)), "[") {
		t.Fatalf("reason_codes must be an array: %s", resp.Output.ReasonCodes)
	}
	if len(resp.Trace) == 0 || string(resp.Trace) == "null" {
		t.Fatalf("trace=true must return the engine trace separately from output.trace_ref: %s", rec.Body.String())
	}
	var traceObj map[string]any
	if err := json.Unmarshal(resp.Trace, &traceObj); err != nil || len(traceObj) == 0 {
		t.Fatalf("top-level trace must be the engine trace object: %s", rec.Body.String())
	}
	if len(st.Evaluations()) != 0 {
		t.Fatalf("dry_run=true must not record an evaluation, got %d", len(st.Evaluations()))
	}

	edgeInput := `{"mode":"mission_envelope","mission_schema_version":"mission/v1","mission_id":"mission-vector-001","step_id":"s1","tenant_id":"tenant-vector","device_id":"dev-neutral-01","capability":"navigation.goal","tool":"invoke_device","risk":"write","params":{"x_m":1,"y_m":2,"theta_rad":0,"frame":"map"},"canonical_hash":"d0bdd65926469bbc9077decb735f8257f490447df063d3575805b97d60d85678","expected_canonical_hash":"d0bdd65926469bbc9077decb735f8257f490447df063d3575805b97d60d85678","catalog_version":"robot-capabilities/v1@1.0.0","device_capabilities":["status.battery","navigation.goal","locomotion.stop"],"online":true,"ready":true,"grant_id":"mission-grant-vector-001","confirm_token_present":false}`
	rec = postEvaluate(t, h, "nereid-agent-mission-gate",
		`{"input":`+edgeInput+`,"dry_run":false,"trace":false}`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("edge evaluate: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Output.Result != "allow" || resp.Output.TraceRef != "mission/mission-vector-001/step/s1" ||
		resp.Output.DecisionRef != "nereid-agent-mission-gate/v1" {
		t.Fatalf("unexpected edge output: %s", rec.Body.String())
	}
	if string(resp.Output.ReasonCodes) != `["OK_WRITE_CONFIRMED"]` {
		t.Fatalf("unexpected edge reason_codes: %s", resp.Output.ReasonCodes)
	}
	evals := st.Evaluations()
	if len(evals) != 1 || evals[0].DecisionID != "nereid-agent-mission-gate" || evals[0].Version != 1 {
		t.Fatalf("non-dry-run evaluation not recorded correctly: %+v", evals)
	}

	rec = postEvaluate(t, h, "nereid-pilot-plan-gate", `{"dry_run":true}`, "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing input must be 400, got %d %s", rec.Code, rec.Body.String())
	}
	rec = postEvaluate(t, h, "unknown-decision", `{"input":{},"dry_run":true}`, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown decision must be 404, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestProvisioningBackupArtifactsRestore(t *testing.T) {
	cases := []struct {
		name        string
		backupFile  string
		packageFile string
		decisionID  string
		input       string
		wantCode    string
	}{
		{
			name:        "cloud",
			backupFile:  "nereidsage-cloud-backup.json",
			packageFile: "nereid-pilot-plan-gate.json",
			decisionID:  "nereid-pilot-plan-gate",
			input: `{"plan_schema_version":2,"mode":"cloud_plan","plan_id":"plan-vector-001",` +
				`"steps":[{"step_id":"step-1","tool":"query_device","args":{"device_id":"dev-neutral-01","capability":"status.battery","args":{}},"read_only":true,"confirmation_required":false}],` +
				`"confirmed":false}`,
			wantCode: "OK_READ",
		},
		{
			name:        "edge",
			backupFile:  "nereidsage-edge-backup.json",
			packageFile: "nereid-agent-mission-gate.json",
			decisionID:  "nereid-agent-mission-gate",
			input: `{"mode":"mission_envelope","mission_schema_version":"mission/v1","mission_id":"mission-vector-001",` +
				`"step_id":"s9","device_id":"dev-neutral-01","capability":"locomotion.stop","risk":"stop",` +
				`"catalog_version":"robot-capabilities/v1@1.0.0"}`,
			wantCode: "OK_STOP_DETERMINISTIC",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, _, cleanup := newAgenticHandler(t, "")
			defer cleanup()

			backupBytes, err := os.ReadFile(filepath.Join("..", "..", "deploy", "provision", tc.backupFile))
			if err != nil {
				t.Fatal(err)
			}
			if !json.Valid(backupBytes) {
				t.Fatalf("%s is not valid JSON", tc.backupFile)
			}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/sage/backup/restore?confirm=true", strings.NewReader(string(backupBytes)))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("restore %s: %d %s", tc.backupFile, rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), `"restored":1`) || !strings.Contains(rec.Body.String(), `"active":1`) {
				t.Fatalf("unexpected restore response: %s", rec.Body.String())
			}

			req = httptest.NewRequest(http.MethodGet, "/api/v1/sage/decisions/"+tc.decisionID, nil)
			rec = httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("get restored decision: %d %s", rec.Code, rec.Body.String())
			}
			var got struct {
				ID      string          `json:"id"`
				Version int             `json:"version"`
				Status  string          `json:"status"`
				JDM     json.RawMessage `json:"jdm"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.ID != tc.decisionID || got.Version != 1 || got.Status != "active" {
				t.Fatalf("unexpected restored decision: id=%q version=%d status=%q", got.ID, got.Version, got.Status)
			}
			canonical, err := os.ReadFile(filepath.Join("..", "..", "decisions", tc.packageFile))
			if err != nil {
				t.Fatal(err)
			}
			var wantJDM, gotJDM any
			if err := json.Unmarshal(canonical, &wantJDM); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(got.JDM, &gotJDM); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotJDM, wantJDM) {
				t.Fatalf("restored JDM differs from canonical %s", tc.packageFile)
			}

			rec = postEvaluate(t, h, tc.decisionID, `{"input":`+tc.input+`,"dry_run":true}`, "")
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), tc.wantCode) {
				t.Fatalf("evaluate restored %s: %d %s", tc.decisionID, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestProvisionedDecisionsRejectMalformedAndHoldSafety(t *testing.T) {
	h, st, cleanup := newAgenticHandler(t, "")
	defer cleanup()
	createDecisionViaHTTP(t, h, "nereid-agent-mission-gate", loadPackageJDM(t, "nereid-agent-mission-gate.json"), "")

	rec := postEvaluate(t, h, "nereid-agent-mission-gate",
		`{"input":{"mode":"mission_envelope","mission_schema_version":"mission/v1","mission_id":"mission-vector-001","step_id":"s1","device_id":"dev-neutral-01","capability":"emergency_stop","risk":"safety","params":{},"catalog_version":"robot-capabilities/v1@1.0.0"},"dry_run":true}`,
		"")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"DENY_RISK_SAFETY_FORBIDDEN"`) {
		t.Fatalf("safety call must deny: %d %s", rec.Code, rec.Body.String())
	}
	rec = postEvaluate(t, h, "nereid-agent-mission-gate", `{"input":null,"dry_run":true}`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("null input is evaluated by the package and must return a deny output, got %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"result":"deny"`) || !strings.Contains(rec.Body.String(), `"reason_codes":["DENY_MALFORMED_INPUT"]`) {
		t.Fatalf("null input must fail closed: %s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/sage/decisions/nereid-agent-mission-gate/evaluate",
		strings.NewReader(`{"input":{},"dry_run":false}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"DENY_MALFORMED_INPUT"`) {
		t.Fatalf("empty input must fail closed: %d %s", rec.Code, rec.Body.String())
	}
	// The malformed evaluation is still recorded when dry_run=false; the
	// audit entry stores only the input hash, never raw input.
	if evals := st.Evaluations(); len(evals) != 1 {
		t.Fatalf("non-dry-run malformed evaluation audit count=%d want 1", len(evals))
	}
}

func TestEvaluateBearerMiddleware(t *testing.T) {
	h, _, cleanup := newAgenticHandler(t, testSageToken)
	defer cleanup()
	createDecisionViaHTTP(t, h, "nereid-pilot-plan-gate", loadPackageJDM(t, "nereid-pilot-plan-gate.json"), testSageToken)

	body := `{"input":{"plan_schema_version":2,"mode":"cloud_plan","plan_id":"plan-vector-001","steps":[{"step_id":"step-1","tool":"query_device","args":{"device_id":"dev-neutral-01","capability":"status.battery","args":{}},"read_only":true,"confirmation_required":false}],"confirmed":false},"dry_run":true}`

	rec := postEvaluate(t, h, "nereid-pilot-plan-gate", body, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing bearer token want 401, got %d %s", rec.Code, rec.Body.String())
	}
	rec = postEvaluate(t, h, "nereid-pilot-plan-gate", body, "wrong-token")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong bearer token want 401, got %d %s", rec.Code, rec.Body.String())
	}
	rec = postEvaluate(t, h, "nereid-pilot-plan-gate", body, testSageToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid bearer token want 200, got %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"result":"allow"`) {
		t.Fatalf("unexpected evaluate response: %s", rec.Body.String())
	}

	health := httptest.NewRecorder()
	h.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("/healthz must stay unauthenticated, got %d", health.Code)
	}
}

func TestEvaluateWithoutTokenConfiguredRequiresNoAuth(t *testing.T) {
	h, _, cleanup := newAgenticHandler(t, "")
	defer cleanup()
	createDecisionViaHTTP(t, h, "nereid-agent-mission-gate", loadPackageJDM(t, "nereid-agent-mission-gate.json"), "")

	body := `{"input":{"mode":"mission_envelope","mission_schema_version":"mission/v1","mission_id":"mission-vector-001","step_id":"s9","device_id":"dev-neutral-01","capability":"locomotion.stop","tool":"invoke_device","risk":"stop","params":{},"catalog_version":"robot-capabilities/v1@1.0.0"},"dry_run":true}`
	rec := postEvaluate(t, h, "nereid-agent-mission-gate", body, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("unset token must keep auth disabled, got %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"OK_STOP_DETERMINISTIC"`) {
		t.Fatalf("unexpected stop response: %s", rec.Body.String())
	}
}
