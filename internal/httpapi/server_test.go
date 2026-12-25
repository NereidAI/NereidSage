// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/NereidAI/NereidSage/internal/engine"
	"github.com/NereidAI/NereidSage/internal/httpapi"
	"github.com/NereidAI/NereidSage/internal/store"
)

// fakeCompiled echoes the input back as output.
type fakeCompiled struct{}

func (fakeCompiled) Evaluate(input json.RawMessage, _ bool) (engine.Result, error) {
	return engine.Result{Output: input}, nil
}
func (fakeCompiled) Close() {}

type fakeCompiler struct{}

func (fakeCompiler) Compile(jdm []byte) (engine.Compiled, error) {
	if !json.Valid(jdm) {
		return nil, engine.ErrNotFound
	}
	return fakeCompiled{}, nil
}
func (fakeCompiler) Close() error { return nil }

func newHandler() http.Handler {
	return httpapi.New(store.New(), fakeCompiler{}, engine.NewRegistry(), "").Handler()
}

func serve(t *testing.T, h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, reader))
	return rec
}

func TestCreateThenEvaluate(t *testing.T) {
	h := newHandler()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/sage/decisions", strings.NewReader(`{"jdm":{"nodes":[]}}`))
	req.Header.Set("X-Decision-ID", "rule")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}

	rec = serve(t, h, "POST", "/api/v1/sage/decisions/rule/evaluate", `{"input":{"x":1}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("evaluate: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"version":1`) {
		t.Fatalf("response missing version: %s", rec.Body.String())
	}
}

func TestEmptyListIsArray(t *testing.T) {
	rec := serve(t, newHandler(), "GET", "/api/v1/sage/decisions", "")
	if !strings.Contains(rec.Body.String(), `"decisions":[]`) {
		t.Fatalf("empty list must emit [], got %s", rec.Body.String())
	}
}

func TestAuthRequiredWhenTokenSet(t *testing.T) {
	h := httpapi.New(store.New(), fakeCompiler{}, engine.NewRegistry(), "secret").Handler()
	rec := serve(t, h, "GET", "/api/v1/sage/decisions", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d", rec.Code)
	}
}

func TestVersionActivationAndRollback(t *testing.T) {
	h := newHandler()

	mustCreate := func(body string) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/v1/sage/decisions", strings.NewReader(body))
		req.Header.Set("X-Decision-ID", "rule")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
		}
	}

	// v1 is active immediately.
	mustCreate(`{"jdm":{"v":1}}`)
	rec := serve(t, h, "POST", "/api/v1/sage/decisions/rule/evaluate", `{"input":{"a":1}}`)
	if !strings.Contains(rec.Body.String(), `"version":1`) {
		t.Fatalf("want active v1, got %s", rec.Body.String())
	}

	// v2 is retained but NOT active until activate.
	mustCreate(`{"jdm":{"v":2}}`)
	rec = serve(t, h, "POST", "/api/v1/sage/decisions/rule/evaluate", `{"input":{"a":1}}`)
	if !strings.Contains(rec.Body.String(), `"version":1`) {
		t.Fatalf("new version must stay inactive until activation, got %s", rec.Body.String())
	}

	rec = serve(t, h, "POST", "/api/v1/sage/decisions/rule/activate", `{"version":2}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"version":2`) {
		t.Fatalf("activate v2: %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(t, h, "POST", "/api/v1/sage/decisions/rule/evaluate", `{"input":{"a":1}}`)
	if !strings.Contains(rec.Body.String(), `"version":2`) {
		t.Fatalf("want active v2, got %s", rec.Body.String())
	}

	// Rollback to v1.
	rec = serve(t, h, "POST", "/api/v1/sage/decisions/rule/activate", `{"version":1}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("rollback: %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(t, h, "POST", "/api/v1/sage/decisions/rule/evaluate", `{"input":{"a":1}}`)
	if !strings.Contains(rec.Body.String(), `"version":1`) {
		t.Fatalf("rollback should serve v1, got %s", rec.Body.String())
	}
}

// badCompiler rejects JDM containing the marker, to exercise restore
// pre-flight compilation failure.
type badCompiler struct{}

func (badCompiler) Compile(jdm []byte) (engine.Compiled, error) {
	if strings.Contains(string(jdm), `"bad"`) {
		return nil, engine.ErrNotFound
	}
	return fakeCompiled{}, nil
}
func (badCompiler) Close() error { return nil }

func TestBackupExportThenRestore(t *testing.T) {
	srcStore := store.New()
	h1 := httpapi.New(srcStore, fakeCompiler{}, engine.NewRegistry(), "").Handler()

	create := func(h http.Handler, id, body string) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/v1/sage/decisions", strings.NewReader(body))
		req.Header.Set("X-Decision-ID", id)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s: %d %s", id, rec.Code, rec.Body.String())
		}
	}
	create(h1, "rule", `{"jdm":{"v":1}}`)
	if rec := serve(t, h1, "PUT", "/api/v1/sage/decisions/rule", `{"jdm":{"v":2}}`); rec.Code != http.StatusOK {
		t.Fatalf("put v2: %d %s", rec.Code, rec.Body.String())
	}
	serve(t, h1, "POST", "/api/v1/sage/decisions/rule/activate", `{"version":2}`)
	create(h1, "other", `{"jdm":{"a":1}}`)

	rec := serve(t, h1, "GET", "/api/v1/sage/backup", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("export: %d", rec.Code)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
		t.Fatalf("missing attachment disposition: %q", cd)
	}
	backup := rec.Body.Bytes()
	if !json.Valid(backup) || !strings.Contains(string(backup), `"format_version":1`) {
		t.Fatalf("bad backup document: %s", backup)
	}

	// Restore into a fresh service.
	dstStore := store.New()
	dstReg := engine.NewRegistry()
	h2 := httpapi.New(dstStore, fakeCompiler{}, dstReg, "").Handler()

	if rec := serve(t, h2, "POST", "/api/v1/sage/backup/restore", string(backup)); rec.Code != http.StatusBadRequest {
		t.Fatalf("restore without confirm must be 400, got %d", rec.Code)
	}
	rec = serve(t, h2, "POST", "/api/v1/sage/backup/restore?confirm=true", string(backup))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"restored":3`) {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body.String())
	}

	// Active pointer and compiled registry rebuilt: evaluate serves v2.
	rec = serve(t, h2, "POST", "/api/v1/sage/decisions/rule/evaluate", `{"input":{"x":1}}`)
	if !strings.Contains(rec.Body.String(), `"version":2`) {
		t.Fatalf("after restore want active v2, got %s", rec.Body.String())
	}
	// All versions were compiled, so rollback to v1 works immediately.
	rec = serve(t, h2, "POST", "/api/v1/sage/decisions/rule/activate", `{"version":1}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("rollback after restore: %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(t, h2, "POST", "/api/v1/sage/decisions/rule/evaluate", `{"input":{"x":1}}`)
	if !strings.Contains(rec.Body.String(), `"version":1`) {
		t.Fatalf("rollback after restore want v1, got %s", rec.Body.String())
	}

	// Malformed envelope rejected.
	rec = serve(t, h2, "POST", "/api/v1/sage/backup/restore?confirm=true", `{"format":"wrong"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad envelope want 400, got %d", rec.Code)
	}

	// Compile pre-flight failure must not touch the target store.
	h3 := httpapi.New(store.New(), badCompiler{}, engine.NewRegistry(), "").Handler()
	bad := `{"format":"nereidsage-decisions","format_version":1,"decisions":[{"id":"x","version":1,"status":"active","jdm":{"bad":true}}],"active":{"x":1}}`
	rec = serve(t, h3, "POST", "/api/v1/sage/backup/restore?confirm=true", bad)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("uncompilable restore want 400, got %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(t, h3, "GET", "/api/v1/sage/decisions", "")
	if !strings.Contains(rec.Body.String(), `"decisions":[]`) {
		t.Fatalf("failed pre-flight must leave store empty, got %s", rec.Body.String())
	}
}

func TestAuditAppendsOnlyOnNonDryRun(t *testing.T) {
	h := newHandler()
	req := httptest.NewRequest("POST", "/api/v1/sage/decisions", strings.NewReader(`{"jdm":{}}`))
	req.Header.Set("X-Decision-ID", "rule")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	serve(t, h, "POST", "/api/v1/sage/decisions/rule/evaluate", `{"input":{"x":1},"dry_run":true}`)
	serve(t, h, "POST", "/api/v1/sage/decisions/rule/evaluate", `{"input":{"x":2}}`)

	rec = serve(t, h, "GET", "/api/v1/sage/evaluations", "")
	var resp struct {
		Evaluations []map[string]any `json:"evaluations"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Evaluations) != 1 {
		t.Fatalf("dry-run must not audit; want 1 entry, got %d: %s", len(resp.Evaluations), rec.Body.String())
	}
}
