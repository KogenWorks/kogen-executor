package claudecode

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/conformance"
)

func flagValue(args []string, flag string) (string, bool) {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == flag {
			return args[i+1], true
		}
	}
	return "", false
}

func envEntries(env []string, key string) []string {
	prefix := key + "="
	var out []string
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			out = append(out, kv)
		}
	}
	return out
}

func TestEveryBuildSessionIsLean(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		role        string
		constraints string
	}{
		{name: "build", role: executor.RoleBuild, constraints: Constraints},
		{name: "review", role: executor.RoleReview, constraints: ReviewConstraints},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := fakeConfig{
				Script: conformance.Script{
					Name:   "lean",
					Rounds: []conformance.RoundScript{finishRound, finishRound},
				},
			}
			if tc.role == executor.RoleReview {
				cfg.Result = map[string]any{"structured_output": map[string]any{"verdict": "approve"}}
			}
			h := newHarness(t, cfg)
			h.task.Role = tc.role
			h.task.Brief.Lean = tc.role == executor.RoleReview
			opts := h.f.options("CLAUDE_CODE_DISABLE_ATTACHMENTS=0", "FORCE_PROMPT_CACHING_5M=0")
			s, err := h.start(opts)
			if err != nil {
				t.Fatalf("Start got error %v, want nil", err)
			}
			t.Cleanup(func() { _ = s.Close() })

			if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
				t.Fatalf("round 1 got error %v, want nil", err)
			}
			if _, err := s.Round(context.Background(), executor.Input{Feedback: "fix the test"}); err != nil {
				t.Fatalf("round 2 got error %v, want nil", err)
			}

			for _, round := range []int{1, 2} {
				args := h.f.argv(round)
				if slices.Contains(args, "--append-system-prompt") {
					t.Errorf("round %d args %v unexpectedly passed --append-system-prompt", round, args)
				}
				if got, ok := flagValue(args, "--system-prompt"); !ok || got != tc.constraints {
					t.Errorf("round %d --system-prompt got (%q, %v), want (%q, true)", round, got, ok, tc.constraints)
				}
				if got, ok := flagValue(args, "--tools"); !ok || got != "Bash,Read,Edit,Write" {
					t.Errorf("round %d --tools got (%q, %v), want (%q, true)", round, got, ok, "Bash,Read,Edit,Write")
				}
				if !slices.Contains(args, "--disable-slash-commands") {
					t.Errorf("round %d args %v missing --disable-slash-commands", round, args)
				}

				env := h.f.env(round)
				for _, want := range []string{"CLAUDE_CODE_DISABLE_ATTACHMENTS=1", "FORCE_PROMPT_CACHING_5M=1"} {
					key, _, _ := strings.Cut(want, "=")
					if got := envEntries(env, key); !reflect.DeepEqual(got, []string{want}) {
						t.Errorf("round %d env %s got %v, want [%q]", round, key, got, want)
					}
				}
			}

			settingsBytes, err := os.ReadFile(filepath.Join(h.task.Dir, "claude-settings.json"))
			if err != nil {
				t.Fatalf("read settings got error %v, want nil", err)
			}
			var settings map[string]any
			if err := json.Unmarshal(settingsBytes, &settings); err != nil {
				t.Fatalf("unmarshal settings got error %v, want nil", err)
			}
			wantAttr := map[string]any{"commit": "", "pr": ""}
			if !reflect.DeepEqual(settings["attribution"], wantAttr) {
				t.Fatalf("settings.attribution got %#v, want %#v", settings["attribution"], wantAttr)
			}
		})
	}
}

func TestAReviewIsLeanOnlyForALeanBrief(t *testing.T) {
	t.Parallel()
	h := newHarness(t, fakeConfig{
		Script: conformance.Script{
			Name:   "non-lean",
			Rounds: []conformance.RoundScript{finishRound, finishRound},
		},
		Result: map[string]any{"structured_output": map[string]any{"verdict": "approve"}},
	})
	h.task.Role = executor.RoleReview
	h.task.Brief.Lean = false
	opts := h.f.options("CLAUDE_CODE_DISABLE_ATTACHMENTS=0", "FORCE_PROMPT_CACHING_5M=0")
	s, err := h.start(opts)
	if err != nil {
		t.Fatalf("Start got error %v, want nil", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
		t.Fatalf("round 1 got error %v, want nil", err)
	}
	if _, err := s.Round(context.Background(), executor.Input{Feedback: "fix the test"}); err != nil {
		t.Fatalf("round 2 got error %v, want nil", err)
	}

	r1Args := h.f.argv(1)
	if got, ok := flagValue(r1Args, "--append-system-prompt"); !ok || got != ReviewConstraints {
		t.Errorf("round 1 --append-system-prompt got (%q, %v), want (%q, true)", got, ok, ReviewConstraints)
	}
	for _, forbidden := range []string{"--system-prompt", "--tools", "--disable-slash-commands"} {
		if slices.Contains(r1Args, forbidden) {
			t.Errorf("round 1 args %v unexpectedly passed %s", r1Args, forbidden)
		}
	}

	r2Args := h.f.argv(2)
	for _, forbidden := range []string{"--system-prompt", "--append-system-prompt", "--tools", "--disable-slash-commands"} {
		if slices.Contains(r2Args, forbidden) {
			t.Errorf("round 2 args %v unexpectedly passed %s", r2Args, forbidden)
		}
	}

	r1Env := h.f.env(1)
	for _, want := range []string{"CLAUDE_CODE_DISABLE_ATTACHMENTS=0", "FORCE_PROMPT_CACHING_5M=0"} {
		key, _, _ := strings.Cut(want, "=")
		if got := envEntries(r1Env, key); !reflect.DeepEqual(got, []string{want}) {
			t.Errorf("round 1 env %s got %v, want [%q]", key, got, want)
		}
	}

	settingsBytes, err := os.ReadFile(filepath.Join(h.task.Dir, "claude-settings.json"))
	if err != nil {
		t.Fatalf("read settings got error %v, want nil", err)
	}
	var settings map[string]any
	if err := json.Unmarshal(settingsBytes, &settings); err != nil {
		t.Fatalf("unmarshal settings got error %v, want nil", err)
	}
	if _, exists := settings["attribution"]; exists {
		t.Fatalf("non-lean settings unexpectedly set attribution: %#v", settings["attribution"])
	}
}
