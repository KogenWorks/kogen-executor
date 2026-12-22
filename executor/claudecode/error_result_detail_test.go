package claudecode

import (
	"context"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
)

func TestErrorResultDetail(t *testing.T) {
	const base = `Claude Code reported an error result: subtype "success", terminal reason "api_error"`
	for _, tc := range []struct {
		name, assistant string
		result          map[string]any
		class, detail   string
	}{
		{"failed round", "", map[string]any{"result": "API Error: Connection error."},
			"executor/failed", base + ": API Error: Connection error."},
		{"usage limit", "rate_limit", map[string]any{"result": "API Error: Connection error."},
			"executor/usage_limit", base + ": API Error: Connection error."},
		{"white space and lines", "", map[string]any{"result": "\n\t API Error: 499\r\n\n  try \t later\n"},
			"executor/failed", base + ": API Error: 499 try later"},
		{"long text", "", map[string]any{"result": "API Error: " + strings.Repeat("x", 1000)},
			"executor/failed", base + ": API Error: " + strings.Repeat("x", 189) + "..."},
		{"ordinary text", "", map[string]any{"result": "the tests still fail"},
			"executor/failed", base},
		{"API error mentioned later", "", map[string]any{"result": "the tests still fail with API Error: 499"},
			"executor/failed", base},
		{"errors entry", "", map[string]any{"errors": []any{"first cause"}, "result": "API Error: Connection error."},
			"executor/failed", base + ": first cause"},
		{"empty errors list", "", map[string]any{"errors": []any{}, "result": "API Error: Connection error."},
			"executor/failed", base + ": API Error: Connection error."},
		{"errors entry not a string", "", map[string]any{"errors": []any{7, "second"}, "result": "API Error: Connection error."},
			"executor/failed", base + ": API Error: Connection error."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := map[string]any{"is_error": true, "terminal_reason": "api_error"}
			for k, v := range tc.result {
				result[k] = v
			}
			h := newHarness(t, fakeConfig{Script: oneRound(finishRound), AssistantError: tc.assistant, Result: result})
			s := h.startOK()
			_, err := s.Round(context.Background(), executor.Input{})
			if got := wantError(t, err, tc.class).Detail; got != tc.detail {
				t.Fatalf("error detail: got %q, want %q", got, tc.detail)
			}
			if got := failedEvent(t, h)["detail"]; got != tc.detail {
				t.Fatalf("event detail: got %q, want %q", got, tc.detail)
			}
		})
	}
}
