// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NereidAI/NereidSage/internal/engine"
)

const (
	cloudDecisionID  = "nereid-pilot-plan-gate"
	edgeDecisionID   = "nereid-agent-mission-gate"
	cloudDecisionRef = "nereid-pilot-plan-gate/v1"
	edgeDecisionRef  = "nereid-agent-mission-gate/v1"
)

type gateCase struct {
	CaseID          string          `json:"case_id"`
	Packages        []string        `json:"packages"`
	Input           json.RawMessage `json:"input"`
	WantResult      string          `json:"want_result"`
	WantReasonCodes []string        `json:"want_reason_codes"`
	WantTraceRef    string          `json:"want_trace_ref"`
}

type gateVectorDocument struct {
	VectorVersion string     `json:"vector_version"`
	Cases         []gateCase `json:"cases"`
}

func readJSONFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(b) {
		t.Fatalf("%s is not valid JSON", path)
	}
	return b
}

func compilePackage(t *testing.T, c engine.Compiler, r *engine.Registry, id, path string) {
	t.Helper()
	compiled, err := c.Compile(readJSONFile(t, path))
	if err != nil {
		t.Fatalf("compile %s: %v", id, err)
	}
	r.AddVersion(id, 1, compiled)
	if err := r.Activate(id, 1); err != nil {
		t.Fatalf("activate %s: %v", id, err)
	}
}

func compileProvisionedPackages(t *testing.T) (*engine.Registry, func()) {
	t.Helper()
	c := engine.NewZenCompiler()
	r := engine.NewRegistry()
	compilePackage(t, c, r, cloudDecisionID, filepath.Join("..", "..", "decisions", "nereid-pilot-plan-gate.json"))
	compilePackage(t, c, r, edgeDecisionID, filepath.Join("..", "..", "decisions", "nereid-agent-mission-gate.json"))
	cleanup := func() {
		r.Close()
		_ = c.Close()
	}
	return r, cleanup
}

func TestProvisionedDecisionPackages(t *testing.T) {
	r, cleanup := compileProvisionedPackages(t)
	defer cleanup()

	docBytes := readJSONFile(t, filepath.Join("testdata", "vectors", "gate-cases.json"))
	var doc gateVectorDocument
	if err := json.Unmarshal(docBytes, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.VectorVersion != "sage-gate-cases/v1" {
		t.Fatalf("unexpected vector_version %q", doc.VectorVersion)
	}
	if len(doc.Cases) == 0 {
		t.Fatal("gate vector file has no cases")
	}

	packageIDs := map[string]string{
		"cloud": cloudDecisionID,
		"edge":  edgeDecisionID,
	}
	packageRefs := map[string]string{
		"cloud": cloudDecisionRef,
		"edge":  edgeDecisionRef,
	}
	covered := map[string]map[string]bool{"cloud": {}, "edge": {}}

	for _, tc := range doc.Cases {
		if tc.CaseID == "" {
			t.Fatal("gate case without case_id")
		}
		if len(tc.Packages) == 0 {
			t.Fatalf("%s: no target packages", tc.CaseID)
		}
		if tc.WantReasonCodes == nil {
			t.Fatalf("%s: want_reason_codes must be an array", tc.CaseID)
		}
		for _, pkg := range tc.Packages {
			id, ok := packageIDs[pkg]
			if !ok {
				t.Fatalf("%s: unknown package %q", tc.CaseID, pkg)
			}
			covered[pkg][tc.CaseID] = true
			res, err := r.Evaluate(id, tc.Input, false)
			if err != nil {
				t.Fatalf("%s/%s: evaluate: %v (input=%s)", tc.CaseID, pkg, err, tc.Input)
			}
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(res.Output, &raw); err != nil {
				t.Fatalf("%s/%s: output is not a JSON object: %v (%s)", tc.CaseID, pkg, err, res.Output)
			}
			for _, field := range []string{"result", "reason_codes", "trace_ref", "decision_ref"} {
				if _, ok := raw[field]; !ok {
					t.Errorf("%s/%s: output missing %q: %s", tc.CaseID, pkg, field, res.Output)
				}
			}
			if len(raw) != 4 {
				t.Errorf("%s/%s: output must have exactly four stable fields: %s", tc.CaseID, pkg, res.Output)
			}
			if !strings.HasPrefix(strings.TrimSpace(string(raw["reason_codes"])), "[") {
				t.Errorf("%s/%s: reason_codes must be a JSON array, got %s", tc.CaseID, pkg, raw["reason_codes"])
			}
			var got struct {
				Result      string   `json:"result"`
				ReasonCodes []string `json:"reason_codes"`
				TraceRef    string   `json:"trace_ref"`
				DecisionRef string   `json:"decision_ref"`
			}
			if err := json.Unmarshal(res.Output, &got); err != nil {
				t.Fatalf("%s/%s: decode output: %v", tc.CaseID, pkg, err)
			}
			if got.Result != tc.WantResult {
				t.Errorf("%s/%s: result=%q want %q (output=%s)", tc.CaseID, pkg, got.Result, tc.WantResult, res.Output)
			}
			if len(got.ReasonCodes) != len(tc.WantReasonCodes) {
				t.Errorf("%s/%s: reason_codes=%v want %v", tc.CaseID, pkg, got.ReasonCodes, tc.WantReasonCodes)
			} else {
				for i := range got.ReasonCodes {
					if got.ReasonCodes[i] != tc.WantReasonCodes[i] {
						t.Errorf("%s/%s: reason_codes=%v want %v", tc.CaseID, pkg, got.ReasonCodes, tc.WantReasonCodes)
					}
				}
			}
			if got.TraceRef != tc.WantTraceRef {
				t.Errorf("%s/%s: trace_ref=%q want %q", tc.CaseID, pkg, got.TraceRef, tc.WantTraceRef)
			}
			if got.DecisionRef != packageRefs[pkg] {
				t.Errorf("%s/%s: decision_ref=%q want %q", tc.CaseID, pkg, got.DecisionRef, packageRefs[pkg])
			}
		}
	}

	for pkg, ids := range covered {
		if len(ids) == 0 {
			t.Errorf("no gate cases exercised package %q", pkg)
		}
	}
}

func TestNormalizedInputSchemaDocument(t *testing.T) {
	raw := readJSONFile(t, filepath.Join("..", "..", "decisions", "gate-input-v1.schema.json"))
	var doc struct {
		Schema       string                     `json:"$schema"`
		InputVersion string                     `json:"x-sage-input-version"`
		Type         string                     `json:"type"`
		Properties   map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Schema != "https://json-schema.org/draft/2020-12/schema" {
		t.Errorf("unexpected schema dialect %q", doc.Schema)
	}
	if doc.InputVersion != "sage.gate-input/v1" || doc.Type != "object" {
		t.Errorf("unexpected schema header: version=%q type=%q", doc.InputVersion, doc.Type)
	}
	for _, field := range []string{
		"mode", "plan_schema_version", "schema_version", "mission_schema_version",
		"catalog_version", "capability_catalog", "tenant_id", "session_id", "run_id",
		"work_request_id", "work_set_id", "job_id", "mission_id", "plan_id",
		"step_id", "correlation_id", "device_id", "edge_id", "gateway_id",
		"capability", "tool", "risk", "params", "canonical_hash",
		"expected_canonical_hash", "grant_id", "confirmed",
		"confirm_token_present", "device_profile", "device_capabilities",
		"online", "ready", "battery_pct", "min_battery_pct", "deadline",
		"constraints", "tenant_policy", "authorization", "steps",
	} {
		if _, ok := doc.Properties[field]; !ok {
			t.Errorf("normalized input schema missing property %q", field)
		}
	}
}

type canonicalVectorCase struct {
	CaseID         string            `json:"case_id"`
	Canonical      string            `json:"canonical"`
	ExpectedSHA256 string            `json:"expected_sha256"`
	MustDifferFrom string            `json:"must_differ_from_case"`
	ExpectedError  string            `json:"expected_error"`
	Calls          []json.RawMessage `json:"calls"`
}

type canonicalVectorDocument struct {
	VectorVersion string                `json:"vector_version"`
	Algorithm     string                `json:"algorithm"`
	Cases         []canonicalVectorCase `json:"cases"`
}

func TestCanonicalHashVectorMirror(t *testing.T) {
	mirrorPath := filepath.Join("testdata", "vectors", "canonical-hash.json")
	mirrorBytes := readJSONFile(t, mirrorPath)

	var doc canonicalVectorDocument
	if err := json.Unmarshal(mirrorBytes, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.VectorVersion != "canonical-hash/v1" || doc.Algorithm != "sha256" {
		t.Fatalf("unexpected vector header: %+v", doc)
	}
	hashes := make(map[string]string, len(doc.Cases))
	for _, c := range doc.Cases {
		if c.CaseID == "" {
			t.Fatal("canonical vector case without case_id")
		}
		if _, dup := hashes[c.CaseID]; dup {
			t.Fatalf("duplicate canonical vector case %q", c.CaseID)
		}
		hashes[c.CaseID] = c.ExpectedSHA256
		if c.Canonical != "" {
			sum := sha256.Sum256([]byte(c.Canonical))
			if got := hex.EncodeToString(sum[:]); got != c.ExpectedSHA256 {
				t.Errorf("%s: sha256(canonical)=%s want %s", c.CaseID, got, c.ExpectedSHA256)
			}
		}
		for _, req := range []struct {
			id, want string
		}{
			{"CH-01-simple-empty-params", "90ac35eb13244bb25f260cfbd030a7aff4e7c6d73100a2f9515382c38ab08e6b"},
			{"CH-02-reordered-keys", "d0bdd65926469bbc9077decb735f8257f490447df063d3575805b97d60d85678"},
			{"CH-03-default-normalization", "d0bdd65926469bbc9077decb735f8257f490447df063d3575805b97d60d85678"},
			{"CH-04-unit-normalized-vendor-rendering", "fb6333587d0f85666acbe2e0f638e5ef2768c9444b825833d5d461dfb2a276b3"},
			{"CH-05-angle-wrapping", "b3f502219c639c360646dd3f86c825ee8235888b17220b9404ba2c1804298363"},
			{"CH-06-mutated-params", "7ce5d84621d18406d19ac46d4f5daaaf46f5dd1e983495a50590a73449529b07"},
		} {
			if c.CaseID == req.id && c.ExpectedSHA256 != req.want {
				t.Errorf("%s: expected_sha256 changed: got %s want %s", req.id, c.ExpectedSHA256, req.want)
			}
		}
	}
	if hashes["CH-06-mutated-params"] == hashes["CH-02-reordered-keys"] {
		t.Fatal("mutated vector must differ from base vector")
	}

	// The minimal immutable mirror must match the Pilot-owned shared vectors
	// when the sibling checkout is present side by side.
	sibling := filepath.Join("..", "..", "..", "NereidPilot", "contracts", "capabilities", "vectors", "canonical-hash.json")
	siblingBytes, err := os.ReadFile(sibling)
	if err != nil {
		if !os.IsNotExist(err) {
			t.Fatalf("read sibling vector: %v", err)
		}
		t.Logf("NereidPilot sibling checkout absent; skipped byte parity against %s", sibling)
	} else if !bytes.Equal(mirrorBytes, siblingBytes) {
		t.Fatalf("testdata canonical-hash.json differs from %s; do not alter published vectors unilaterally", sibling)
	}

	// Gate fixtures must use the mirrored canonical hashes rather than
	// locally invented values.
	var gateDoc gateVectorDocument
	if err := json.Unmarshal(readJSONFile(t, filepath.Join("testdata", "vectors", "gate-cases.json")), &gateDoc); err != nil {
		t.Fatal(err)
	}
	gateHashes := make(map[string]bool)
	for _, tc := range gateDoc.Cases {
		var in struct {
			CanonicalHash         string `json:"canonical_hash"`
			ExpectedCanonicalHash string `json:"expected_canonical_hash"`
		}
		if err := json.Unmarshal(tc.Input, &in); err != nil {
			continue
		}
		if in.CanonicalHash != "" {
			gateHashes[in.CanonicalHash] = true
		}
		if in.ExpectedCanonicalHash != "" {
			gateHashes[in.ExpectedCanonicalHash] = true
		}
	}
	for _, id := range []string{
		"CH-01-simple-empty-params",
		"CH-02-reordered-keys",
		"CH-03-default-normalization",
		"CH-04-unit-normalized-vendor-rendering",
		"CH-05-angle-wrapping",
		"CH-06-mutated-params",
	} {
		if !gateHashes[hashes[id]] {
			t.Errorf("gate fixtures do not use mirrored hash %s (%s)", id, hashes[id])
		}
	}
}
