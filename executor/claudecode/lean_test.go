package claudecode

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
)

func TestLeanRoundArguments(t *testing.T) {
	for _, role := range []string{"build", "review"} {
		for _, n := range []int{1, 2} {
			args := leanRoundArgs(role, "{}", "session", n, "model", "low", "settings.json")
			i := slices.Index(args, "--system-prompt")
			if i < 0 || args[i+1] != constraintsFor(role) || slices.Contains(args, "--append-system-prompt") || !slices.Contains(args, "--disable-slash-commands") {
				t.Errorf("%s round %d: %q", role, n, args)
			}
		}
	}
	env := leanEnv([]string{"CLAUDE_CODE_DISABLE_ATTACHMENTS=0", "FORCE_PROMPT_CACHING_5M=0", "KEEP=1"})
	if !slices.Contains(env, "CLAUDE_CODE_DISABLE_ATTACHMENTS=1") || !slices.Contains(env, "FORCE_PROMPT_CACHING_5M=1") || !slices.Contains(env, "KEEP=1") ||
		slices.Contains(env, "CLAUDE_CODE_DISABLE_ATTACHMENTS=0") || slices.Contains(env, "FORCE_PROMPT_CACHING_5M=0") {
		t.Errorf("env %q", env)
	}
}

func TestOnlyALeanBriefGetsTheLeanSession(t *testing.T) {
	t.Parallel()
	for _, lean := range []bool{false, true} {
		h := newHarness(t, fakeConfig{Script: oneRound(finishRound)})
		h.task.Brief.Lean = lean
		s, err := h.start(h.f.options())
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
			t.Fatal(err)
		}
		argv := h.f.argv(1)
		settings, err := os.ReadFile(filepath.Join(h.task.Dir, "claude-settings.json"))
		if err != nil {
			t.Fatal(err)
		}
		for name, got := range map[string]bool{
			"--system-prompt":          slices.Contains(argv, "--system-prompt"),
			"--tools":                  slices.Contains(argv, "--tools"),
			"--disable-slash-commands": slices.Contains(argv, "--disable-slash-commands"),
			"attachments off":          slices.Contains(h.f.env(1), "CLAUDE_CODE_DISABLE_ATTACHMENTS=1"),
			"attribution setting":      strings.Contains(string(settings), `"attribution"`),
		} {
			if got != lean {
				t.Errorf("lean %v: %s is %v", lean, name, got)
			}
		}
		if slices.Contains(argv, "--append-system-prompt") == lean {
			t.Errorf("lean %v: %q", lean, argv)
		}
	}
}
