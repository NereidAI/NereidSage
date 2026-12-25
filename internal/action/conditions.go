// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

// Package action executes the action list of a matched binding. It
// imports only the binding types; EdgeX publishing and core-command
// access are injected through ports, so the whole executor is testable
// with fakes and never imports an EdgeX package (design §5.4).
package action

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/NereidAI/NereidSage/internal/binding"
)

// matchAll reports whether every condition matches the decision output.
func matchAll(conds []binding.Condition, output json.RawMessage) (bool, error) {
	if len(conds) == 0 {
		return true, nil
	}
	var doc any
	if len(output) > 0 {
		if err := json.Unmarshal(output, &doc); err != nil {
			return false, fmt.Errorf("decode decision output for conditions: %w", err)
		}
	}
	for _, c := range conds {
		v, exists := pathValue(doc, c.Path)
		ok, err := matchOne(c, v, exists)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

// pathValue walks a dot-separated path through decoded JSON objects and
// arrays (numeric segment indexes an array).
func pathValue(doc any, path string) (any, bool) {
	cur := doc
	for _, seg := range strings.Split(path, ".") {
		switch node := cur.(type) {
		case map[string]any:
			v, ok := node[seg]
			if !ok {
				return nil, false
			}
			cur = v
		case []any:
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(node) {
				return nil, false
			}
			cur = node[idx]
		default:
			return nil, false
		}
	}
	return cur, true
}

func matchOne(c binding.Condition, v any, exists bool) (bool, error) {
	switch c.Op {
	case binding.OpExists:
		return exists, nil
	case binding.OpEq:
		return exists && scalarEqual(v, c.Value), nil
	case binding.OpNe:
		return !exists || !scalarEqual(v, c.Value), nil
	case binding.OpIn:
		arr, ok := c.Value.([]any)
		if !ok {
			return false, fmt.Errorf("op 'in' requires array for path %q", c.Path)
		}
		if !exists {
			return false, nil
		}
		for _, item := range arr {
			if scalarEqual(v, item) {
				return true, nil
			}
		}
		return false, nil
	case binding.OpGt, binding.OpGte, binding.OpLt, binding.OpLte:
		return compareOrdered(c.Op, v, c.Value)
	default:
		return false, fmt.Errorf("unsupported op %q", c.Op)
	}
}

// scalarEqual compares JSON scalars with numeric coercion, so a JDM
// number decoded as float64 equals an int configured in the binding.
func scalarEqual(a, b any) bool {
	af, aIsNum := toFloat(a)
	bf, bIsNum := toFloat(b)
	if aIsNum && bIsNum {
		return af == bf
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}

func compareOrdered(op string, a, b any) (bool, error) {
	af, aOK := toFloat(a)
	bf, bOK := toFloat(b)
	if !aOK || !bOK {
		return false, fmt.Errorf("op %q requires numeric values, got %T and %T", op, a, b)
	}
	switch op {
	case binding.OpGt:
		return af > bf, nil
	case binding.OpGte:
		return af >= bf, nil
	case binding.OpLt:
		return af < bf, nil
	case binding.OpLte:
		return af <= bf, nil
	}
	return false, fmt.Errorf("unsupported ordered op %q", op)
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}
