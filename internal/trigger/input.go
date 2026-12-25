// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

// Package trigger is the EdgeX-aware orchestration layer: it maps an
// incoming dtos.Event to a decision input, asks the engine registry for
// the active or pinned version, records the audit row, and runs the
// binding actions. All EdgeX DTO imports are confined to this package.
package trigger

import (
	"encoding/json"
	"fmt"

	"github.com/edgexfoundry/go-mod-core-contracts/v4/dtos"
)

// readingValue extracts a typed value from an EdgeX reading. Object
// readings use ObjectValue; simple readings carry a string Value that is
// JSON-decoded when it is a number/bool/object and otherwise kept as a
// string.
func readingValue(r dtos.BaseReading) any {
	if r.ObjectValue != nil {
		return r.ObjectValue
	}
	var v any
	if r.Value != "" {
		if err := json.Unmarshal([]byte(r.Value), &v); err == nil {
			return v
		}
		return r.Value
	}
	return nil
}

// BuildInput turns an event into the decision input document.
//
// With a non-empty inputMap, each key is a decision-input field mapped to
// a reading resourceName; a referenced but absent resource is an error so
// a misconfigured binding is visible instead of silently evaluating null.
//
// Without inputMap the canonical shape is used:
//
//	{"device":..., "profile":..., "source":..., "readings":{resource:value}}
func BuildInput(event dtos.Event, inputMap map[string]string) (json.RawMessage, error) {
	readings := make(map[string]any, len(event.Readings))
	for _, r := range event.Readings {
		readings[r.ResourceName] = readingValue(r)
	}

	if len(inputMap) > 0 {
		input := make(map[string]any, len(inputMap))
		for field, resource := range inputMap {
			v, ok := readings[resource]
			if !ok {
				return nil, fmt.Errorf("input_map field %q references absent reading resource %q on event %s",
					field, resource, event.Id)
			}
			input[field] = v
		}
		return json.Marshal(input)
	}

	return json.Marshal(map[string]any{
		"device":   event.DeviceName,
		"profile":  event.ProfileName,
		"source":   event.SourceName,
		"readings": readings,
	})
}
