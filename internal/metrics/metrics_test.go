// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package metrics_test

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NereidAI/NereidSage/internal/metrics"
)

func TestHistogramBucketsAreCumulative(t *testing.T) {
	m := metrics.New()
	m.RecordRequest("GET", "/api/v1/sage/decisions", 200, 2*time.Second)
	m.RecordRequest("GET", "/api/v1/sage/decisions", 200, 100*time.Millisecond)
	m.RecordEvaluation("rule", "ok", time.Millisecond)

	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	body := rec.Body.String()
	for _, want := range []string{
		`nereidsage_http_requests_total{method="GET",path="/api/v1/sage/decisions",status="200"} 2`,
		`nereidsage_http_request_duration_seconds{method="GET",path="/api/v1/sage/decisions",le="0.05"} 0`,
		`nereidsage_http_request_duration_seconds{method="GET",path="/api/v1/sage/decisions",le="0.1"} 1`,
		`nereidsage_http_request_duration_seconds{method="GET",path="/api/v1/sage/decisions",le="+Inf"} 2`,
		`nereidsage_evaluations_total{decision_id="rule",result="ok"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %q\n%s", want, body)
		}
	}
}
