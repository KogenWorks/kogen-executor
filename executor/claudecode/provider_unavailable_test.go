package claudecode

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/KogenAI/kogen-executor/executor"
)

func TestProviderUnavailableResults(t *testing.T) {
	fastBackoff(t)
	for _, tc := range []struct {
		name, assistant string
		result          map[string]any
		want            string
		diagnostic      string
	}{
		{"assistant", "overloaded", nil, "executor/provider_unavailable", ""},
		{"authenticate while overloaded", "overloaded", map[string]any{"result": "Unable to authenticate while provider is overloaded"}, "executor/provider_unavailable", ""},
		{"529", "", map[string]any{"result": "API Error: 529 overloaded_error"}, "executor/provider_unavailable", ""},
		{"503", "", map[string]any{"result": "API Error: 503 Service Unavailable"}, "executor/provider_unavailable", ""},
		{"500", "", map[string]any{"result": "API Error: 500 Internal Server Error"}, "executor/provider_unavailable", ""},
		{"599", "", map[string]any{"result": "API Error: 599 Service Unavailable"}, "executor/provider_unavailable", ""},
		{"errors", "", map[string]any{"errors": []string{"overloaded_error: temporarily unavailable"}}, "executor/provider_unavailable", ""},
		{"connect result", "", map[string]any{"result": "API Error: Unable to connect to API (ECONNRESET)"}, "executor/provider_unavailable", "API Error: Unable to connect to API (ECONNRESET)"},
		{"connect errors", "", map[string]any{"errors": []string{"API Error: Unable to connect to API (ECONNRESET)"}}, "executor/provider_unavailable", "API Error: Unable to connect to API (ECONNRESET)"},
		{"refused result", "", map[string]any{"result": "connection refused"}, "executor/provider_unavailable", "connection refused"},
		{"refused errors", "", map[string]any{"errors": []string{"connection refused"}}, "executor/provider_unavailable", "connection refused"},
		{"timeout result", "", map[string]any{"result": "Request timed out"}, "executor/provider_unavailable", "Request timed out"},
		{"timeout errors", "", map[string]any{"errors": []string{"Request timed out"}}, "executor/provider_unavailable", "Request timed out"},
		{"socket result", "", map[string]any{"result": "socket hang up"}, "executor/provider_unavailable", "socket hang up"},
		{"socket errors", "", map[string]any{"errors": []string{"socket hang up"}}, "executor/provider_unavailable", "socket hang up"},
		{"reset result", "", map[string]any{"result": "connection was reset"}, "executor/provider_unavailable", "connection was reset"},
		{"reset errors", "", map[string]any{"errors": []string{"connection was reset"}}, "executor/provider_unavailable", "connection was reset"},
		{"reset wording result", "", map[string]any{"result": "connection reset"}, "executor/provider_unavailable", "connection reset"},
		{"reset wording errors", "", map[string]any{"errors": []string{"connection reset"}}, "executor/provider_unavailable", "connection reset"},
		{"refused code result", "", map[string]any{"result": "ECONNREFUSED"}, "executor/provider_unavailable", "ECONNREFUSED"},
		{"refused code errors", "", map[string]any{"errors": []string{"ECONNREFUSED"}}, "executor/provider_unavailable", "ECONNREFUSED"},
		{"hyphen timeout result", "", map[string]any{"result": "timed-out request"}, "executor/provider_unavailable", "timed-out request"},
		{"hyphen timeout errors", "", map[string]any{"errors": []string{"timed-out request"}}, "executor/provider_unavailable", "timed-out request"},
		{"space timeout result", "", map[string]any{"result": "timed out request"}, "executor/provider_unavailable", "timed out request"},
		{"space timeout errors", "", map[string]any{"errors": []string{"timed out request"}}, "executor/provider_unavailable", "timed out request"},
		{"case insensitive result", "", map[string]any{"result": "SOCKET HANG UP"}, "executor/provider_unavailable", "SOCKET HANG UP"},
		{"case insensitive errors", "", map[string]any{"errors": []string{"SOCKET HANG UP"}}, "executor/provider_unavailable", "SOCKET HANG UP"},
		{"eai_again result", "", map[string]any{"result": "API Error: getaddrinfo EAI_AGAIN api.anthropic.com"}, "executor/provider_unavailable", "API Error: getaddrinfo EAI_AGAIN api.anthropic.com"},
		{"eai_again errors", "", map[string]any{"errors": []string{"API Error: getaddrinfo EAI_AGAIN api.anthropic.com"}}, "executor/provider_unavailable", "API Error: getaddrinfo EAI_AGAIN api.anthropic.com"},
		{"etimedout result", "", map[string]any{"result": "API Error: connect ETIMEDOUT 160.79.104.10:443"}, "executor/provider_unavailable", "API Error: connect ETIMEDOUT 160.79.104.10:443"},
		{"etimedout errors", "", map[string]any{"errors": []string{"API Error: connect ETIMEDOUT 160.79.104.10:443"}}, "executor/provider_unavailable", "API Error: connect ETIMEDOUT 160.79.104.10:443"},
		{"enotfound result", "", map[string]any{"result": "getaddrinfo ENOTFOUND"}, "executor/provider_unavailable", "getaddrinfo ENOTFOUND"},
		{"enotfound errors", "", map[string]any{"errors": []string{"getaddrinfo ENOTFOUND"}}, "executor/provider_unavailable", "getaddrinfo ENOTFOUND"},
		{"epipe result", "", map[string]any{"result": "write EPIPE"}, "executor/provider_unavailable", "write EPIPE"},
		{"epipe errors", "", map[string]any{"errors": []string{"write EPIPE"}}, "executor/provider_unavailable", "write EPIPE"},
		{"fetch failed result", "", map[string]any{"result": "fetch failed"}, "executor/provider_unavailable", "fetch failed"},
		{"fetch failed errors", "", map[string]any{"errors": []string{"fetch failed"}}, "executor/provider_unavailable", "fetch failed"},
		{"api fetch failed result", "", map[string]any{"result": "API Error: fetch failed"}, "executor/provider_unavailable", "API Error: fetch failed"},
		{"api fetch failed errors", "", map[string]any{"errors": []string{"API Error: fetch failed"}}, "executor/provider_unavailable", "API Error: fetch failed"},
		{"lower case eai_again", "", map[string]any{"result": "getaddrinfo eai_again"}, "executor/provider_unavailable", "getaddrinfo eai_again"},
		{"epipe inside word", "", map[string]any{"result": "EPIPEWRAP"}, "executor/failed", ""},
		{"enotfound inside word", "", map[string]any{"result": "ENOTFOUNDX"}, "executor/failed", ""},
		{"fetch failed task text", "", map[string]any{"result": "my unit test for fetch failed assertions"}, "executor/failed", ""},
		{"api fetch failed assertions", "", map[string]any{"result": "API Error: fetch failed assertions"}, "executor/failed", ""},
		{"epipe usage precedence", "", map[string]any{"result": "quota exceeded; write EPIPE"}, "executor/usage_limit", ""},
		{"connection usage precedence", "", map[string]any{"result": "quota exceeded; connection reset"}, "executor/usage_limit", ""},
		{"499", "", map[string]any{"result": "API Error: 499"}, "executor/failed", ""},
		{"600", "", map[string]any{"result": "API Error: 600"}, "executor/failed", ""},
		{"embedded number", "", map[string]any{"result": "API Error: 5030"}, "executor/failed", ""},
		{"unrelated number", "", map[string]any{"result": "request 503 failed"}, "executor/failed", ""},
		{"usage precedence", "overloaded", map[string]any{"result": "quota exceeded"}, "executor/usage_limit", ""},
		{"context precedence", "overloaded", map[string]any{"result": "Prompt is too long"}, "candidate/context_budget_exceeded", ""},
		{"status 408", "", map[string]any{"api_error_status": 408, "result": "Request failed"}, "executor/provider_unavailable", "API status 408"},
		{"status 429", "", map[string]any{"api_error_status": 429, "result": "Request failed"}, "executor/provider_unavailable", "API status 429"},
		{"status 404", "", map[string]any{"api_error_status": 404, "result": "Request failed"}, "executor/failed", ""},
		{"status 407", "", map[string]any{"api_error_status": 407, "result": "Request failed"}, "executor/failed", ""},
		{"status 409", "", map[string]any{"api_error_status": 409, "result": "Request failed"}, "executor/failed", ""},
		{"status 428", "", map[string]any{"api_error_status": 428, "result": "Request failed"}, "executor/failed", ""},
		{"status 430", "", map[string]any{"api_error_status": 430, "result": "Request failed"}, "executor/failed", ""},
		{"status 429 quota exceeded", "", map[string]any{"api_error_status": 429, "result": "quota exceeded"}, "executor/usage_limit", ""},
		{"status 429 API Error: 529 overloaded_error", "", map[string]any{"api_error_status": 429, "result": "API Error: 529 overloaded_error"}, "executor/provider_unavailable", "API Error: 529 overloaded_error"},
		{"status 429 Failed to authenticate", "", map[string]any{"api_error_status": 429, "result": "Failed to authenticate"}, "executor/auth_refused", ""},
		{"status 503", "", map[string]any{"api_error_status": 503, "result": "Request failed"}, "executor/provider_unavailable", "API status 503"},
		{"status 500", "", map[string]any{"api_error_status": 500, "result": "Request failed"}, "executor/provider_unavailable", "API status 500"},
		{"status 599", "", map[string]any{"api_error_status": 599, "result": "Request failed"}, "executor/provider_unavailable", "API status 599"},
		{"status 499", "", map[string]any{"api_error_status": 499, "result": "Request failed"}, "executor/failed", ""},
		{"status 600", "", map[string]any{"api_error_status": 600, "result": "Request failed"}, "executor/failed", ""},
		{"status usage precedence", "", map[string]any{"api_error_status": 500, "result": "quota exceeded"}, "executor/usage_limit", ""},
		{"status context precedence", "", map[string]any{"api_error_status": 503, "result": "Prompt is too long"}, "candidate/context_budget_exceeded", ""},
		{"status auth precedence", "", map[string]any{"api_error_status": 503, "result": "Failed to authenticate"}, "executor/auth_refused", ""},
		{"status cloudflare precedence", "", map[string]any{"api_error_status": 503, "result": "Attention Required! | Cloudflare"}, "executor/provider_blocked", ""},
		{"status text precedence", "", map[string]any{"api_error_status": 503, "result": "API Error: 529 overloaded_error"}, "executor/provider_unavailable", "API Error: 529 overloaded_error"},
		{"fractional status", "", map[string]any{"api_error_status": json.Number("503.5"), "result": "Request failed"}, "executor/failed", ""},
		{"string status", "", map[string]any{"api_error_status": "503", "result": "Request failed"}, "executor/failed", ""},
		{"absent status", "", map[string]any{"result": "Request failed"}, "executor/failed", ""},
		{"status assistant precedence", "overloaded", map[string]any{"api_error_status": 503, "result": "Request failed"}, "executor/provider_unavailable", "overloaded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := map[string]any{"is_error": true, "terminal_reason": "api_error"}
			for k, v := range tc.result {
				result[k] = v
			}
			h := newHarness(t, fakeConfig{Script: oneRound(finishRound), AssistantError: tc.assistant, Result: result})
			s := h.startOK()
			_, err := s.Round(context.Background(), executor.Input{})
			e := wantError(t, err, tc.want)
			if tc.diagnostic != "" && e.Detail != "Claude Code provider unavailable: "+tc.diagnostic {
				t.Fatalf("detail: %q, want diagnostic %q", e.Detail, tc.diagnostic)
			}
		})
	}
}

func TestProviderUnavailableRateLimitResults(t *testing.T) {
	fastBackoff(t)
	ev := func(status any) map[string]any {
		info := map[string]any{"rateLimitType": "five_hour"}
		if status != nil {
			info["status"] = status
		}
		return map[string]any{"type": "rate_limit_event", "rate_limit_info": info}
	}
	resetEvent := func(status string, reset int64) map[string]any {
		event := ev(status)
		event["rate_limit_info"].(map[string]any)["resetsAt"] = reset
		return event
	}
	now := time.Now().Unix()
	for _, tc := range []struct {
		name   string
		events []map[string]any
		result map[string]any
		want   string
		detail string
	}{
		{"allowed", []map[string]any{ev("allowed")}, nil, "executor/provider_unavailable", "rate limit (status allowed)"},
		{"allowed_warning", []map[string]any{ev("allowed_warning")}, nil, "executor/provider_unavailable", "rate limit (status allowed_warning)"},
		{"allowed text", []map[string]any{ev("allowed")}, map[string]any{"result": "Rate limit reached"}, "executor/provider_unavailable", "rate limit (status allowed)"},
		{"allowed_warning text", []map[string]any{ev("allowed_warning")}, map[string]any{"result": "Rate limit reached"}, "executor/provider_unavailable", "rate limit (status allowed_warning)"},
		{"rejected", []map[string]any{ev("rejected")}, nil, "executor/usage_limit", ""},
		{"rejected 30 seconds", []map[string]any{resetEvent("rejected", now+30)}, nil, "executor/provider_unavailable", "rate limit (status rejected)"},
		{"rejected 100 seconds", []map[string]any{resetEvent("rejected", now+100)}, nil, "executor/provider_unavailable", "rate limit (status rejected)"},
		{"rejected 119 seconds", []map[string]any{resetEvent("rejected", now+119)}, nil, "executor/provider_unavailable", "rate limit (status rejected)"},
		{"rejected 120 seconds", []map[string]any{resetEvent("rejected", now+120)}, nil, "executor/provider_unavailable", "rate limit (status rejected)"},
		{"rejected past", []map[string]any{resetEvent("rejected", now-60)}, nil, "executor/provider_unavailable", "rate limit (status rejected)"},
		{"rejected epoch zero", []map[string]any{resetEvent("rejected", 0)}, nil, "executor/provider_unavailable", "rate limit (status rejected)"},
		{"rejected 150 seconds", []map[string]any{resetEvent("rejected", now+150)}, nil, "executor/usage_limit", ""},
		{"rejected one hour", []map[string]any{resetEvent("rejected", now+3600)}, nil, "executor/usage_limit", ""},
		{"allowed then rejected soon", []map[string]any{ev("allowed"), resetEvent("rejected", now+30)}, nil, "executor/provider_unavailable", "rate limit (status rejected)"},
		{"allowed reset then rejected without reset", []map[string]any{resetEvent("allowed", now+30), ev("rejected")}, nil, "executor/usage_limit", ""},
		{"rejected soon result usage limit", []map[string]any{resetEvent("rejected", now+30)}, map[string]any{"result": "usage limit"}, "executor/usage_limit", ""},
		{"rejected soon errors usage limit", []map[string]any{resetEvent("rejected", now+30)}, map[string]any{"errors": []string{"usage limit"}}, "executor/usage_limit", ""},
		{"rejected soon result usage_limit", []map[string]any{resetEvent("rejected", now+30)}, map[string]any{"result": "usage_limit"}, "executor/usage_limit", ""},
		{"rejected soon errors usage_limit", []map[string]any{resetEvent("rejected", now+30)}, map[string]any{"errors": []string{"usage_limit"}}, "executor/usage_limit", ""},
		{"rejected soon result quota exceeded", []map[string]any{resetEvent("rejected", now+30)}, map[string]any{"result": "quota exceeded"}, "executor/usage_limit", ""},
		{"rejected soon errors quota exceeded", []map[string]any{resetEvent("rejected", now+30)}, map[string]any{"errors": []string{"quota exceeded"}}, "executor/usage_limit", ""},
		{"allowed then rejected", []map[string]any{ev("allowed"), ev("rejected")}, nil, "executor/usage_limit", ""},
		{"no event", nil, nil, "executor/usage_limit", ""},
		{"event without status", []map[string]any{ev(nil)}, nil, "executor/usage_limit", ""},
		{"allowed then no status", []map[string]any{ev("allowed"), ev(nil)}, nil, "executor/usage_limit", ""},
		{"allowed then empty status", []map[string]any{ev("allowed"), ev("")}, nil, "executor/usage_limit", ""},
		{"allowed usage limit", []map[string]any{ev("allowed")}, map[string]any{"result": "Usage limit reached"}, "executor/usage_limit", ""},
		{"allowed usage_limit", []map[string]any{ev("allowed")}, map[string]any{"errors": []string{"usage_limit"}}, "executor/usage_limit", ""},
		{"allowed quota exceeded", []map[string]any{ev("allowed")}, map[string]any{"result": "Quota exceeded"}, "executor/usage_limit", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Calculate future resets for this case, not for the start of the entire table.
			for _, event := range tc.events {
				info := event["rate_limit_info"].(map[string]any)
				if reset, ok := info["resetsAt"].(int64); ok && reset != 0 {
					info["resetsAt"] = time.Now().Unix() + (reset - now)
				}
			}
			result := map[string]any{"is_error": true, "subtype": "success", "terminal_reason": "api_error"}
			for k, v := range tc.result {
				result[k] = v
			}
			rounds := make([][]map[string]any, 3)
			for i := range rounds {
				rounds[i] = tc.events
			}
			h := newHarness(t, fakeConfig{Script: oneRound(finishRound), AssistantError: "rate_limit", RoundEvents: rounds, Result: result})
			_, err := h.startOK().Round(context.Background(), executor.Input{})
			e := wantError(t, err, tc.want)
			if tc.detail != "" && e.Detail != "Claude Code provider unavailable: "+tc.detail {
				t.Fatalf("detail: %q, want %q", e.Detail, tc.detail)
			}
		})
	}
}

func TestProviderUnavailableBoundedEvent(t *testing.T) {
	fastBackoff(t)
	text := strings.Repeat("é", 600) + " API Error: 529 " + strings.Repeat("é", 1000)
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound), Result: map[string]any{"is_error": true, "terminal_reason": "api_error", "result": text}})
	s := h.startOK()
	_, err := s.Round(context.Background(), executor.Input{})
	e := wantError(t, err, "executor/provider_unavailable")
	if len(e.Detail) > 1024 || !utf8.ValidString(e.Detail) || !strings.Contains(e.Detail, "529") {
		t.Fatalf("bad detail (%d): %q", len(e.Detail), e.Detail)
	}
	events := h.eventsNamed("executor_round_failed")
	if len(events) != 1 || events[0]["reason"] != executor.ReasonProviderUnavailable || events[0]["detail"] != e.Detail {
		t.Fatalf("events: %#v", events)
	}
	_, err = s.Round(context.Background(), executor.Input{Feedback: "continue"})
	if e := wantError(t, err, "executor/failed"); e.Detail != "the executor session cannot continue after a failed round" {
		t.Fatal(e.Detail)
	}
	if s.Handle().Resume != executor.ResumeNone {
		t.Fatal(s.Handle().Resume)
	}
}

func TestProviderUnavailableLongStatusDiagnostic(t *testing.T) {
	fastBackoff(t)
	text := "API Error:" + strings.Repeat(" ", 1500) + "529"
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound), Result: map[string]any{"is_error": true, "terminal_reason": "api_error", "result": text}})
	_, err := h.startOK().Round(context.Background(), executor.Input{})
	e := wantError(t, err, "executor/provider_unavailable")
	if !strings.Contains(e.Detail, "API Error:") || !strings.Contains(e.Detail, "529") || len(e.Detail) > 1024 {
		t.Fatalf("bad detail: %q", e.Detail)
	}
}

// Exercise the decoded wire value directly: the fake binary's config round-trip
// normalizes 503.0 to 503 before emitting its result.
func TestProviderUnavailableNonIntegerStatus(t *testing.T) {
	for _, status := range []string{"503.0", "503.5", "5.03e2"} {
		t.Run(status, func(t *testing.T) {
			res, err := decodeObject([]byte(`{"is_error":true,"terminal_reason":"api_error","result":"Request failed","api_error_status":` + status + `}`))
			if err != nil {
				t.Fatal(err)
			}
			r := &roundRun{init: true, s: &session{}, result: res}
			_, err = r.finish(0, false, "")
			wantError(t, err, "executor/failed")
		})
	}
}

func TestProviderUnavailableStatusEventDetail(t *testing.T) {
	fastBackoff(t)
	h := newHarness(t, fakeConfig{Script: oneRound(finishRound), Result: map[string]any{"is_error": true, "terminal_reason": "api_error", "api_error_status": 503, "result": "Request failed"}})
	_, err := h.startOK().Round(context.Background(), executor.Input{})
	e := wantError(t, err, "executor/provider_unavailable")
	events := h.eventsNamed("executor_round_failed")
	if !strings.Contains(e.Detail, "API status 503") || len(events) != 1 || events[0]["detail"] != e.Detail {
		t.Fatalf("detail %q, events: %#v", e.Detail, events)
	}
}

func TestProviderConnectionMentionInSuccess(t *testing.T) {
	for _, text := range []string{"Discussing ECONNRESET", "The connection was reset"} {
		t.Run(text, func(t *testing.T) {
			h := newHarness(t, fakeConfig{Script: oneRound(finishRound), Result: map[string]any{"result": text}})
			res, err := h.startOK().Round(context.Background(), executor.Input{})
			if err != nil {
				t.Fatal(err)
			}
			if res.Ending != executor.EndFinish {
				t.Fatalf("ending: %v", res.Ending)
			}
			if retries := h.eventsNamed("executor_round_retry"); len(retries) != 0 {
				t.Fatalf("unexpected retries: %#v", retries)
			}
		})
	}
}

func TestProviderUnavailableRejectedResetBoundary(t *testing.T) {
	for _, seconds := range []int64{119, 120, 121} {
		start := time.Now().Unix()
		r := &roundRun{
			init: true, s: &session{}, rateLimited: true, rateLimitLastHasStatus: true,
			rateLimitInfo: map[string]any{"status": "rejected", "resetsAt": json.Number(strconv.FormatInt(start+seconds, 10))},
			result:        map[string]any{"is_error": true, "subtype": "success", "terminal_reason": "api_error"},
		}
		_, err := r.finish(0, false, "")
		if seconds == 121 && time.Now().Unix() != start {
			t.Skip("clock crossed a second while testing the 121-second boundary")
		}
		want := "executor/provider_unavailable"
		if seconds > 120 {
			want = "executor/usage_limit"
		}
		wantError(t, err, want)
	}
}
