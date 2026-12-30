package claudecode

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/conformance"
)

const adopted = "2.1.319"

// writeVersion installs the fake agent as the executable of a version folder. It logs each call
// with that folder and answers --version with answer. Only the compiled version has the pinned
// size.
func writeVersion(t *testing.T, home, version, answer string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	script := "#!/bin/sh\necho " + quote(version) + " \"$1\" >> " + quote(filepath.Join(home, "calls")) +
		"\nif [ \"$1\" = --version ]; then echo " + quote(answer+" (Claude Code)") + "; exit; fi\nexec " + quote(exe) + " \"$@\"\n"
	path := versionPath(home, version)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if version == Version {
		writeStandIn(t, path, script, 0o755)
	} else {
		writeExecutable(t, path, []byte(script), 0o755)
	}
	return path
}

// versionsHarness is a harness whose home has the compiled version and the version folder, with
// ActiveFile holding active.
func versionsHarness(t *testing.T, cfg fakeConfig, active, folder, answer string) (*harness, Options) {
	t.Helper()
	h := newHarness(t, cfg)
	home := filepath.Join(h.f.cfgDir, "home")
	writeVersion(t, home, Version, Version)
	writeVersion(t, home, folder, answer)
	if err := os.WriteFile(filepath.Join(Root(home), ActiveFile), []byte(active), 0o600); err != nil {
		t.Fatal(err)
	}
	return h, h.f.options()
}

// ran are the folders whose executable got the first argument arg, in order.
func ran(t *testing.T, home, arg string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(home, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		if version, ok := strings.CutSuffix(line, " "+arg); ok {
			out = append(out, version)
		}
	}
	return out
}

// checkRuns runs one round and checks that Describe, the sign-in check, the round and the event
// all used the version want.
func checkRuns(t *testing.T, h *harness, opts Options, want string) {
	t.Helper()
	answer := want + " (Claude Code)"
	if got := New(opts).Describe().Version; got != "claude-code "+answer {
		t.Errorf("Describe version: got %q, want %q", got, "claude-code "+answer)
	}
	s, err := h.start(opts)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer s.Close()
	if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
		t.Fatalf("Round: %v", err)
	}
	for _, arg := range []string{"auth", "-p"} {
		if got := ran(t, opts.Home, arg); !slices.Equal(got, []string{want}) {
			t.Errorf("%s ran: got %v, want [%s]", arg, got, want)
		}
	}
	started := h.eventsNamed("executor_started")
	if len(started) != 1 {
		t.Fatalf("executor_started events: got %d, want 1", len(started))
	}
	if got := started[0]["claude_code_version"]; got != answer {
		t.Errorf("claude_code_version: got %v, want %q", got, answer)
	}
	source, present := started[0]["claude_code_source"]
	if want == Version && present {
		t.Errorf("claude_code_source: got %v, want no field", source)
	}
	if want != Version && source != "updated" {
		t.Errorf("claude_code_source: got %v, want updated", source)
	}
}

func TestAdoptedVersionRuns(t *testing.T) {
	t.Parallel()
	h, opts := versionsHarness(t, fakeConfig{Script: oneRound(finishRound)}, adopted+"\n", adopted, adopted)
	checkRuns(t, h, opts, adopted)
}

func TestAdoptedVersionInstallsNothing(t *testing.T) {
	// A wrong installation must not reach the network.
	t.Setenv(SeamEnv, "http://127.0.0.1:1")
	h, opts := versionsHarness(t, fakeConfig{Script: oneRound(finishRound)}, adopted+"\n", adopted, adopted)
	if err := os.RemoveAll(RuntimeDir(opts.Home)); err != nil {
		t.Fatal(err)
	}
	checkRuns(t, h, opts, adopted)
	if _, err := os.Lstat(RuntimeDir(opts.Home)); !os.IsNotExist(err) {
		t.Errorf("compiled folder: got %v, want it absent", err)
	}
}

func TestAdoptedVersionSlowAnswer(t *testing.T) {
	t.Parallel()
	h, opts := versionsHarness(t, fakeConfig{Script: oneRound(finishRound)}, adopted+"\n", adopted, adopted)
	if err := os.RemoveAll(RuntimeDir(opts.Home)); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho " + "'" + adopted + "' \"$1\" >> '" + strings.ReplaceAll(filepath.Join(opts.Home, "calls"), "'", `'\''`) +
		"'\nif [ \"$1\" = --version ]; then sleep 10; echo '" + adopted + " (Claude Code)'; exit; fi\nexec '" +
		strings.ReplaceAll(mustExecutable(t), "'", `'\''`) + "' \"$@\"\n"
	writeExecutable(t, versionPath(opts.Home, adopted), []byte(script), 0o755)
	checkRuns(t, h, opts, adopted)
}

func TestAdoptedVersionNeverAnswers(t *testing.T) {
	t.Parallel()
	_, opts := versionsHarness(t, fakeConfig{Script: oneRound(finishRound)}, adopted+"\n", adopted, adopted)
	if err := os.RemoveAll(RuntimeDir(opts.Home)); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then sleep 300; fi\n"
	writeExecutable(t, versionPath(opts.Home, adopted), []byte(script), 0o755)
	ex := New(opts)
	ex.(*adapter).versionTimeout = 200 * time.Millisecond
	start := time.Now()
	got := ex.Describe().Version
	elapsed := time.Since(start)
	if got != "claude-code unknown" {
		t.Errorf("Describe version: got %q, want %q", got, "claude-code unknown")
	}
	if elapsed >= 60*time.Second {
		t.Errorf("Describe elapsed: got %v, want < 60s", elapsed)
	}
}

func mustExecutable(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

func TestOnlyNewerCheckedVersionIsAdopted(t *testing.T) {
	t.Parallel()
	chmod := func(mode os.FileMode) func(*testing.T, string) {
		return func(t *testing.T, path string) {
			if err := os.Chmod(path, mode); err != nil {
				t.Fatal(err)
			}
		}
	}
	// link replaces the executable with a link to it, after setting the target's mode.
	link := func(mode os.FileMode) func(*testing.T, string) {
		return func(t *testing.T, path string) {
			chmod(mode)(t, path)
			target := path + ".target"
			if err := os.Rename(path, target); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, c := range []struct {
		name, active, folder, answer string
		change                       func(t *testing.T, path string)
		want                         string
	}{
		{name: "more digits", active: "2.1.1000", folder: "2.1.1000", want: "2.1.1000"},
		{name: "white space", active: " \t2.2.0 \n\n", folder: "2.2.0", want: "2.2.0"},
		{name: "seven digits", active: "2.1.1000000", folder: "2.1.1000000", want: Version},
		{name: "older", active: "2.1.100", folder: "2.1.100", want: Version},
		{name: "compiled", active: Version, folder: adopted, want: Version},
		{name: "suffix", active: "2.1.319-beta", folder: "2.1.319-beta", want: Version},
		{name: "empty file", active: "", folder: adopted, want: Version},
		{name: "folder missing", active: adopted, folder: adopted, want: Version, change: func(t *testing.T, path string) {
			if err := os.RemoveAll(filepath.Dir(path)); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "not executable", active: adopted, folder: adopted, want: Version, change: chmod(0o644)},
		{name: "group-writable executable", active: adopted, folder: adopted, want: Version, change: chmod(0o775)},
		{name: "empty executable", active: adopted, folder: adopted, want: Version, change: func(t *testing.T, path string) {
			if err := os.Truncate(path, 0); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "writable folder", active: adopted, folder: adopted, want: Version, change: func(t *testing.T, path string) {
			chmod(0o777)(t, filepath.Dir(path))
		}},
		{name: "link", active: adopted, folder: adopted, want: adopted, change: link(0o755)},
		{name: "link to a group-writable target", active: adopted, folder: adopted, want: Version, change: link(0o775)},
		{name: "another answer", active: adopted, folder: adopted, answer: "2.1.320", want: Version},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if c.answer == "" {
				c.answer = c.folder
			}
			h, opts := versionsHarness(t, fakeConfig{Script: oneRound(finishRound)}, c.active, c.folder, c.answer)
			if c.change != nil {
				c.change(t, versionPath(opts.Home, c.folder))
			}
			checkRuns(t, h, opts, c.want)
		})
	}
}

func TestSessionKeepsItsExecutable(t *testing.T) {
	t.Parallel()
	script := conformance.Script{Name: "unit", Rounds: []conformance.RoundScript{finishRound, finishRound}}
	h, opts := versionsHarness(t, fakeConfig{Script: script}, adopted, adopted, adopted)
	s, err := h.start(opts)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer s.Close()
	if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
		t.Fatalf("round 1: %v", err)
	}
	if err := os.Remove(filepath.Join(Root(opts.Home), ActiveFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Round(context.Background(), executor.Input{Feedback: "again"}); err != nil {
		t.Fatalf("round 2: %v", err)
	}
	if got := ran(t, opts.Home, "-p"); !slices.Equal(got, []string{adopted, adopted}) {
		t.Errorf("rounds ran: got %v, want both %s", got, adopted)
	}
}

func TestActiveNames(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, active string
		mode         os.FileMode
		want         string
	}{
		{"executable", adopted + "\n", 0o755, adopted},
		{"checks of Start are not asked", adopted, 0o775, adopted},
		{"not executable", adopted, 0o644, Version},
		{"not newer", Version, 0o755, Version},
		{"no executable of that version", "2.1.320", 0o755, Version},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			path := writeVersion(t, home, adopted, "0.0.0")
			if err := os.Chmod(path, c.mode); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(Root(home), ActiveFile), []byte(c.active), 0o600); err != nil {
				t.Fatal(err)
			}
			version, got := Active(home)
			if want := filepath.Join(Root(home), c.want, "claude"); version != c.want || got != want {
				t.Errorf("Active: got %s %s, want %s %s", version, got, c.want, want)
			}
			if _, err := os.Stat(filepath.Join(home, "calls")); !os.IsNotExist(err) {
				t.Errorf("calls: got %v, want none", err)
			}
		})
	}
	if ActiveFile != "active" || SourceUpdated != "updated" || SourcePinned != "pinned" {
		t.Errorf("names: got %q %q %q, want active updated pinned", ActiveFile, SourceUpdated, SourcePinned)
	}
	for answer, want := range map[string]string{"2.1.319 (Claude Code)": "2.1.319", "": "", " \n": ""} {
		if got := FirstField(answer); got != want {
			t.Errorf("FirstField(%q): got %q, want %q", answer, got, want)
		}
	}
}
