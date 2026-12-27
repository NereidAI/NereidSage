// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

// Package httpapi implements the NereidSage management REST plane
// (docs/design.md §4). It is transport-only: versions and audit live in
// the store, compilation and atomic activation in the engine registry.
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/NereidAI/NereidSage/internal/binding"
	"github.com/NereidAI/NereidSage/internal/engine"
	"github.com/NereidAI/NereidSage/internal/metrics"
	"github.com/NereidAI/NereidSage/internal/store"
)

// Server is the management API.
type Server struct {
	store    store.Store
	bindings binding.Store
	compiler engine.Compiler
	registry *engine.Registry
	token    string // bearer token; empty disables auth (local dev only)
	metrics  *metrics.Metrics
}

// New builds a management API server.
func New(s store.Store, b binding.Store, c engine.Compiler, r *engine.Registry, token string) *Server {
	return &Server{store: s, bindings: b, compiler: c, registry: r, token: token, metrics: metrics.New()}
}

// Handler returns the routed HTTP handler.
func (srv *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/sage/decisions", srv.createDecision)
	mux.HandleFunc("PUT /api/v1/sage/decisions/{id}", srv.replaceDecision)
	mux.HandleFunc("GET /api/v1/sage/decisions", srv.listDecisions)
	mux.HandleFunc("GET /api/v1/sage/decisions/{id}", srv.getDecision)
	mux.HandleFunc("DELETE /api/v1/sage/decisions/{id}", srv.deleteDecision)
	mux.HandleFunc("POST /api/v1/sage/decisions/{id}/activate", srv.activateDecision)
	mux.HandleFunc("POST /api/v1/sage/decisions/{id}/deactivate", srv.deactivateDecision)
	mux.HandleFunc("POST /api/v1/sage/decisions/{id}/evaluate", srv.evaluateDecision)
	mux.HandleFunc("GET /api/v1/sage/evaluations", srv.listEvaluations)
	mux.HandleFunc("GET /api/v1/sage/backup", srv.exportBackup)
	mux.HandleFunc("POST /api/v1/sage/backup/restore", srv.restoreBackup)
	mux.HandleFunc("POST /api/v1/sage/bindings", srv.createBinding)
	mux.HandleFunc("GET /api/v1/sage/bindings", srv.listBindings)
	mux.HandleFunc("GET /api/v1/sage/bindings/{id}", srv.getBinding)
	mux.HandleFunc("PUT /api/v1/sage/bindings/{id}", srv.replaceBinding)
	mux.HandleFunc("DELETE /api/v1/sage/bindings/{id}", srv.deleteBinding)
	mux.HandleFunc("POST /api/v1/sage/bindings/{id}/enable", srv.enableBinding)
	mux.HandleFunc("POST /api/v1/sage/bindings/{id}/disable", srv.disableBinding)
	mux.HandleFunc("GET /api/v1/sage/action-runs", srv.listActionRuns)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("GET /metrics", srv.metrics.Handler().ServeHTTP)
	return srv.instrument(srv.auth(mux))
}

// instrument assigns a request ID, records request metrics and logs one
// line per request. The ID is echoed back as X-Request-Id.
func (srv *Server) instrument(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		reqID := r.Header.Get("X-Request-Id")
		if reqID == "" {
			reqID = fmt.Sprintf("req-%d", time.Now().UnixNano())
		}
		w.Header().Set("X-Request-Id", reqID)
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		srv.metrics.RecordRequest(r.Method, r.URL.Path, rec.status, time.Since(start))
		// Strip control characters so request-controlled values cannot
		// inject log newlines into the one-line-per-request format.
		//nolint:gosec // G706: all arguments pass through safeLogValue first.
		log.Printf("request_id=%q method=%q path=%q status=%d duration_ms=%d",
			safeLogValue(reqID), safeLogValue(r.Method), safeLogValue(r.URL.Path),
			rec.status, time.Since(start).Milliseconds())
	})
}

// safeLogValue removes control characters (including CR/LF) from a value
// before it is written to the request log.
func safeLogValue(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '-'
		}
		return r
	}, s)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(status int) {
	s.status = status
	s.ResponseWriter.WriteHeader(status)
}

func (srv *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if srv.token != "" && !strings.HasPrefix(r.URL.Path, "/healthz") && !strings.HasPrefix(r.URL.Path, "/metrics") {
			if got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "); got != srv.token {
				writeError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// publishVersion persists a new version, compiles it and retains it.
// The first version becomes active immediately; later versions wait for
// an explicit activate call.
func (srv *Server) publishVersion(id string, jdm json.RawMessage) (store.Decision, int, error) {
	d, err := srv.store.Put(id, jdm)
	if err != nil {
		return store.Decision{}, http.StatusInternalServerError, err
	}
	compiled, err := srv.compiler.Compile(jdm)
	if err != nil {
		return store.Decision{}, http.StatusBadRequest, err
	}
	srv.registry.AddVersion(id, d.Version, compiled)
	if d.Status == store.StatusActive {
		if err := srv.registry.Activate(id, d.Version); err != nil {
			return store.Decision{}, http.StatusInternalServerError, err
		}
	}
	return d, http.StatusOK, nil
}

func (srv *Server) createDecision(w http.ResponseWriter, r *http.Request) {
	var body struct {
		JDM json.RawMessage `json:"jdm"`
	}
	if err := decodeJSON(r, &body); err != nil || body.JDM == nil {
		writeError(w, http.StatusBadRequest, "jdm is required")
		return
	}
	id := r.Header.Get("X-Decision-ID")
	if id == "" {
		id = fmt.Sprintf("decision-%d", time.Now().UnixNano())
	}
	d, status, err := srv.publishVersion(id, body.JDM)
	if err != nil {
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (srv *Server) replaceDecision(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		JDM json.RawMessage `json:"jdm"`
	}
	if err := decodeJSON(r, &body); err != nil || body.JDM == nil {
		writeError(w, http.StatusBadRequest, "jdm is required")
		return
	}
	d, status, err := srv.publishVersion(id, body.JDM)
	if err != nil {
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (srv *Server) listDecisions(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"decisions": srv.store.List()})
}

func (srv *Server) getDecision(w http.ResponseWriter, r *http.Request) {
	d, err := srv.store.Get(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (srv *Server) deleteDecision(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := srv.store.Deactivate(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	srv.registry.Deactivate(id)
	w.WriteHeader(http.StatusNoContent)
}

func (srv *Server) activateDecision(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Version int `json:"version"`
	}
	_ = decodeJSON(r, &body)
	if body.Version == 0 {
		v, err := srv.store.LatestVersion(id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		body.Version = v
	}
	if err := srv.store.Activate(id, body.Version); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// After a restart the registry is empty: recompile the requested
	// version from the persisted JDM.
	if _, ok := srv.registry.ActiveVersion(id); !ok {
		d, err := srv.store.GetVersion(id, body.Version)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		compiled, err := srv.compiler.Compile(d.JDM)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		srv.registry.AddVersion(id, body.Version, compiled)
	}
	if err := srv.registry.Activate(id, body.Version); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "version": body.Version, "status": "active"})
}

func (srv *Server) deactivateDecision(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := srv.store.Deactivate(id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	srv.registry.Deactivate(id)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "disabled"})
}

// ensureActive compiles the persisted active version into the registry
// when the in-memory snapshot lost it (process restart).
func (srv *Server) ensureActive(id string, d store.Decision) error {
	if v, ok := srv.registry.ActiveVersion(id); ok && v == d.Version {
		return nil
	}
	compiled, err := srv.compiler.Compile(d.JDM)
	if err != nil {
		return err
	}
	srv.registry.AddVersion(id, d.Version, compiled)
	return srv.registry.Activate(id, d.Version)
}

func (srv *Server) evaluateDecision(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Input  json.RawMessage `json:"input"`
		DryRun bool            `json:"dry_run"`
		Trace  bool            `json:"trace"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Input == nil {
		writeError(w, http.StatusBadRequest, "input is required")
		return
	}
	d, err := srv.store.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err := srv.ensureActive(id, d); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	start := time.Now()
	res, err := srv.registry.Evaluate(id, body.Input, body.Trace)
	if err != nil {
		srv.metrics.RecordEvaluation(id, "error", time.Since(start))
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	srv.metrics.RecordEvaluation(id, "ok", time.Since(start))
	if !body.DryRun {
		srv.store.Record(id, d.Version, "", "", body.Input, res.Output, time.Since(start).Milliseconds(), res.Trace)
	}
	resp := map[string]any{"id": id, "version": d.Version, "output": res.Output}
	if body.Trace && res.Trace != nil {
		resp["trace"] = res.Trace
	}
	writeJSON(w, http.StatusOK, resp)
}

func (srv *Server) listEvaluations(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"evaluations": srv.store.Evaluations()})
}

func (srv *Server) exportBackup(w http.ResponseWriter, _ *http.Request) {
	b := srv.store.Backup()
	filename := fmt.Sprintf("nereidsage-backup-%s.json", time.Now().UTC().Format("20060102T150405Z"))
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	writeJSON(w, http.StatusOK, b)
}

// compiledVersion is a pre-flight compilation result for restore.
type compiledVersion struct {
	id      string
	version int
	c       engine.Compiled
}

func (srv *Server) restoreBackup(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("confirm") != "true" {
		writeError(w, http.StatusBadRequest, "restore replaces the whole decision set; repeat with ?confirm=true")
		return
	}
	var b store.Backup
	if err := decodeJSON(r, &b); err != nil {
		writeError(w, http.StatusBadRequest, "invalid backup document: "+err.Error())
		return
	}
	if err := b.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Compile every version before touching the store, so a bad JDM
	// leaves the running service untouched.
	built := make([]compiledVersion, 0, len(b.Decisions))
	for _, d := range b.Decisions {
		c, err := srv.compiler.Compile(d.JDM)
		if err != nil {
			for _, cv := range built {
				cv.c.Close()
			}
			writeError(w, http.StatusBadRequest,
				fmt.Sprintf("decision %q v%d does not compile: %v", d.ID, d.Version, err))
			return
		}
		built = append(built, compiledVersion{id: d.ID, version: d.Version, c: c})
	}

	if err := srv.store.Restore(b); err != nil {
		for _, cv := range built {
			cv.c.Close()
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Rebuild the compiled registry to match the restored state.
	srv.registry.Reset()
	for _, cv := range built {
		srv.registry.AddVersion(cv.id, cv.version, cv.c)
	}
	for id, v := range b.Active {
		if err := srv.registry.Activate(id, v); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"restored": len(b.Decisions),
		"active":   len(b.Active),
	})
}

func decodeJSON(r *http.Request, v any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if err != nil {
		return err
	}
	if len(body) == 0 {
		body = []byte("{}")
	}
	return json.Unmarshal(body, v)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{"message": msg, "status": status}})
}
