// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

// Command nereid-sage is the NereidSage EdgeX 4.0 App Service: Zen JDM
// decisions on EdgeX events, with a management REST plane.
//
// Modes: EdgeX mode (default) registers the management routes and a
// default pipeline on an EdgeX App Service; standalone mode
// (NEREIDSAGE_STANDALONE=true) serves the same management API on a plain
// HTTP server, for local development and CI without a keeper.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/edgexfoundry/app-functions-sdk-go/v4/pkg"
	"github.com/edgexfoundry/app-functions-sdk-go/v4/pkg/interfaces"
	"github.com/labstack/echo/v4"

	"github.com/NereidAI/NereidSage/internal/engine"
	"github.com/NereidAI/NereidSage/internal/httpapi"
	"github.com/NereidAI/NereidSage/internal/store"
)

const serviceKey = "nereid-sage"

func main() {
	token := os.Getenv("NEREIDSAGE_API_TOKEN")
	st, err := store.OpenSQLite(envOr("NEREIDSAGE_DB", "data/sage.db"))
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()
	compiler := engine.NewZenCompiler()
	defer compiler.Close()
	registry := engine.NewRegistry()
	defer registry.Close()

	if os.Getenv("NEREIDSAGE_STANDALONE") == "true" {
		addr := envOr("NEREIDSAGE_LISTEN", ":59752")
		log.Printf("nereid-sage standalone on %s", addr)
		srv := &http.Server{
			Addr:              addr,
			Handler:           httpapi.New(st, compiler, registry, token).Handler(),
			ReadHeaderTimeout: 10 * time.Second,
		}
		if err := srv.ListenAndServe(); err != nil {
			log.Fatalf("standalone server: %v", err)
		}
		return
	}

	svc, ok := pkg.NewAppService(serviceKey)
	if !ok {
		log.Fatalf("failed to create EdgeX App Service %q (is the keeper reachable?)", serviceKey)
	}
	// Management plane on the service's web server. One Echo
	// catch-all forwards every /api/v1/sage/* request to the same
	// net/http mux used in standalone mode; registering exact Echo
	// paths would not match the mux's {id}/... subtrees.
	mux := httpapi.New(st, compiler, registry, token).Handler()
	handler := func(c echo.Context) error {
		mux.ServeHTTP(c.Response(), c.Request())
		return nil
	}
	for _, route := range []struct {
		path    string
		methods []string
	}{
		{"/api/v1/sage/*", []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete}},
		{"/healthz", []string{http.MethodGet}},
	} {
		if err := svc.AddCustomRoute(route.path, interfaces.Authenticated, handler, route.methods...); err != nil {
			log.Printf("route %s: %v", route.path, err)
		}
	}

	// Default pipeline: evaluate the active decision bound to the
	// incoming event, if any; pass through otherwise. Bindings and
	// actions land in Phase 2 (docs/design.md §5).
	if err := svc.SetDefaultFunctionsPipeline(func(cxt interfaces.AppFunctionContext, data interface{}) (bool, interface{}) {
		log.Printf("nereid-sage: event received, no binding yet (Phase 2)")
		return true, data
	}); err != nil {
		log.Fatalf("pipeline: %v", err)
	}
	if err := svc.Run(); err != nil {
		log.Fatalf("run: %v", err)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
