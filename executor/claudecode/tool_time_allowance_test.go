package claudecode

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
)

func TestRateLimitUtilization(t *testing.T) {
	cases := []struct {
		name     string
		line     string
		want     json.Number
		wantKeep bool
	}{
		{
			name:     "zero",
			line:     `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1800000000,"utilization":0}}`,
			want:     json.Number("0"),
			wantKeep: true,
		},
		{
			name:     "fraction",
			line:     `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1800000000,"utilization":0.38}}`,
			want:     json.Number("0.38"),
			wantKeep: true,
		},
		{
			name:     "one",
			line:     `{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","resetsAt":1800000000,"utilization":1}}`,
			want:     json.Number("1"),
			wantKeep: true,
		},
		{
			name: "absent",
			line: `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1800000000}}`,
		},
		{
			name: "text",
			line: `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1800000000,"utilization":"many"}}`,
		},
		{
			name: "numeric string",
			line: `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1800000000,"utilization":"0.5"}}`,
		},
		{
			name: "above one",
			line: `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1800000000,"utilization":1.5}}`,
		},
		{
			name: "negative",
			line: `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1800000000,"utilization":-0.1}}`,
		},
		{
			name: "negative underflow",
			line: `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1800000000,"utilization":-1e-400}}`,
		},
		{
			name: "bool",
			line: `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1800000000,"utilization":true}}`,
		},
		{
			name: "null",
			line: `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1800000000,"utilization":null}}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := &roundRun{init: true}
			if err := r.line([]byte(tc.line)); err != nil {
				t.Fatalf("line: %v", err)
			}
			got := map[string]any{}
			r.addRateLimit(got)
			info, ok := got["rate_limit_info"].(map[string]any)
			if !ok {
				t.Fatalf("got %#v, want rate_limit_info", got)
			}
			val, has := info["utilization"]
			if has != tc.wantKeep {
				t.Fatalf("got utilization present=%v (%#v), want present=%v", has, val, tc.wantKeep)
			}
			if tc.wantKeep && val != tc.want {
				t.Fatalf("got utilization %#v, want %#v", val, tc.want)
			}
		})
	}
}

func TestToolElapsedMS(t *testing.T) {
	base := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

	t.Run("answered and clamped", func(t *testing.T) {
		cases := []struct {
			name  string
			delta time.Duration
			want  int64
		}{
			{"exact_ms", 1500 * time.Millisecond, 1500},
			{"truncated_sub_ms", 42*time.Millisecond + 900*time.Microsecond, 42},
			{"zero", 0, 0},
			{"negative_clamped", -25 * time.Millisecond, 0},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				var events []map[string]any
				r := &roundRun{n: 1, init: true, s: &session{emit: func(e map[string]any) { events = append(events, e) }}}
				r.receive(base)
				if err := r.line([]byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"call_1","name":"Bash","input":{"command":"echo hi"}}]}}`)); err != nil {
					t.Fatal(err)
				}
				r.receive(base.Add(tc.delta))
				if err := r.line([]byte(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"call_1","content":"hi\n","is_error":false}]}}`)); err != nil {
					t.Fatal(err)
				}
				if len(events) != 1 {
					t.Fatalf("got %d events, want 1: %#v", len(events), events)
				}
				ev := events[0]
				if got := ev["elapsed_ms"]; got != tc.want {
					t.Fatalf("got elapsed_ms %#v, want %#v", got, tc.want)
				}
				if ev["denied"] != false || ev["result_bytes"] != 3 || ev["result_error"] != false || ev["result_items"] != 1 {
					t.Fatalf("got tool event %#v, want preserved fields", ev)
				}
			})
		}
	})

	t.Run("rejected_before_hook and unanswered emit null elapsed_ms", func(t *testing.T) {
		root := t.TempDir()
		var events []map[string]any
		s := &session{
			a:         &adapter{},
			root:      root,
			role:      executor.RoleBuild,
			sessionID: "s1",
			pol:       policy{Log: filepath.Join(root, "hook.log"), Nonce: "n"},
			emit:      func(e map[string]any) { events = append(events, e) },
		}
		r := &roundRun{s: s, n: 1, init: true}
		r.receive(base)
		if err := r.line([]byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"call_reject","name":"Edit","input":{"file_path":"a.txt"}},{"type":"tool_use","id":"call_unanswered","name":"Write","input":{"file_path":"b.txt"}}]}}`)); err != nil {
			t.Fatal(err)
		}
		r.receive(base.Add(500 * time.Millisecond))
		if err := r.line([]byte(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"call_reject","content":"refused","is_error":true}]}}`)); err != nil {
			t.Fatal(err)
		}
		r.receive(base.Add(1000 * time.Millisecond))
		if err := r.line([]byte(`{"type":"result","subtype":"success","is_error":false,"session_id":"s1","result":"done"}`)); err != nil {
			t.Fatal(err)
		}
		if _, err := r.finish(0, false, ""); err != nil {
			t.Fatal(err)
		}
		byID := map[string]map[string]any{}
		for _, e := range events {
			if e["event"] == "executor_tool" {
				byID[e["tool_use_id"].(string)] = e
			}
		}
		for _, tc := range []struct {
			id   string
			flag string
		}{
			{"call_reject", "rejected_before_hook"},
			{"call_unanswered", "unanswered"},
		} {
			ev := byID[tc.id]
			if ev == nil {
				t.Fatalf("missing executor_tool for %s in %#v", tc.id, events)
			}
			if ev[tc.flag] != true {
				t.Fatalf("%s: got %s=%#v, want true", tc.id, tc.flag, ev[tc.flag])
			}
			val, has := ev["elapsed_ms"]
			if !has || val != nil {
				t.Fatalf("%s: got elapsed_ms present=%v val=%#v, want nil", tc.id, has, val)
			}
		}
	})
}

func TestStandInToolTimeAndUtilization(t *testing.T) {
	runStandIn := func(t *testing.T, cfg fakeConfig) ([]map[string]any, error) {
		t.Helper()
		f := newFake(t, cfg)
		a := New(f.options())
		var mu sync.Mutex
		var events []map[string]any
		s, err := a.Start(context.Background(), executor.Task{
			Role:      executor.RoleBuild,
			Root:      t.TempDir(),
			Home:      t.TempDir(),
			Dir:       filepath.Join(t.TempDir(), "artifacts"),
			Model:     "claude-sonnet-5-5",
			Effort:    "high",
			RunID:     "tool-time-allowance",
			MaxRounds: 1,
			Schema:    []byte(`{"type":"object"}`),
			Brief:     executor.Brief{Stable: "brief"},
		}, func(e map[string]any) {
			mu.Lock()
			defer mu.Unlock()
			events = append(events, e)
		})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		_, err = s.Round(context.Background(), executor.Input{})
		mu.Lock()
		defer mu.Unlock()
		return events, err
	}

	t.Run("answered tool, null elapsed_ms, utilization and unchanged usage on ended round", func(t *testing.T) {
		events, err := runStandIn(t, fakeConfig{
			RoundEvents: [][]map[string]any{{
				{
					"type": "assistant",
					"message": map[string]any{
						"role": "assistant",
						"content": []any{
							map[string]any{"type": "tool_use", "id": "call_bash", "name": "Bash", "input": map[string]any{"command": "echo ok"}},
							map[string]any{"type": "tool_use", "id": "call_reject", "name": "Edit", "input": map[string]any{"file_path": "unchanged.txt"}},
							map[string]any{"type": "tool_use", "id": "call_unanswered", "name": "Write", "input": map[string]any{"file_path": "unanswered.txt"}},
						},
					},
				},
				{
					"type": "user",
					"message": map[string]any{
						"role": "user",
						"content": []any{
							map[string]any{"type": "tool_result", "tool_use_id": "call_bash", "content": "ok\n", "is_error": false},
							map[string]any{"type": "tool_result", "tool_use_id": "call_reject", "content": "refused", "is_error": true},
						},
					},
				},
				{
					"type":            "rate_limit_event",
					"rate_limit_info": map[string]any{"status": "allowed", "resetsAt": 1800000000, "utilization": 0.38},
				},
			}},
			UsageRaw: map[string]any{
				"input_tokens":                100,
				"cache_read_input_tokens":     20,
				"cache_creation_input_tokens": 30,
				"output_tokens":               40,
			},
		})
		if err != nil {
			t.Fatalf("round failed: %v", err)
		}
		tools := map[string]map[string]any{}
		var ended map[string]any
		for _, e := range events {
			switch e["event"] {
			case "executor_tool":
				tools[e["tool_use_id"].(string)] = e
			case "executor_round_ended":
				ended = e
			}
		}
		bash := tools["call_bash"]
		if bash == nil {
			t.Fatalf("missing call_bash event in %#v", events)
		}
		if ms, ok := bash["elapsed_ms"].(int64); !ok || ms < 0 {
			t.Fatalf("call_bash: got elapsed_ms %#v, want non-negative int64", bash["elapsed_ms"])
		}
		if bash["result_bytes"] != 3 || bash["result_items"] != 1 || bash["result_error"] != false || bash["denied"] != false {
			t.Fatalf("call_bash: got %#v, want preserved fields", bash)
		}
		for _, id := range []string{"call_reject", "call_unanswered"} {
			ev := tools[id]
			if ev == nil {
				t.Fatalf("missing %s event in %#v", id, events)
			}
			val, has := ev["elapsed_ms"]
			if !has || val != nil {
				t.Fatalf("%s: got elapsed_ms present=%v val=%#v, want nil", id, has, val)
			}
		}
		if ended == nil {
			t.Fatalf("missing executor_round_ended in %#v", events)
		}
		wantLimit := map[string]any{"status": "allowed", "resetsAt": json.Number("1800000000"), "utilization": json.Number("0.38")}
		if !reflect.DeepEqual(ended["rate_limit_info"], wantLimit) {
			t.Fatalf("got rate_limit_info %#v, want %#v", ended["rate_limit_info"], wantLimit)
		}
		usage, ok := ended["usage"].(map[string]any)
		if !ok {
			t.Fatalf("got usage %#v, want map", ended["usage"])
		}
		for k, want := range map[string]int{"input": 150, "cached": 20, "cache_write": 30, "output": 40} {
			if usage[k] != want {
				t.Fatalf("usage.%s: got %#v, want %d", k, usage[k], want)
			}
		}
	})

	t.Run("utilization on failed round", func(t *testing.T) {
		events, err := runStandIn(t, fakeConfig{
			RoundEvents: [][]map[string]any{{
				{
					"type":            "rate_limit_event",
					"rate_limit_info": map[string]any{"status": "rejected", "resetsAt": 1800000000, "utilization": 1},
				},
			}},
			Result: map[string]any{
				"subtype":         "error_during_execution",
				"is_error":        true,
				"terminal_reason": "model_error",
				"errors":          []any{"boom"},
			},
			ExitCode: 1,
		})
		if err == nil {
			t.Fatal("got nil error, want failed round")
		}
		var failed map[string]any
		for _, e := range events {
			if e["event"] == "executor_round_failed" {
				failed = e
			}
		}
		if failed == nil {
			t.Fatalf("missing executor_round_failed in %#v", events)
		}
		wantLimit := map[string]any{"status": "rejected", "resetsAt": json.Number("1800000000"), "utilization": json.Number("1")}
		if !reflect.DeepEqual(failed["rate_limit_info"], wantLimit) {
			t.Fatalf("got rate_limit_info %#v, want %#v", failed["rate_limit_info"], wantLimit)
		}
	})
}
