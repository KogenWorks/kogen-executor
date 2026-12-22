package claudecode

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
)

var errorUsage = map[string]any{"input_tokens": 10, "cache_read_input_tokens": 20, "cache_creation_input_tokens": 5, "output_tokens": 7}

func failedEvent(t *testing.T, h *harness) map[string]any {
	t.Helper()
	failed := h.eventsNamed("executor_round_failed")
	if len(failed) != 1 {
		t.Fatalf("events %v", h.events)
	}
	return failed[0]
}

func wantKeys(t *testing.T, ev map[string]any, absent ...string) {
	t.Helper()
	for _, k := range absent {
		if _, has := ev[k]; has {
			t.Fatalf("key %q present in %v", k, ev)
		}
	}
}

func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func normalizedJSON(s string) string {
	var v any
	_ = json.Unmarshal([]byte(s), &v)
	return jsonOf(v)
}

func TestFailedRoundReportsResult(t *testing.T) {
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound), Result: map[string]any{
		"subtype": "error_during_execution", "is_error": true, "terminal_reason": "api_error", "num_turns": 7,
		"total_cost_usd": 0.25, "usage": errorUsage,
	}})
	s := h.startOK()
	_, err := s.Round(context.Background(), executor.Input{})
	wantError(t, err, "executor/failed")
	ev := failedEvent(t, h)
	want := `{"cached":20,"cache_write":5,"cost_usd":0.25,"input":35,"model":"claude-sonnet-5-5","output":7,"reasoning":null,"source":"harness","state":"complete"}`
	if got := jsonOf(ev["usage"]); got != normalizedJSON(want) {
		t.Fatalf("usage %s, want %s", got, want)
	}
	if ev["num_turns"] != 7 || ev["subtype"] != "error_during_execution" || ev["terminal_reason"] != "api_error" || ev["reason"] != "failed" {
		t.Fatalf("event %v", ev)
	}
}

func TestFailedRoundOmitsUnreported(t *testing.T) {
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound), Result: map[string]any{
		"subtype": "error_during_execution", "is_error": true, "terminal_reason": nil, "num_turns": nil, "usage": nil, "total_cost_usd": nil,
	}})
	s := h.startOK()
	_, err := s.Round(context.Background(), executor.Input{})
	wantError(t, err, "executor/failed")
	ev := failedEvent(t, h)
	wantKeys(t, ev, "usage", "num_turns", "terminal_reason")
	if ev["subtype"] != "error_during_execution" {
		t.Fatalf("event %v", ev)
	}

	h = newHarness(t, fakeConfig{Script: oneRound(finishRound), Result: map[string]any{
		"subtype": "error_during_execution", "is_error": true, "usage": map[string]any{"output_tokens": 7}, "total_cost_usd": nil,
	}})
	s = h.startOK()
	_, err = s.Round(context.Background(), executor.Input{})
	wantError(t, err, "executor/failed")
	want := `{"cached":null,"cache_write":null,"cost_usd":null,"input":null,"model":"claude-sonnet-5-5","output":7,"reasoning":null,"source":"harness","state":"partial"}`
	if got := jsonOf(failedEvent(t, h)["usage"]); got != normalizedJSON(want) {
		t.Fatalf("usage %s, want %s", got, want)
	}
}

func TestFailedRoundWithoutResultHasNoResultKeys(t *testing.T) {
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound), NoResult: true})
	s := h.startOK()
	_, err := s.Round(context.Background(), executor.Input{})
	wantError(t, err, "executor/protocol")
	wantKeys(t, failedEvent(t, h), "usage", "num_turns", "subtype", "terminal_reason")
}

func TestFailedRoundCostIsDeltaAndKeepsBaseline(t *testing.T) {
	r := &roundRun{s: &session{prevCost: 0.1}, model: "m", result: map[string]any{"total_cost_usd": json.Number("0.25")}}
	ev := map[string]any{}
	r.addResult(ev)
	if got := ev["usage"].(map[string]any)["cost_usd"]; got != 0.15 {
		t.Fatalf("cost %v", got)
	}
	if r.s.prevCost != 0.1 {
		t.Fatalf("a failed round advanced prevCost to %v", r.s.prevCost)
	}
}

func TestFailedAuthRoundReportsUsage(t *testing.T) {
	for _, stored := range []bool{false, true} {
		t.Run(fmt.Sprintf("stored=%v", stored), func(t *testing.T) {
			cfg := fakeConfig{AuthFail: true, Script: oneRound(finishRound), Result: map[string]any{"num_turns": 1, "terminal_reason": "api_error", "total_cost_usd": 0.5, "usage": errorUsage}}
			if stored {
				cfg.Auth = `{"loggedIn":true,"authMethod":"oauth_token","apiProvider":"firstParty"}`
			}
			h := newHarness(t, cfg)
			opts := h.f.options()
			if stored {
				opts.Token = "sk-ant-oat01-SYNTHETIC-BAD"
			}
			s, err := h.start(opts)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			_, err = s.Round(context.Background(), executor.Input{})
			wantError(t, err, "executor/auth_refused")
			ev := failedEvent(t, h)
			if ev["reason"] != "auth_refused" || ev["num_turns"] != 1 || ev["subtype"] != "success" || ev["terminal_reason"] != "api_error" {
				t.Fatalf("event %v", ev)
			}
			want := `{"cached":20,"cache_write":5,"cost_usd":0.5,"input":35,"model":"claude-sonnet-5-5","output":7,"reasoning":null,"source":"harness","state":"complete"}`
			if got := jsonOf(ev["usage"]); got != normalizedJSON(want) {
				t.Fatalf("usage %s, want %s", got, want)
			}
		})
	}
}

func TestFailedRoundPreservesCostGapAndBaseline(t *testing.T) {
	s := &session{}
	check := func(total string, failed bool, want any) {
		t.Helper()
		res := map[string]any{"usage": map[string]any{"output_tokens": json.Number("4")}}
		if total != "" {
			res["total_cost_usd"] = json.Number(total)
		}
		var got any
		if failed {
			ev := map[string]any{}
			(&roundRun{s: s, model: "m", result: res}).addResult(ev)
			usage := ev["usage"].(map[string]any)
			got = usage["cost_usd"]
			if usage["state"] != executor.UsagePartial || usage["output"] != 4 {
				t.Fatalf("failed usage %v", usage)
			}
		} else {
			u := s.mapUsage(res, "m")
			if u.CostUSD != nil {
				got = *u.CostUSD
			}
		}
		if got != want {
			t.Fatalf("total %q failed %v: cost %v, want %v", total, failed, got, want)
		}
	}
	check("0.10", false, 0.1)
	check("0.25", true, 0.15)
	check("0.40", false, 0.3)
	check("", true, nil)
	check("0.55", false, 0.15)
	check("", false, nil)
	check("0.70", true, nil)
	check("0.80", false, nil)
	check("0.95", false, 0.15)
}

// wantOnlyUsage checks that a failed round returned the usage want and delivered nothing else.
func wantOnlyUsage(t *testing.T, res executor.RoundResult, want string) {
	t.Helper()
	u := res.Usage
	got := jsonOf(map[string]any{"input": u.Input, "cached": u.Cached, "cache_write": u.CacheWrite, "output": u.Output,
		"reasoning": u.Reasoning, "cost_usd": u.CostUSD, "state": u.State, "source": u.Source, "model": u.Model})
	if got != normalizedJSON(want) {
		t.Fatalf("returned usage: got %s, want %s", got, want)
	}
	res.Usage = executor.Usage{}
	if !reflect.DeepEqual(res, executor.RoundResult{}) {
		t.Fatalf("failed round delivered: got %+v, want only usage", res)
	}
}

const (
	reportedUsage = `{"input":35,"cached":20,"cache_write":5,"output":7,"reasoning":null,"cost_usd":0.25,"state":"complete","source":"harness","model":"claude-sonnet-5-5"}`
	emptyUsage    = `{"input":null,"cached":null,"cache_write":null,"output":null,"reasoning":null,"cost_usd":null,"state":"","source":"","model":""}`
)

func apiErrorResult(cost, usage any) map[string]any {
	return map[string]any{"subtype": "success", "is_error": true, "terminal_reason": "api_error", "total_cost_usd": cost, "usage": usage}
}

func TestFailedRoundReturnsUsage(t *testing.T) {
	for _, tc := range []struct {
		name      string
		cfg       fakeConfig
		wantError string
		want      string
		inEvent   bool
	}{
		{name: "failed", cfg: fakeConfig{Result: apiErrorResult(0.25, errorUsage)},
			wantError: "executor/failed", want: reportedUsage, inEvent: true},
		{name: "usage limit", cfg: fakeConfig{AssistantError: "rate_limit", Result: apiErrorResult(0.25, errorUsage)},
			wantError: "executor/usage_limit", want: reportedUsage, inEvent: true},
		{name: "partly reported", cfg: fakeConfig{Result: apiErrorResult(nil, map[string]any{"output_tokens": 7})},
			wantError: "executor/failed", inEvent: true,
			want: `{"input":null,"cached":null,"cache_write":null,"output":7,"reasoning":null,"cost_usd":null,"state":"partial","source":"harness","model":"claude-sonnet-5-5"}`},
		{name: "result without usage or cost", cfg: fakeConfig{Result: apiErrorResult(nil, nil)},
			wantError: "executor/failed", want: emptyUsage},
		{name: "no result line", cfg: fakeConfig{NoResult: true},
			wantError: "executor/protocol", want: emptyUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.cfg.Script = oneRound(finishRound)
			h := newHarness(t, tc.cfg)
			res, err := h.startOK().Round(context.Background(), executor.Input{})
			wantError(t, err, tc.wantError)
			wantOnlyUsage(t, res, tc.want)
			if _, has := failedEvent(t, h)["usage"]; has != tc.inEvent {
				t.Fatalf("event has usage: got %v, want %v", has, tc.inEvent)
			}
		})
	}
}

func TestRepeatedFailedRoundReturnsLastRunUsage(t *testing.T) {
	fastBackoff(t)
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound), AssistantError: "overloaded",
		TotalCosts: []float64{0.1, 0.2, 0.25}, Result: map[string]any{"subtype": "success", "is_error": true, "terminal_reason": "api_error", "usage": errorUsage}})
	res, err := h.startOK().Round(context.Background(), executor.Input{})
	wantError(t, err, "executor/provider_unavailable")
	if got := len(h.eventsNamed("executor_round_retry")); got != 2 {
		t.Fatalf("retries: got %d, want 2", got)
	}
	wantOnlyUsage(t, res, reportedUsage)
}

func TestFailedLaterRoundReturnsItsOwnCost(t *testing.T) {
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound), TotalCosts: []float64{0.1, 0.25}, UsageRaw: errorUsage,
		ResultOn: []int{2}, Result: map[string]any{"subtype": "success", "is_error": true, "terminal_reason": "api_error"}})
	s := h.startOK()
	if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
		t.Fatal(err)
	}
	res, err := s.Round(context.Background(), executor.Input{Feedback: "checks failed"})
	wantError(t, err, "executor/failed")
	wantOnlyUsage(t, res, `{"input":35,"cached":20,"cache_write":5,"output":7,"reasoning":null,"cost_usd":0.15,"state":"complete","source":"harness","model":"claude-sonnet-5-5"}`)
	if got := s.(*session).prevCost; got != 0.1 {
		t.Fatalf("cost baseline: got %v, want 0.1", got)
	}
}
