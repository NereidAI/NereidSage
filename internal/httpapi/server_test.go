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

// fakeEngine is a DecisionEngine stand-in: it accepts any JDM and
// echoes the input back as output.
type fakeEngine struct{}

func (fakeEngine) CreateDecision(string, []byte) error { return nil }
func (fakeEngine) Evaluate(id string, input json.RawMessage) (engine.Result, error) {
	return engine.Result{Output: input}, nil
}
func (fakeEngine) EvaluateWithTrace(id string, input json.RawMessage) (engine.Result, error) {
	return engine.Result{Output: input}, nil
}
func (fakeEngine) Batch(inputs []engine.BatchInput) ([]engine.Result, error) {
	out := make([]engine.Result, 0, len(inputs))
	for _, in := range inputs {
		out = append(out, engine.Result{Output: in.Input})
	}
	return out, nil
}
func (fakeEngine) DeleteDecision(string) error { return nil }
func (fakeEngine) Close() error                { return nil }

func TestCreateThenEvaluate(t *testing.T) {
	h := httpapi.New(store.New(), fakeEngine{}, "").Handler()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/sage/decisions", strings.NewReader(`{"jdm":{"nodes":[]}}`))
	req.Header.Set("X-Decision-ID", "rule")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest("POST", "/api/v1/sage/decisions/rule/evaluate", strings.NewReader(`{"input":{"x":1}}`))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("evaluate: %d %s", rec.Code, rec.Body.String())
	}
}

func TestEmptyListIsArray(t *testing.T) {
	h := httpapi.New(store.New(), fakeEngine{}, "").Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/sage/decisions", nil))
	if !strings.Contains(rec.Body.String(), `"decisions":[]`) {
		t.Fatalf("empty list must emit [], got %s", rec.Body.String())
	}
}

func TestAuthRequiredWhenTokenSet(t *testing.T) {
	h := httpapi.New(store.New(), fakeEngine{}, "secret").Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/sage/decisions", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d", rec.Code)
	}
}
