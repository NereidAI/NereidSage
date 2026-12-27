// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/NereidAI/NereidSage/internal/binding"
	"github.com/NereidAI/NereidSage/internal/engine"
	"github.com/NereidAI/NereidSage/internal/httpapi"
	"github.com/NereidAI/NereidSage/internal/store"
)

func serveWithHeader(t *testing.T, h http.Handler, method, target, body string, kv ...string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer secret")
	for i := 0; i+1 < len(kv); i += 2 {
		req.Header.Set(kv[i], kv[i+1])
	}
	h.ServeHTTP(rec, req)
	return rec
}

func TestMetricsAndRequestID(t *testing.T) {
	h := httpapi.New(store.New(), binding.NewMemoryStore(), fakeCompiler{}, engine.NewRegistry(), "secret").Handler()

	// Healthz and /metrics stay reachable without the token.
	rec := serve(t, h, "GET", "/metrics", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "nereidsage_http_requests_total") {
		t.Fatalf("metrics without token: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Fatal("X-Request-Id header missing")
	}

	// Authenticated decision create + evaluate, then verify counters.
	req := serveWithHeader(t, h, "POST", "/api/v1/sage/decisions", `{"jdm":{}}`, "X-Decision-ID", "rule")
	if req.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", req.Code, req.Body.String())
	}
	ev := serveWithHeader(t, h, "POST", "/api/v1/sage/decisions/rule/evaluate", `{"input":{}}`, "X-Decision-ID", "rule")
	if ev.Code != http.StatusOK {
		t.Fatalf("evaluate: %d %s", ev.Code, ev.Body.String())
	}

	// Re-issue an authenticated request carrying a client request id.
	rec = serveWithHeader(t, h, "GET", "/api/v1/sage/decisions", "", "X-Request-Id", "trace-123")
	if rec.Header().Get("X-Request-Id") != "trace-123" {
		t.Fatalf("request id not echoed: %q", rec.Header().Get("X-Request-Id"))
	}

	body := serve(t, h, "GET", "/metrics", "").Body.String()
	for _, want := range []string{
		`nereidsage_http_requests_total{method="POST",path="/api/v1/sage/decisions",status="201"} 1`,
		`nereidsage_http_requests_total{method="POST",path="/api/v1/sage/decisions/rule/evaluate",status="200"} 1`,
		`nereidsage_evaluations_total{decision_id="rule",result="ok"} 1`,
		`nereidsage_evaluation_duration_seconds{decision_id="rule",le="+Inf"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %q\n%s", want, body)
		}
	}
}
