// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/NereidAI/NereidSage/internal/engine"
)

func load(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// compileActive is a test helper: compile one fixture and activate v1.
func compileActive(t *testing.T, c engine.Compiler, r *engine.Registry, id, file string) {
	t.Helper()
	d, err := c.Compile(load(t, file))
	if err != nil {
		t.Fatal(err)
	}
	r.AddVersion(id, 1, d)
	if err := r.Activate(id, 1); err != nil {
		t.Fatal(err)
	}
}

func TestZenDecisionTableGolden(t *testing.T) {
	c := engine.NewZenCompiler()
	defer c.Close()
	r := engine.NewRegistry()
	defer r.Close()
	compileActive(t, c, r, "table", "table.json")

	for _, tc := range []struct {
		in, want string
	}{
		{`{"input":5}`, `{"output":0}`},
		{`{"input":15}`, `{"output":10}`},
	} {
		res, err := r.Evaluate("table", json.RawMessage(tc.in), false)
		if err != nil {
			t.Fatal(err)
		}
		if string(res.Output) != tc.want {
			t.Errorf("input %s: got %s, want %s", tc.in, res.Output, tc.want)
		}
	}
}

func TestZenFunctionGolden(t *testing.T) {
	c := engine.NewZenCompiler()
	defer c.Close()
	r := engine.NewRegistry()
	defer r.Close()
	compileActive(t, c, r, "fn", "function.json")

	res, err := r.Evaluate("fn", json.RawMessage(`{"input":5}`), false)
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Output) != `{"output":10}` {
		t.Errorf("got %s", res.Output)
	}
}

func TestZenExpressionGolden(t *testing.T) {
	c := engine.NewZenCompiler()
	defer c.Close()
	r := engine.NewRegistry()
	defer r.Close()
	compileActive(t, c, r, "expr", "expression.json")

	res, err := r.Evaluate("expr", json.RawMessage(`{"numbers":[1,5,15,25],"firstName":"John","lastName":"Doe"}`), false)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(res.Output, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"deep":{"nested":{"sum":46}},"fullName":"John Doe","largeNumbers":[15,25],"smallNumbers":[1,5]}`), &want); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestZenRejectsMalformed(t *testing.T) {
	c := engine.NewZenCompiler()
	defer c.Close()
	if _, err := c.Compile([]byte("{not json")); err == nil {
		t.Fatal("expected error for malformed JDM")
	}
}

func TestRegistryVersionSwapAndRollback(t *testing.T) {
	r := engine.NewRegistry()
	defer r.Close()
	v1 := &fakeCompiled{out: json.RawMessage(`{"v":1}`)}
	v2 := &fakeCompiled{out: json.RawMessage(`{"v":2}`)}
	r.AddVersion("rule", 1, v1)
	r.AddVersion("rule", 2, v2)

	if err := r.Activate("rule", 1); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.ActiveVersion("rule"); got != 1 {
		t.Fatalf("active=%d want 1", got)
	}
	if res, _ := r.Evaluate("rule", nil, false); string(res.Output) != `{"v":1}` {
		t.Fatalf("v1 output got %s", res.Output)
	}

	// Publish v2: atomic swap.
	if err := r.Activate("rule", 2); err != nil {
		t.Fatal(err)
	}
	if res, _ := r.Evaluate("rule", nil, false); string(res.Output) != `{"v":2}` {
		t.Fatalf("v2 output got %s", res.Output)
	}

	// Rollback re-activates the retained older version.
	if err := r.Activate("rule", 1); err != nil {
		t.Fatal(err)
	}
	if res, _ := r.Evaluate("rule", nil, false); string(res.Output) != `{"v":1}` {
		t.Fatalf("rollback output got %s", res.Output)
	}
	if _, ok := r.ActiveVersion("missing"); ok {
		t.Fatal("missing id should not be active")
	}
}

func TestRegistryDeactivateAndConcurrentReaders(t *testing.T) {
	r := engine.NewRegistry()
	defer r.Close()
	r.AddVersion("rule", 1, &fakeCompiled{out: json.RawMessage(`{}`)})
	if err := r.Activate("rule", 1); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = r.Evaluate("rule", json.RawMessage(`{}`), false)
		}()
	}
	r.Deactivate("rule")
	wg.Wait()
	if _, err := r.Evaluate("rule", nil, false); err != engine.ErrNotFound {
		t.Fatalf("want ErrNotFound after deactivate, got %v", err)
	}
}

type fakeCompiled struct {
	out json.RawMessage
}

func (f *fakeCompiled) Evaluate(_ json.RawMessage, _ bool) (engine.Result, error) {
	return engine.Result{Output: f.out}, nil
}
func (f *fakeCompiled) Close() {}
