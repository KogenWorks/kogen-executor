package claudecode

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
)

func TestOrgRefusedEndsRoundWithoutRetry(t *testing.T) {
	const wantDetail = "The organization disabled Claude subscription access for Claude Code (oauth_org_not_allowed). Ask the organization administrator to review access."
	fastBackoff(t)

	for _, tc := range []struct {
		name   string
		role   string
		token  string
		auth   string
		result map[string]any
	}{
		{
			name:   "shape",
			role:   executor.RoleShape,
			result: map[string]any{"is_error": true, "subtype": "success", "terminal_reason": "api_error", "result": "made-up answer"},
		},
		{
			name:   "build",
			role:   executor.RoleBuild,
			result: map[string]any{"is_error": true, "subtype": "success", "terminal_reason": "api_error", "result": "made-up answer"},
		},
		{
			name:   "review",
			role:   executor.RoleReview,
			result: map[string]any{"is_error": true, "subtype": "success", "terminal_reason": "api_error", "result": "made-up answer"},
		},
		{
			name:   "retryable status 503",
			role:   executor.RoleBuild,
			result: map[string]any{"is_error": true, "subtype": "success", "terminal_reason": "api_error", "api_error_status": 503, "result": "made-up answer"},
		},
		{
			name:   "precedence over cloudflare",
			role:   executor.RoleBuild,
			result: map[string]any{"is_error": true, "subtype": "success", "terminal_reason": "api_error", "result": "Attention Required! | Cloudflare"},
		},
		{
			name:   "precedence over auth error with stored token",
			role:   executor.RoleBuild,
			token:  "sk-ant-oat01-SYNTHETIC-ORG-TOKEN",
			auth:   `{"loggedIn":true,"authMethod":"oauth_token","apiProvider":"firstParty"}`,
			result: map[string]any{"is_error": true, "subtype": "success", "terminal_reason": "api_error", "result": "Failed to authenticate. API Error: 401"},
		},
		{
			name:   "precedence over usage limit",
			role:   executor.RoleBuild,
			result: map[string]any{"is_error": true, "subtype": "success", "terminal_reason": "api_error", "result": "quota exceeded"},
		},
		{
			name:   "precedence over context budget",
			role:   executor.RoleBuild,
			result: map[string]any{"is_error": true, "subtype": "success", "terminal_reason": "blocking_limit", "result": "Prompt is too long"},
		},
		{
			name:   "precedence over error_max_turns",
			role:   executor.RoleBuild,
			result: map[string]any{"is_error": true, "subtype": "error_max_turns", "terminal_reason": "max_turns", "result": "made-up answer"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rs := finishRound
			if tc.role != executor.RoleBuild {
				rs = structuredRound("{}")
			}
			h := roleHarness(t, tc.role, fakeConfig{
				Script:         oneRound(rs),
				AssistantError: "oauth_org_not_allowed",
				Result:         tc.result,
				Auth:           tc.auth,
			})
			opts := h.f.options()
			opts.Token = tc.token
			s, err := h.start(opts)
			if err != nil {
				t.Fatalf("Start: %v", err)
			}
			t.Cleanup(func() { s.Close() })

			_, err = s.Round(context.Background(), executor.Input{})
			e := wantError(t, err, "executor/auth_refused")
			if got := e.Detail; got != wantDetail {
				t.Fatalf("error detail got %q, want %q", got, wantDetail)
			}
			ev := failedEvent(t, h)
			if got := ev["detail"]; got != wantDetail {
				t.Fatalf("executor_round_failed detail got %q, want %q", got, wantDetail)
			}
			if got := len(h.eventsNamed("executor_round_retry")); got != 0 {
				t.Fatalf("executor_round_retry count got %d, want 0", got)
			}
			b, rerr := os.ReadFile(filepath.Join(h.f.cfg.State, "calls"))
			if rerr != nil {
				t.Fatalf("read calls: %v", rerr)
			}
			calls, cerr := strconv.Atoi(strings.TrimSpace(string(b)))
			if cerr != nil || calls != 1 {
				t.Fatalf("starts got %q (err %v), want 1", strings.TrimSpace(string(b)), cerr)
			}
		})
	}
}

func TestOrgRefusedWithSuccessResultStaysSuccess(t *testing.T) {
	h := newHarness(t, fakeConfig{
		Script:         oneRound(finishRound),
		AssistantError: "oauth_org_not_allowed",
	})
	s := h.startOK()
	res, err := s.Round(context.Background(), executor.Input{})
	if err != nil {
		t.Fatalf("Round error got %v, want nil", err)
	}
	if res.Ending != executor.EndFinish {
		t.Fatalf("ending got %q, want %q", res.Ending, executor.EndFinish)
	}
}
