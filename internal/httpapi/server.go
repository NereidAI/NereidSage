// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

// Package httpapi implements the NereidSage management REST plane
// (docs/design.md §4). It is transport-only: decisions live in the
// store, evaluation lives in the engine.
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/NereidAI/NereidSage/internal/engine"
	"github.com/NereidAI/NereidSage/internal/store"
)

// Server is the management API.
type Server struct {
	store  store.Store
	engine engine.DecisionEngine
	token  string // bearer token; empty disables auth (local dev only)
}

// New builds a management API server.
func New(s store.Store, e engine.DecisionEngine, token string) *Server {
	return &Server{store: s, engine: e, token: token}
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
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	return srv.auth(mux)
}

func (srv *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if srv.token != "" && !strings.HasPrefix(r.URL.Path, "/healthz") {
			if got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "); got != srv.token {
				writeError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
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
	if err := srv.engine.CreateDecision(id, body.JDM); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	d, err := srv.store.Put(id, body.JDM)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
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
	if err := srv.engine.CreateDecision(id, body.JDM); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	d, err := srv.store.Put(id, body.JDM)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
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
	// Soft delete: status disabled, audit kept.
	if err := srv.store.Deactivate(r.PathValue("id")); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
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
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "version": body.Version, "status": "active"})
}

func (srv *Server) deactivateDecision(w http.ResponseWriter, r *http.Request) {
	if err := srv.store.Deactivate(r.PathValue("id")); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": r.PathValue("id"), "status": "disabled"})
}

func (srv *Server) evaluateDecision(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Input  json.RawMessage `json:"input"`
		DryRun bool            `json:"dry_run"`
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
	// Compile on demand if the engine cache lost the decision.
	if _, err := srv.engine.Evaluate(id, body.Input); errors.Is(err, engine.ErrNotFound) {
		if cerr := srv.engine.CreateDecision(id, d.JDM); cerr != nil {
			writeError(w, http.StatusInternalServerError, cerr.Error())
			return
		}
	}
	start := time.Now()
	res, err := srv.engine.Evaluate(id, body.Input)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !body.DryRun {
		srv.store.Record(id, d.Version, body.Input, res.Output, time.Since(start).Milliseconds(), nil)
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "version": d.Version, "output": res.Output})
}

func (srv *Server) listEvaluations(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"evaluations": srv.store.Evaluations()})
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
