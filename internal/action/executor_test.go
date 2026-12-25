// Copyright (C) 2026 NereidAI
// SPDX-License-Identifier: Apache-2.0

package action_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/NereidAI/NereidSage/internal/action"
	"github.com/NereidAI/NereidSage/internal/binding"
)

type fakePublisher struct {
	mu      sync.Mutex
	topic   string
	payload []byte
	calls   int
}

func (p *fakePublisher) Publish(topic string, payload []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	p.topic = topic
	p.payload = append([]byte(nil), payload...)
	return nil
}

type fakeCommander struct {
	mu      sync.Mutex
	device  string
	command string
	method  string
	body    []byte
	token   string
	calls   int
}

func (c *fakeCommander) ExecuteCommand(_ context.Context, device, command, method string, body []byte, token string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	c.device, c.command, c.method, c.token = device, command, method, token
	c.body = append([]byte(nil), body...)
	return nil
}

func TestExecutorConditionAndPublish(t *testing.T) {
	pub := &fakePublisher{}
	exec := action.New(pub, &fakeCommander{})
	b := binding.Binding{ID: "b", Actions: []binding.Action{
		{
			Type:    binding.ActionPublish,
			Topic:   "sage/out",
			Payload: "result",
			When:    []binding.Condition{{Path: "level", Op: binding.OpGte, Value: float64(5)}},
		},
	}}

	// Below threshold: no run, no publish.
	runs := exec.Run(context.Background(), b, "eval1", json.RawMessage(`{"level":2}`), nil)
	if len(runs) != 0 || pub.calls != 0 {
		t.Fatalf("condition false must skip: runs=%d publishes=%d", len(runs), pub.calls)
	}

	// Above threshold: exactly one success run carrying output.
	runs = exec.Run(context.Background(), b, "eval1", json.RawMessage(`{"level":9,"ok":true}`), nil)
	if len(runs) != 1 || runs[0].Status != binding.StatusSuccess {
		t.Fatalf("want one success run, got %+v", runs)
	}
	if pub.calls != 1 || pub.topic != "sage/out" || string(pub.payload) != `{"level":9,"ok":true}` {
		t.Fatalf("unexpected publish: %+v payload=%s", pub, pub.payload)
	}
	if runs[0].EvaluationID != "eval1" || runs[0].ActionType != "publish" {
		t.Fatalf("run audit fields wrong: %+v", runs[0])
	}
}

func TestExecutorCommandRequiresArmedToken(t *testing.T) {
	cmd := &fakeCommander{}
	exec := action.New(&fakePublisher{}, cmd).WithEnv(func(string) string { return "" })
	b := binding.Binding{ID: "b", Actions: []binding.Action{{
		Type: binding.ActionCommand, Device: "d1", Command: "set",
		Method: "PUT", ConfirmationTokenEnv: "SAGE_TOKEN",
	}}}
	runs := exec.Run(context.Background(), b, "e", json.RawMessage(`{"v":1}`), nil)
	if len(runs) != 1 || runs[0].Status != binding.StatusBlocked || cmd.calls != 0 {
		t.Fatalf("missing token must block without command: runs=%+v cmdCalls=%d", runs, cmd.calls)
	}

	armed := action.New(&fakePublisher{}, cmd).WithEnv(func(k string) string {
		if k == "SAGE_TOKEN" {
			return "secret-token"
		}
		return ""
	})
	runs = armed.Run(context.Background(), b, "e", json.RawMessage(`{"target":42}`), nil)
	if len(runs) != 1 || runs[0].Status != binding.StatusSuccess {
		t.Fatalf("armed command want success, got %+v", runs)
	}
	if cmd.calls != 1 || cmd.device != "d1" || cmd.command != "set" || cmd.method != "PUT" ||
		cmd.token != "secret-token" || string(cmd.body) != `{"target":42}` {
		t.Fatalf("commander got %+v body=%s", cmd, cmd.body)
	}
}

func TestExecutorHTTPAction(t *testing.T) {
	var gotBody []byte
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	exec := action.New(nil, nil).WithEnv(func(k string) string {
		if k == "AGENT_TOKEN" {
			return "bearer-xyz"
		}
		return ""
	})
	b := binding.Binding{ID: "b", Actions: []binding.Action{{
		Type:    binding.ActionHTTP,
		URL:     srv.URL,
		Method:  "POST",
		Headers: map[string]string{"Authorization": "Bearer ${env:AGENT_TOKEN}"},
	}}}
	runs := exec.Run(context.Background(), b, "e", json.RawMessage(`{"hello":"world"}`), nil)
	if len(runs) != 1 || runs[0].Status != binding.StatusSuccess {
		t.Fatalf("http run: %+v", runs)
	}
	if string(gotBody) != `{"hello":"world"}` || gotAuth != "Bearer bearer-xyz" {
		t.Fatalf("request wrong: body=%s auth=%q", gotBody, gotAuth)
	}
}

func TestExecutorHTTPFailureRecorded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	exec := action.New(nil, nil)
	b := binding.Binding{ID: "b", Actions: []binding.Action{{Type: binding.ActionHTTP, URL: srv.URL}}}
	runs := exec.Run(context.Background(), b, "e", json.RawMessage(`{}`), nil)
	if len(runs) != 1 || runs[0].Status != binding.StatusFailed {
		t.Fatalf("5xx must be a failed run, got %+v", runs)
	}
}
