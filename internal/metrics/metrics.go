// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

// Package metrics exposes Prometheus text metrics for the management
// REST plane. It uses only the standard library so the service gains no
// observability dependency; scrape GET /metrics with a Prometheus
// server or any other text-format consumer.
package metrics

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Histogram buckets in seconds for request/evaluation durations.
var durationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10, 30}

type histogram struct {
	buckets []int64 // cumulative counts per bucket, plus +Inf in the last slot
	count   int64
	sum     float64
}

// Metrics collects request and evaluation counters in memory.
type Metrics struct {
	mu sync.Mutex

	requests  map[string]int64 // key: method|path|status
	durations map[string]*histogram
	evals     map[string]int64 // key: decision_id|result
	evalDur   map[string]*histogram
}

// New returns an empty Metrics instance.
func New() *Metrics {
	return &Metrics{
		requests:  map[string]int64{},
		durations: map[string]*histogram{},
		evals:     map[string]int64{},
		evalDur:   map[string]*histogram{},
	}
}

// RecordRequest counts one HTTP request and its duration.
func (m *Metrics) RecordRequest(method, path string, status int, d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := fmt.Sprintf("%s|%s|%d", method, path, status)
	m.requests[key]++
	m.observe(m.durations, fmt.Sprintf("%s|%s", method, path), d)
}

// RecordEvaluation counts one decision evaluation and its duration.
func (m *Metrics) RecordEvaluation(decisionID, result string, d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.evals[fmt.Sprintf("%s|%s", decisionID, result)]++
	m.observe(m.evalDur, decisionID, d)
}

func (m *Metrics) observe(store map[string]*histogram, key string, d time.Duration) {
	h, ok := store[key]
	if !ok {
		h = &histogram{buckets: make([]int64, len(durationBuckets)+1)}
		store[key] = h
	}
	secs := d.Seconds()
	// Prometheus buckets are cumulative: every bucket whose bound is >=
	// the observation counts it.
	for i, bound := range durationBuckets {
		if secs <= bound {
			h.buckets[i]++
		}
	}
	h.buckets[len(durationBuckets)]++ // +Inf bucket
	h.count++
	h.sum += secs
}

// Handler serves the Prometheus text exposition format.
func (m *Metrics) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(m.render()))
	})
}

func (m *Metrics) render() string {
	m.mu.Lock()
	defer m.mu.Unlock()

	var b strings.Builder
	b.WriteString("# HELP nereidsage_http_requests_total HTTP requests handled by the management API.\n")
	b.WriteString("# TYPE nereidsage_http_requests_total counter\n")
	for _, key := range sortedKeys(m.requests) {
		parts := strings.Split(key, "|")
		fmt.Fprintf(&b, "nereidsage_http_requests_total{method=%q,path=%q,status=%q} %d\n",
			parts[0], parts[1], parts[2], m.requests[key])
	}

	b.WriteString("# HELP nereidsage_http_request_duration_seconds Duration of HTTP requests in seconds.\n")
	b.WriteString("# TYPE nereidsage_http_request_duration_seconds histogram\n")
	for _, key := range sortedKeys(m.durations) {
		parts := strings.Split(key, "|")
		h := m.durations[key]
		fmt.Fprintf(&b, "nereidsage_http_request_duration_seconds{method=%q,path=%q,le=%q} %d\n",
			parts[0], parts[1], "+Inf", h.buckets[len(h.buckets)-1])
		for i, bound := range durationBuckets {
			fmt.Fprintf(&b, "nereidsage_http_request_duration_seconds{method=%q,path=%q,le=%q} %d\n",
				parts[0], parts[1], strconv.FormatFloat(bound, 'g', -1, 64), h.buckets[i])
		}
		fmt.Fprintf(&b, "nereidsage_http_request_duration_seconds{method=%q,path=%q} %d\n",
			parts[0], parts[1], h.count)
		fmt.Fprintf(&b, "nereidsage_http_request_duration_seconds_sum{method=%q,path=%q} %s\n",
			parts[0], parts[1], strconv.FormatFloat(h.sum, 'g', -1, 64))
	}

	b.WriteString("# HELP nereidsage_evaluations_total Decision evaluations performed.\n")
	b.WriteString("# TYPE nereidsage_evaluations_total counter\n")
	for _, key := range sortedKeys(m.evals) {
		parts := strings.Split(key, "|")
		fmt.Fprintf(&b, "nereidsage_evaluations_total{decision_id=%q,result=%q} %d\n",
			parts[0], parts[1], m.evals[key])
	}

	b.WriteString("# HELP nereidsage_evaluation_duration_seconds Duration of decision evaluations in seconds.\n")
	b.WriteString("# TYPE nereidsage_evaluation_duration_seconds histogram\n")
	for _, key := range sortedKeys(m.evalDur) {
		h := m.evalDur[key]
		fmt.Fprintf(&b, "nereidsage_evaluation_duration_seconds{decision_id=%q,le=%q} %d\n",
			key, "+Inf", h.buckets[len(h.buckets)-1])
		for i, bound := range durationBuckets {
			fmt.Fprintf(&b, "nereidsage_evaluation_duration_seconds{decision_id=%q,le=%q} %d\n",
				key, strconv.FormatFloat(bound, 'g', -1, 64), h.buckets[i])
		}
		fmt.Fprintf(&b, "nereidsage_evaluation_duration_seconds{decision_id=%q} %d\n", key, h.count)
		fmt.Fprintf(&b, "nereidsage_evaluation_duration_seconds_sum{decision_id=%q} %s\n",
			key, strconv.FormatFloat(h.sum, 'g', -1, 64))
	}
	return b.String()
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
