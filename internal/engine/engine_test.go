// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package engine_test

import (
	"encoding/json"
	"fmt"
	"os"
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

func TestZenDecisionTableGolden(t *testing.T) {
	e := engine.NewZenEngine()
	defer e.Close()
	if err := e.CreateDecision("table", load(t, "table.json")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		in, want string
	}{
		{`{"input":5}`, `{"output":0}`},
		{`{"input":15}`, `{"output":10}`},
	} {
		res, err := e.Evaluate("table", json.RawMessage(tc.in))
		if err != nil {
			t.Fatal(err)
		}
		if string(res.Output) != tc.want {
			t.Errorf("input %s: got %s, want %s", tc.in, res.Output, tc.want)
		}
	}
}

func TestZenFunctionGolden(t *testing.T) {
	e := engine.NewZenEngine()
	defer e.Close()
	if err := e.CreateDecision("fn", load(t, "function.json")); err != nil {
		t.Fatal(err)
	}
	res, err := e.Evaluate("fn", json.RawMessage(`{"input":5}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Output) != `{"output":10}` {
		t.Errorf("got %s", res.Output)
	}
}

func TestZenExpressionGolden(t *testing.T) {
	e := engine.NewZenEngine()
	defer e.Close()
	if err := e.CreateDecision("expr", load(t, "expression.json")); err != nil {
		t.Fatal(err)
	}
	res, err := e.Evaluate("expr", json.RawMessage(`{"numbers":[1,5,15,25],"firstName":"John","lastName":"Doe"}`))
	if err != nil {
		t.Fatal(err)
	}
	// Key order is not significant; compare parsed JSON.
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

func TestZenRejectsMalformedAndUnknown(t *testing.T) {
	e := engine.NewZenEngine()
	defer e.Close()
	if err := e.CreateDecision("bad", []byte("{not json")); err == nil {
		t.Fatal("expected error for malformed JDM")
	}
	if _, err := e.Evaluate("missing", json.RawMessage(`{}`)); err != engine.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
