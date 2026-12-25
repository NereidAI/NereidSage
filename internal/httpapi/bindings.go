// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package httpapi

import (
	"errors"
	"net/http"

	"github.com/NereidAI/NereidSage/internal/binding"
)

func (srv *Server) createBinding(w http.ResponseWriter, r *http.Request) {
	var b binding.Binding
	if err := decodeJSON(r, &b); err != nil {
		writeError(w, http.StatusBadRequest, "invalid binding document: "+err.Error())
		return
	}
	if b.ID == "" {
		b.ID = r.Header.Get("X-Binding-ID")
	}
	b.Normalize()
	if err := b.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	created, err := srv.bindings.Create(b)
	if errors.Is(err, binding.ErrExists) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (srv *Server) listBindings(w http.ResponseWriter, _ *http.Request) {
	all := srv.bindings.List()
	if all == nil {
		all = []binding.Binding{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"bindings": all})
}

func (srv *Server) getBinding(w http.ResponseWriter, r *http.Request) {
	b, err := srv.bindings.Get(r.PathValue("id"))
	if errors.Is(err, binding.ErrNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (srv *Server) replaceBinding(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var b binding.Binding
	if err := decodeJSON(r, &b); err != nil {
		writeError(w, http.StatusBadRequest, "invalid binding document: "+err.Error())
		return
	}
	b.ID = id
	b.Normalize()
	if err := b.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := srv.bindings.Replace(b)
	if errors.Is(err, binding.ErrNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (srv *Server) deleteBinding(w http.ResponseWriter, r *http.Request) {
	if err := srv.bindings.Delete(r.PathValue("id")); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (srv *Server) enableBinding(w http.ResponseWriter, r *http.Request) {
	srv.toggleBinding(w, r, true)
}

func (srv *Server) disableBinding(w http.ResponseWriter, r *http.Request) {
	srv.toggleBinding(w, r, false)
}

func (srv *Server) toggleBinding(w http.ResponseWriter, r *http.Request, enabled bool) {
	b, err := srv.bindings.SetEnabled(r.PathValue("id"), enabled)
	if errors.Is(err, binding.ErrNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (srv *Server) listActionRuns(w http.ResponseWriter, _ *http.Request) {
	runs := srv.bindings.ActionRuns()
	if runs == nil {
		runs = []binding.ActionRun{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"action_runs": runs})
}
