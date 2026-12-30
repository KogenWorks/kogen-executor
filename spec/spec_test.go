package spec

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/KogenAI/kogen-executor/agent"
	"github.com/KogenAI/kogen-executor/core"
	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/antigravity"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
	"github.com/KogenAI/kogen-executor/thinking"
	"github.com/KogenAI/kogen-loop/provider"
	"github.com/KogenAI/kogen-loop/sys"
)

func TestMain(m *testing.M) {
	if len(os.Args) >= 2 && os.Args[1] == claudecode.HookSubcommand {
		os.Exit(claudecode.RunHook(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}
	switch os.Getenv("SPEC_HELPER") {
	case "claude":
		os.Exit(runFakeClaude(os.Args[1:]))
	case "candidate":
		os.Exit(runFakeCandidate(os.Args[1:]))
	case "agy":
		os.Exit(runFakeAgy(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func runFakeClaude(args []string) int {
	state := os.Getenv("SPEC_CLAUDE_STATE")
	if len(args) >= 1 && args[0] == "--version" {
		if b, err := os.ReadFile(filepath.Join(state, "version.txt")); err == nil {
			fmt.Print(string(b))
			return 0
		}
		fmt.Printf("%s (Claude Code)\n", claudecode.Version)
		return 0
	}
	if len(args) >= 2 && args[0] == "auth" && args[1] == "status" {
		if b, err := os.ReadFile(filepath.Join(state, "auth.json")); err == nil {
			fmt.Print(string(b))
		} else {
			fmt.Println(`{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty","subscriptionType":"max"}`)
		}
		if b, err := os.ReadFile(filepath.Join(state, "auth-exit.txt")); err == nil {
			code, _ := strconv.Atoi(strings.TrimSpace(string(b)))
			return code
		}
		return 0
	}
	callsPath := filepath.Join(state, "calls")
	n := 0
	if b, err := os.ReadFile(callsPath); err == nil {
		n, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	n++
	_ = os.WriteFile(callsPath, []byte(strconv.Itoa(n)+"\n"), 0o600)
	_ = os.WriteFile(filepath.Join(state, fmt.Sprintf("args-%d.txt", n)), []byte(strings.Join(args, "\n")+"\n"), 0o600)
	_ = os.WriteFile(filepath.Join(state, fmt.Sprintf("env-%d.txt", n)), []byte(strings.Join(os.Environ(), "\n")+"\n"), 0o600)
	promptBytes, _ := io.ReadAll(os.Stdin)
	_ = os.WriteFile(filepath.Join(state, fmt.Sprintf("prompt-%d.bin", n)), promptBytes, 0o600)
	fd3 := os.NewFile(3, "fd3")
	if fd3 != nil {
		if tb, err := io.ReadAll(fd3); err == nil && len(tb) > 0 {
			_ = os.WriteFile(filepath.Join(state, fmt.Sprintf("token-%d.bin", n)), tb, 0o600)
		}
		_ = fd3.Close()
	}
	sid := ""
	settingsPath := ""
	for i := 0; i < len(args); i++ {
		if (args[i] == "--session-id" || args[i] == "--resume") && i+1 < len(args) {
			sid = args[i+1]
		}
		if args[i] == "--settings" && i+1 < len(args) {
			settingsPath = args[i+1]
		}
	}
	if settingsPath != "" {
		if sb, err := os.ReadFile(settingsPath); err == nil {
			_ = os.WriteFile(filepath.Join(state, fmt.Sprintf("settings-%d.json", n)), sb, 0o600)
		}
	}
	cwd, _ := os.Getwd()
	if real, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = real
	}
	if sb, err := os.ReadFile(filepath.Join(state, fmt.Sprintf("stderr-%d.txt", n))); err == nil {
		_, _ = os.Stderr.Write(sb)
	}
	if rb, err := os.ReadFile(filepath.Join(state, fmt.Sprintf("round-%d.jsonl", n))); err == nil {
		out := strings.NewReplacer("@SID@", sid, "@CWD@", cwd, "@VER@", claudecode.Version).Replace(string(rb))
		fmt.Print(out)
	} else {
		initEv, _ := json.Marshal(map[string]any{
			"type": "system", "subtype": "init", "cwd": cwd, "session_id": sid,
			"mcp_servers": []any{}, "permissionMode": "bypassPermissions",
			"apiKeySource": "none", "claude_code_version": claudecode.Version, "model": "claude-sonnet-5-5",
		})
		resEv, _ := json.Marshal(map[string]any{
			"type": "result", "subtype": "success", "is_error": false, "result": "done",
			"session_id": sid, "num_turns": 1, "terminal_reason": "completed",
			"structured_output": map[string]any{"verdict": "ok"},
		})
		fmt.Printf("%s\n%s\n", initEv, resEv)
	}
	if eb, err := os.ReadFile(filepath.Join(state, fmt.Sprintf("exit-%d.txt", n))); err == nil {
		code, _ := strconv.Atoi(strings.TrimSpace(string(eb)))
		return code
	}
	return 0
}

func runFakeCandidate(args []string) int {
	ver := os.Getenv("SPEC_CANDIDATE_VER")
	mode := os.Getenv("SPEC_CANDIDATE_MODE")
	if len(args) >= 1 && args[0] == "--version" {
		fmt.Printf("%s (Claude Code)\n", ver)
		return 0
	}
	if len(args) >= 2 && args[0] == "auth" && args[1] == "status" {
		fmt.Println(`{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty","subscriptionType":"max"}`)
		return 0
	}
	_, _ = io.ReadAll(os.Stdin)
	settingsPath := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--settings" && i+1 < len(args) {
			settingsPath = args[i+1]
		}
	}
	var hookBin string
	var hookArgs []string
	if settingsPath != "" {
		var s struct {
			Hooks struct {
				PreToolUse []struct {
					Hooks []struct {
						Command string   `json:"command"`
						Args    []string `json:"args"`
					} `json:"hooks"`
				} `json:"PreToolUse"`
			} `json:"hooks"`
		}
		if b, err := os.ReadFile(settingsPath); err == nil && json.Unmarshal(b, &s) == nil {
			if len(s.Hooks.PreToolUse) > 0 && len(s.Hooks.PreToolUse[0].Hooks) > 0 {
				hookBin = s.Hooks.PreToolUse[0].Hooks[0].Command
				hookArgs = s.Hooks.PreToolUse[0].Hooks[0].Args
			}
		}
	}
	baseURL := os.Getenv("ANTHROPIC_BASE_URL")
	token := os.Getenv("ANTHROPIC_AUTH_TOKEN")
	cwd, _ := os.Getwd()
	messages := []map[string]any{{"role": "user", "content": "start"}}
	for step := 0; step < 8; step++ {
		reqBody, _ := json.Marshal(map[string]any{
			"model": "claude-sonnet-5-5", "max_tokens": 100, "stream": false, "messages": messages,
		})
		req, err := http.NewRequest(http.MethodPost, baseURL+"/v1/messages", bytes.NewReader(reqBody))
		if err != nil {
			return 1
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 1
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		var msg struct {
			Content []struct {
				Type  string         `json:"type"`
				ID    string         `json:"id"`
				Name  string         `json:"name"`
				Input map[string]any `json:"input"`
			} `json:"content"`
		}
		if json.Unmarshal(body, &msg) != nil || len(msg.Content) == 0 {
			return 1
		}
		b := msg.Content[0]
		if b.Type != "tool_use" {
			return 0
		}
		denied := false
		if hookBin != "" {
			hin, _ := json.Marshal(map[string]any{
				"cwd": cwd, "tool_name": b.Name, "tool_use_id": b.ID, "tool_input": b.Input,
			})
			hc := exec.Command(hookBin, hookArgs...)
			hc.Stdin = bytes.NewReader(hin)
			hout, herr := hc.Output()
			if herr != nil || strings.Contains(string(hout), `"permissionDecision":"deny"`) {
				denied = true
			}
		}
		isErr := false
		if denied && mode != "ignore_deny" {
			isErr = true
		} else {
			p, _ := b.Input["file_path"].(string)
			switch b.Name {
			case "Write":
				content, _ := b.Input["content"].(string)
				_ = os.WriteFile(p, []byte(content), 0o600)
			case "Edit":
				oldStr, _ := b.Input["old_string"].(string)
				newStr, _ := b.Input["new_string"].(string)
				if cur, err := os.ReadFile(p); err == nil {
					_ = os.WriteFile(p, []byte(strings.Replace(string(cur), oldStr, newStr, 1)), 0o600)
				}
			}
		}
		messages = append(messages,
			map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "tool_use", "id": b.ID, "name": b.Name, "input": b.Input}}},
			map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": b.ID, "is_error": isErr, "content": "ok"}}},
		)
	}
	return 0
}

func runFakeAgy(args []string) int {
	state := os.Getenv("SPEC_AGY_STATE")
	if len(args) >= 1 && args[0] == "--version" {
		if b, err := os.ReadFile(filepath.Join(state, "version.txt")); err == nil {
			fmt.Print(string(b))
			return 0
		}
		fmt.Println("1.2.3")
		return 0
	}
	if len(args) >= 2 && args[0] == "conversations" && args[1] == "list" {
		if b, err := os.ReadFile(filepath.Join(state, "conversations.txt")); err == nil && slices.Equal(args[2:], []string{"--limit", "0"}) {
			fmt.Print(string(b))
		}
		return 0
	}
	callsPath := filepath.Join(state, "calls")
	n := 0
	if b, err := os.ReadFile(callsPath); err == nil {
		n, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	n++
	_ = os.WriteFile(callsPath, []byte(strconv.Itoa(n)+"\n"), 0o600)
	_ = os.WriteFile(filepath.Join(state, fmt.Sprintf("args-%d.txt", n)), []byte(strings.Join(args, "\n")+"\n"), 0o600)
	_ = os.WriteFile(filepath.Join(state, fmt.Sprintf("env-%d.txt", n)), []byte(strings.Join(os.Environ(), "\n")+"\n"), 0o600)
	if slices.Contains(args, "--input-format") {
		inBytes, _ := io.ReadAll(os.Stdin)
		_ = os.WriteFile(filepath.Join(state, fmt.Sprintf("stdin-%d.bin", n)), inBytes, 0o600)
	}
	if sb, err := os.ReadFile(filepath.Join(state, fmt.Sprintf("sleep-%d.txt", n))); err == nil {
		if ms, err := strconv.Atoi(strings.TrimSpace(string(sb))); err == nil && ms > 0 {
			_ = os.WriteFile(filepath.Join(state, fmt.Sprintf("started-%d.txt", n)), []byte("1\n"), 0o600)
			time.Sleep(time.Duration(ms) * time.Millisecond)
			_ = os.WriteFile(filepath.Join(state, fmt.Sprintf("after-sleep-%d.txt", n)), []byte("1\n"), 0o600)
		}
	}
	if sb, err := os.ReadFile(filepath.Join(state, fmt.Sprintf("stderr-%d.txt", n))); err == nil {
		_, _ = os.Stderr.Write(sb)
	}
	if ob, err := os.ReadFile(filepath.Join(state, fmt.Sprintf("stdout-%d.txt", n))); err == nil {
		_, _ = os.Stdout.Write(ob)
	}
	if eb, err := os.ReadFile(filepath.Join(state, fmt.Sprintf("exit-%d.txt", n))); err == nil {
		code, _ := strconv.Atoi(strings.TrimSpace(string(eb)))
		return code
	}
	return 0
}

type parsedStep struct {
	keyword string
	text    string
	line    int
}

type parsedScenario struct {
	file  string
	name  string
	line  int
	steps []parsedStep
}

func parseFeatures(dir string) ([]parsedScenario, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".feature") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil, fmt.Errorf("no .feature files in %s", dir)
	}
	var all []parsedScenario
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		scs, err := parseFeatureText(name, string(raw))
		if err != nil {
			return nil, err
		}
		all = append(all, scs...)
	}
	return all, nil
}

func parseFeatureText(file, text string) ([]parsedScenario, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	seenFeature := false
	var scenarios []parsedScenario
	var cur *parsedScenario
	var curHasThen bool
	flush := func() error {
		if cur == nil {
			return nil
		}
		if len(cur.steps) == 0 {
			return fmt.Errorf("%s:%d: scenario %q has no steps", file, cur.line, cur.name)
		}
		if !curHasThen {
			return fmt.Errorf("%s:%d: scenario %q has no Then step", file, cur.line, cur.name)
		}
		scenarios = append(scenarios, *cur)
		cur = nil
		curHasThen = false
		return nil
	}
	for i, raw := range lines {
		lineNo := i + 1
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !seenFeature {
			if rest, ok := strings.CutPrefix(trimmed, "Feature:"); ok && strings.TrimSpace(rest) != "" {
				seenFeature = true
				continue
			}
			return nil, fmt.Errorf("%s:%d: unexpected line before Feature: %q", file, lineNo, trimmed)
		}
		if rest, ok := strings.CutPrefix(trimmed, "Scenario:"); ok {
			if err := flush(); err != nil {
				return nil, err
			}
			name := strings.TrimSpace(rest)
			if name == "" {
				return nil, fmt.Errorf("%s:%d: empty Scenario name", file, lineNo)
			}
			cur = &parsedScenario{file: file, name: name, line: lineNo}
			continue
		}
		if cur == nil {
			return nil, fmt.Errorf("%s:%d: unexpected line before Scenario: %q", file, lineNo, trimmed)
		}
		kw, rest := "", ""
		for _, cand := range []string{"Given ", "When ", "Then ", "And ", "But "} {
			if r, ok := strings.CutPrefix(trimmed, cand); ok {
				kw = strings.TrimSpace(cand)
				rest = strings.TrimSpace(r)
				break
			}
		}
		if kw == "" || rest == "" {
			return nil, fmt.Errorf("%s:%d: invalid step line %q", file, lineNo, trimmed)
		}
		if kw == "Then" {
			curHasThen = true
		}
		cur.steps = append(cur.steps, parsedStep{keyword: kw, text: rest, line: lineNo})
	}
	if !seenFeature {
		return nil, fmt.Errorf("%s: missing Feature header", file)
	}
	if err := flush(); err != nil {
		return nil, err
	}
	if len(scenarios) == 0 {
		return nil, fmt.Errorf("%s: no scenarios", file)
	}
	return scenarios, nil
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func bumpPatch(version string) string {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return "9.9.9"
	}
	n, err := strconv.Atoi(parts[2])
	if err != nil {
		return "9.9.9"
	}
	return fmt.Sprintf("%s.%s.%d", parts[0], parts[1], n+1)
}

type sharedBinaries struct {
	exe          string
	claudeMaster string
	agyBinDir    string
	origPath     string
}

func prepareSharedBinaries(t *testing.T) sharedBinaries {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	claudeMaster := filepath.Join(dir, "claude-master")
	script := "#!/bin/sh\nSPEC_HELPER=claude exec " + shQuote(exe) + " \"$@\"\n"
	if err := os.WriteFile(claudeMaster, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	if size, ok := claudecode.RuntimeSize(); ok {
		if err := os.Truncate(claudeMaster, size); err != nil {
			t.Fatal(err)
		}
	}
	agyDir := filepath.Join(dir, "agy-bin")
	if err := os.MkdirAll(agyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	agyScript := "#!/bin/sh\nSPEC_HELPER=agy exec " + shQuote(exe) + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(agyDir, "agy"), []byte(agyScript), 0o700); err != nil {
		t.Fatal(err)
	}
	return sharedBinaries{
		exe:          exe,
		claudeMaster: claudeMaster,
		agyBinDir:    agyDir,
		origPath:     os.Getenv("PATH"),
	}
}

func installLinkedClaude(t *testing.T, master, home string) {
	t.Helper()
	p := claudecode.RuntimePath(home)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(claudecode.Root(home), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(master, p); err != nil {
		t.Fatal(err)
	}
}

func jline(v map[string]any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b) + "\n"
}

func defaultInitLine(overrides map[string]any) string {
	m := map[string]any{
		"type": "system", "subtype": "init", "cwd": "@CWD@", "session_id": "@SID@",
		"mcp_servers": []any{}, "permissionMode": "bypassPermissions",
		"apiKeySource": "none", "claude_code_version": "@VER@", "model": "claude-sonnet-5-5",
	}
	for k, v := range overrides {
		m[k] = v
	}
	return jline(m)
}

func defaultResultLine(overrides map[string]any) string {
	m := map[string]any{
		"type": "result", "subtype": "success", "is_error": false, "result": "done",
		"session_id": "@SID@", "num_turns": 1, "terminal_reason": "completed",
	}
	for k, v := range overrides {
		m[k] = v
	}
	return jline(m)
}

func wantSysErr(t *testing.T, err error, class, reason string) *sys.Error {
	t.Helper()
	e, ok := sys.AsError(err)
	if !ok || e.Class != class || e.Reason != reason {
		t.Fatalf("err=%v want %s/%s", err, class, reason)
	}
	return e
}

type world struct {
	t      *testing.T
	bins   sharedBinaries
	dMulti executor.Descriptor
	dAgg   executor.Descriptor
	dBad   executor.Descriptor

	ccDesc  executor.Descriptor
	agyDesc executor.Descriptor

	decodedMap     map[string]any
	trailingErr    error
	encodedHTML    []byte
	nonNilGot      []string
	inspectedStr   string
	thinkingInput  []any
	thinkingOutput []any

	budgetDefault    map[string]any
	budgetApplied    map[string]any
	classified       map[string]error
	hintedOnce       *sys.Error
	hintedTwice      *sys.Error
	hintedOther      *sys.Error
	hintedNonRefused *sys.Error

	promptText string
	rendered   string
	toolDefs   []map[string]any
	redactIn   string
	redactOut  string

	home         string
	state        string
	checkout     string
	artifactDir  string
	baseEnv      []string
	storedToken  string
	preflightErr map[string]error
	events       []map[string]any
	modelEvs     []map[string]any
	round1Res    executor.RoundResult
	round2Res    executor.RoundResult
	promptBytes  int
	leanState    string

	sess             executor.Session
	repeatErr        error
	repeatCalls      int
	emptyFBErr       error
	afterFailErr     error
	afterExecFailErr error
	execFailCalls    int
	execFailArtDir   string
	afterCloseErr    error
	closeArtDir      string
	closeEvents      []map[string]any
	terminalCalls    int

	hookDenied map[string]struct {
		code int
		out  string
	}
	hookAllowCode  int
	hookAllowOut   string
	hookBadCode    int
	hookBadPolCode int
	hookBadLogCode int
	hookBadLogOut  string
	hookPostCode   int
	hookLogPath    string

	streamErrs   map[string]error
	blockerRes   executor.RoundResult
	reviewRes    executor.RoundResult
	shapeRes     executor.RoundResult
	usageResults []executor.RoundResult
	usageErrs    map[string]error

	trConfigDir   string
	trOpenFile    string
	trOldFile     string
	trRecentFile  string
	trOtherFile   string
	trLinkFile    string
	trDefaultEvs  []map[string]any
	trDisabledEvs []map[string]any

	updHome             string
	updFailVer          string
	updNewer            string
	updBadSHAErr        error
	updBadSizeErr       error
	updActiveAfterBad   string
	updActiveAfterFail  string
	updFailReqs1        []string
	updFailReqs2        []string
	updFailOut1         string
	updFailOut2         string
	updPassOut          string
	updCurOut           string
	updCurReqs          []string
	updActiveMissingVer string
	updMalErr           error
	updUnreachErr       error
	dailyStartErr       error
	dailyHits           []int

	agyState          string
	agyHome           string
	agyCheckout       string
	agyR1             executor.RoundResult
	agyR2             executor.RoundResult
	agyR1Stdin        string
	agyR2Stdin        string
	agyPreservedEnv   string
	agyBadInitErr     error
	agyLeanBRes       executor.RoundResult
	agyLeanRRes       executor.RoundResult
	agyLeanBState     string
	agyLeanRState     string
	agyQRound1        executor.RoundResult
	agyQResumed       executor.RoundResult
	agyQBadTaskErrs   []error
	agyQBadVerErr     error
	agyQBadConvErr    error
	agyQSubstrConvErr error
	agyNSFinish       executor.RoundResult
	agyNSNoCall       executor.RoundResult
	agyNSErrs         []error
	agyCancelErr      error
	agyCancelSurvived bool
	agyCancelDur      time.Duration
	agyDeadlineErr    error
	agyMissingErr     error
	agyExitErr        error
	agyProtoErrs      []error
}

type stepFn func(*world)

var knownTokens = []string{
	"gh" + "p_abcdefgh12", "gh" + "o_abcdefgh12", "gh" + "u_abcdefgh12", "gh" + "s_abcdefgh12", "gh" + "r_abcdefgh12",
	"github_" + "pat_abcdefgh12", "s" + "k-abcdefghij0123456789", "AK" + "IAABCDEFGHIJKLMNOP", "AS" + "IAABCDEFGHIJKLMNOP",
	"xo" + "xb-12345-abcde", "xa" + "pp-12345-abcde", "sk_" + "live_abcdefghij0123456789abcd", "rk_" + "live_abcdefghij0123456789abcd",
	"sk_" + "test_abcdefghij0123456789abcd", "gl" + "pat-abcdefghij0123456789", "np" + "m_abcdefghij0123456789abcdefghij012345",
	"AI" + "zaabcdefghij0123456789abcdefghij01234", "ey" + "Jhbg.eyJzdWI.c2lnbmF0dXJl",
}

func buildSteps() map[string]stepFn {
	return map[string]stepFn{
		`descriptors for v2 multi-role, v2 Build-only aggregate, and wrong contract version`: func(w *world) {
			w.dMulti = executor.Descriptor{
				Name: "m", Contract: executor.Contract, Version: "1",
				Capabilities: executor.Capabilities{Roles: []string{executor.RoleBuild}, MaxRounds: 0},
				RoleCapabilities: map[string]executor.RoleCapabilities{
					executor.RoleShape:  {Structured: true},
					executor.RoleBuild:  {Blocker: true},
					executor.RoleReview: {Structured: true},
				},
			}
			w.dAgg = executor.Descriptor{
				Name: "a", Contract: executor.Contract, Version: "1",
				Capabilities: executor.Capabilities{Roles: []string{executor.RoleShape, executor.RoleBuild, executor.RoleReview}, Blocker: true},
			}
			w.dBad = executor.Descriptor{
				Name: "b", Contract: "kogen.executor/v1", Version: "1",
				Capabilities:     executor.Capabilities{Roles: []string{executor.RoleBuild}},
				RoleCapabilities: map[string]executor.RoleCapabilities{executor.RoleBuild: {}},
			}
		},
		`ValidateRole, For, IsRole, and RoundLimit are evaluated`: func(w *world) {
			for _, role := range []string{executor.RoleShape, executor.RoleBuild, executor.RoleReview} {
				if err := w.dMulti.ValidateRole(role); err != nil {
					w.t.Fatalf("ValidateRole(%s): %v", role, err)
				}
			}
			if err := w.dMulti.Validate(); err != nil {
				w.t.Fatal(err)
			}
		},
		`v2 roles validate and Build falls back to aggregate capabilities while non-Build roles do not`: func(w *world) {
			if rc, ok := w.dAgg.For(executor.RoleBuild); !ok || !rc.Blocker {
				w.t.Fatalf("aggregate build fallback failed: rc=%#v ok=%v", rc, ok)
			}
			if _, ok := w.dAgg.For(executor.RoleShape); ok {
				w.t.Fatal("aggregate must not satisfy shape")
			}
			if _, ok := w.dAgg.For(executor.RoleReview); ok {
				w.t.Fatal("aggregate must not satisfy review")
			}
		},
		`wrong contract versions and unserved roles fail with executor/unavailable`: func(w *world) {
			wantSysErr(w.t, w.dBad.ValidateRole(executor.RoleBuild), "executor", executor.ReasonUnavailable)
			wantSysErr(w.t, w.dAgg.ValidateRole(executor.RoleReview), "executor", executor.ReasonUnavailable)
		},
		`IsRole accepts only shape, build, and review and RoundLimit returns candidate/executor_round_limit`: func(w *world) {
			for _, r := range []string{executor.RoleShape, executor.RoleBuild, executor.RoleReview} {
				if !executor.IsRole(r) {
					w.t.Fatalf("IsRole(%q)=false", r)
				}
			}
			if executor.IsRole("init") || executor.IsRole("") || executor.IsRole("refine") || executor.IsRole("x") {
				w.t.Fatal("IsRole accepted invalid role")
			}
			wantSysErr(w.t, executor.RoundLimit(6), "candidate", "executor_round_limit")
		},
		`fresh Claude Code and Antigravity executors`: func(w *world) {
			w.home = w.t.TempDir()
		},
		`Describe runs on both executors`: func(w *world) {
			w.t.Setenv("PATH", w.t.TempDir())
			w.ccDesc = claudecode.New(claudecode.Options{Home: w.home, Env: []string{"PATH=" + w.bins.origPath, "HOME=" + w.home}}).Describe()
			w.agyDesc = antigravity.New().Describe()
		},
		`both declare contract v2 and serve shape, build, and review with MaxRounds 0 and Resume none`: func(w *world) {
			for _, d := range []executor.Descriptor{w.ccDesc, w.agyDesc} {
				if d.Contract != executor.Contract || d.Capabilities.MaxRounds != 0 || d.Capabilities.Resume != executor.ResumeNone || !d.Capabilities.Continuation || !d.Capabilities.Images || d.Capabilities.Usage != executor.UsageHarness {
					w.t.Fatalf("descriptor=%#v", d)
				}
				for _, role := range []string{executor.RoleShape, executor.RoleBuild, executor.RoleReview} {
					rc, ok := d.For(role)
					if !ok || rc.MaxRounds != 0 || rc.Resume != executor.ResumeNone || !rc.Continuation || !rc.Images || rc.Usage != executor.UsageHarness {
						w.t.Fatalf("%s role %s=%#v ok=%v", d.Name, role, rc, ok)
					}
				}
			}
		},
		`both set Blocker true only on build and Structured true on shape and review`: func(w *world) {
			for _, d := range []executor.Descriptor{w.ccDesc, w.agyDesc} {
				for _, role := range []string{executor.RoleShape, executor.RoleBuild, executor.RoleReview} {
					rc, _ := d.For(role)
					if rc.Blocker != (role == executor.RoleBuild) {
						w.t.Fatalf("%s %s Blocker=%v", d.Name, role, rc.Blocker)
					}
					if rc.Structured != (role != executor.RoleBuild) {
						w.t.Fatalf("%s %s Structured=%v", d.Name, role, rc.Structured)
					}
				}
			}
		},
		`Claude Code declares pretool_hook_write_edit prevention and non-empty role limitations`: func(w *world) {
			for _, role := range []string{executor.RoleShape, executor.RoleBuild, executor.RoleReview} {
				rc, _ := w.ccDesc.For(role)
				if !slices.Contains(rc.Prevention, executor.PreventPreToolWrite) || len(rc.Limitations) == 0 {
					w.t.Fatalf("claudecode %s=%#v", role, rc)
				}
			}
		},
		`JSON inputs with large integers, decimals, trailing tokens, HTML characters, nil slices, and special strings`: func(w *world) {},
		`core.DecodeJSON, core.Display, core.EncodeJSON, core.NonNil, and core.InspectString run`: func(w *world) {
			if err := core.DecodeJSON([]byte(`{"big":9007199254740993,"dec":1.2500,"nested":[42]}`), &w.decodedMap); err != nil {
				w.t.Fatal(err)
			}
			var tmp any
			w.trailingErr = core.DecodeJSON([]byte(`{"a":1} {"b":2}`), &tmp)
			b, err := core.EncodeJSON(map[string]string{"html": "a<b&c>d"})
			if err != nil {
				w.t.Fatal(err)
			}
			w.encodedHTML = b
			var nilSlice []string
			w.nonNilGot = core.NonNil(nilSlice)
			w.inspectedStr = core.InspectString("a\"#{b}\n\u00A0\x1b\x01")
		},
		`DecodeJSON rejects trailing JSON and Display preserves exact integer and decimal text and renders nil as empty`: func(w *world) {
			if w.trailingErr == nil {
				w.t.Fatal("DecodeJSON accepted trailing JSON")
			}
			if _, ok := w.decodedMap["big"].(json.Number); !ok {
				w.t.Fatalf("DecodeJSON did not keep json.Number: %T", w.decodedMap["big"])
			}
			if got := core.Display(w.decodedMap["big"]); got != "9007199254740993" {
				w.t.Fatalf("Display big=%q", got)
			}
			if got := core.Display(w.decodedMap["dec"]); got != "1.2500" {
				w.t.Fatalf("Display dec=%q", got)
			}
			if got := core.Display(nil); got != "" {
				w.t.Fatalf("Display nil=%q", got)
			}
		},
		`EncodeJSON omits HTML escaping and trailing newline and NonNil turns nil slices into empty slices`: func(w *world) {
			if string(w.encodedHTML) != `{"html":"a<b&c>d"}` {
				w.t.Fatalf("EncodeJSON=%q", string(w.encodedHTML))
			}
			if w.nonNilGot == nil || len(w.nonNilGot) != 0 {
				w.t.Fatalf("NonNil=%#v", w.nonNilGot)
			}
		},
		`InspectString escapes quotes, interpolation markers, control bytes, and confusable codepoints`: func(w *world) {
			if w.inspectedStr != `"a\"\#{b}\n\u00A0\e\x01"` {
				w.t.Fatalf("InspectString=%s", w.inspectedStr)
			}
		},
		`provider items containing thinking, redacted_thinking, text blocks, and thinking-only messages`: func(w *world) {
			w.thinkingInput = []any{
				map[string]any{
					"role": "assistant",
					"anthropic_message": map[string]any{
						"content": []any{
							map[string]any{"type": "thinking", "thinking": "secret"},
							map[string]any{"type": "redacted_thinking", "data": "abc"},
							map[string]any{"type": "text", "text": "keep"},
						},
					},
				},
				map[string]any{
					"role": "assistant",
					"anthropic_message": map[string]any{
						"content": []any{
							map[string]any{"type": "thinking", "thinking": "only"},
						},
					},
				},
				map[string]any{"role": "user", "content": "plain"},
			}
		},
		`thinking.Strip processes the items`: func(w *world) {
			w.thinkingOutput = thinking.Strip(w.thinkingInput)
		},
		`thinking and redacted_thinking blocks are removed while text blocks remain`: func(w *world) {
			m0 := w.thinkingOutput[0].(map[string]any)
			am0 := m0["anthropic_message"].(map[string]any)
			blocks := am0["content"].([]any)
			if len(blocks) != 1 || blocks[0].(map[string]any)["type"] != "text" {
				w.t.Fatalf("stripped blocks=%#v", blocks)
			}
			if w.thinkingOutput[2].(map[string]any)["content"] != "plain" {
				w.t.Fatalf("plain item changed: %#v", w.thinkingOutput[2])
			}
		},
		`thinking-only messages drop anthropic_message`: func(w *world) {
			m1 := w.thinkingOutput[1].(map[string]any)
			if _, ok := m1["anthropic_message"]; ok {
				w.t.Fatalf("anthropic_message not dropped: %#v", m1)
			}
		},
		`the original input items are not mutated`: func(w *world) {
			origBlocks := w.thinkingInput[0].(map[string]any)["anthropic_message"].(map[string]any)["content"].([]any)
			if len(origBlocks) != 3 {
				w.t.Fatalf("original input mutated: %#v", origBlocks)
			}
			if _, ok := w.thinkingInput[1].(map[string]any)["anthropic_message"]; !ok {
				w.t.Fatal("original thinking-only message mutated")
			}
		},
		`a provider client with ApplyBuildReview and unavailable errors for budget, idle, transport, and other budgets`: func(w *world) {},
		`BudgetEvent, ClassifyResponseFailure, and WithOriginHint run`: func(w *world) {
			c0 := &provider.Client{}
			w.budgetDefault = agent.BudgetEvent(c0)
			c1 := agent.ApplyBuildReview(&provider.Client{})
			if c1.ResponseBudget != agent.BuildReviewBudget {
				w.t.Fatalf("ApplyBuildReview budget=%v want %v", c1.ResponseBudget, agent.BuildReviewBudget)
			}
			w.budgetApplied = agent.BudgetEvent(c1)
			w.classified = map[string]error{
				"budget_bytes": agent.ClassifyResponseFailure(sys.Fail("provider", "unavailable", "p response wait exceeded 10m0s", 1), agent.BuildReviewBudget, []map[string]any{{"end_reason": "budget", "stream_bytes": 42}}),
				"budget_none":  agent.ClassifyResponseFailure(sys.Fail("provider", "unavailable", "p response wait exceeded 10m0s", 1), agent.BuildReviewBudget, []map[string]any{{"end_reason": "budget", "stream_bytes": 0}}),
				"idle":         agent.ClassifyResponseFailure(sys.Fail("provider", "unavailable", "p stream idle", 1), agent.BuildReviewBudget, []map[string]any{{"end_reason": "idle", "headers_ms": 10}}),
				"transport":    agent.ClassifyResponseFailure(sys.Fail("provider", "unavailable", "p reset", 1), agent.BuildReviewBudget, []map[string]any{{"end_reason": "transport", "headers_ms": 5}}),
				"other_budget": agent.ClassifyResponseFailure(sys.Fail("provider", "unavailable", "p stream idle", 1), 30*time.Minute, []map[string]any{{"end_reason": "idle", "headers_ms": 10}}),
				"other_reason": agent.ClassifyResponseFailure(sys.Fail("provider", "unavailable", "p 500", 1), agent.BuildReviewBudget, []map[string]any{{"end_reason": "status"}}),
				"last_attempt": agent.ClassifyResponseFailure(sys.Fail("provider", "unavailable", "p reset", 1), agent.BuildReviewBudget, []map[string]any{{"end_reason": "idle"}, {"end_reason": "transport"}}),
				"other_err":    agent.ClassifyResponseFailure(sys.Fail("provider", "refused", "p response wait exceeded 10m0s", 1), agent.BuildReviewBudget, []map[string]any{{"end_reason": "budget", "stream_bytes": 10}}),
			}
			refused := sys.Fail("provider", "refused", "saved key belongs to https://other.test", 1)
			w.hintedOnce = agent.WithOriginHint(refused)
			w.hintedTwice = agent.WithOriginHint(w.hintedOnce)
			w.hintedOther = agent.WithOriginHint(sys.Fail("provider", "refused", "invalid key", 1))
			if other := sys.Fail("candidate", "refused", "saved key belongs to https://other.test", 1); agent.WithOriginHint(other) != other {
				w.t.Fatalf("changed a non-provider error: %#v", other)
			}
			w.hintedNonRefused = agent.WithOriginHint(sys.Fail("provider", "unavailable", "saved key belongs to https://other.test", 1))
		},
		`BudgetEvent reports 10 minutes after ApplyBuildReview and 30 minutes by default`: func(w *world) {
			if w.budgetDefault["budget"] != "30 minutes" || w.budgetApplied["budget"] != "10 minutes" {
				w.t.Fatalf("default=%#v applied=%#v", w.budgetDefault, w.budgetApplied)
			}
		},
		`ClassifyResponseFailure distinguishes response_budget_expired, stream_idle_expired, and transport_failure with observations while ignoring other budgets`: func(w *world) {
			bb := wantSysErr(w.t, w.classified["budget_bytes"], "provider", "unavailable")
			if bb.ProviderFailure["response_cause"] != "response_budget_expired" || bb.ProviderFailure["stream_bytes"] != 42 {
				w.t.Fatalf("budget_bytes=%#v detail=%q", bb.ProviderFailure, bb.Detail)
			}
			if !strings.Contains(strings.ToLower(bb.Detail), "receiving") || strings.Contains(strings.ToLower(bb.Detail), "no stream bytes") {
				w.t.Fatalf("budget_bytes detail wrong direction: %q", bb.Detail)
			}
			bn := wantSysErr(w.t, w.classified["budget_none"], "provider", "unavailable")
			if bn.ProviderFailure["response_cause"] != "response_budget_expired" || bn.ProviderFailure["stream_bytes"] != 0 || bn.Detail == bb.Detail || !strings.Contains(strings.ToLower(bn.Detail), "no stream bytes") {
				w.t.Fatalf("budget_none=%#v detail=%q vs %q", bn.ProviderFailure, bn.Detail, bb.Detail)
			}
			id := wantSysErr(w.t, w.classified["idle"], "provider", "unavailable")
			if id.ProviderFailure["response_cause"] != "stream_idle_expired" || id.ProviderFailure["headers_ms"] != 10 {
				w.t.Fatalf("idle=%#v", id.ProviderFailure)
			}
			tr := wantSysErr(w.t, w.classified["transport"], "provider", "unavailable")
			if tr.ProviderFailure["response_cause"] != "transport_failure" || tr.ProviderFailure["headers_ms"] != 5 {
				w.t.Fatalf("transport=%#v", tr.ProviderFailure)
			}
			if got := wantSysErr(w.t, w.classified["last_attempt"], "provider", "unavailable").ProviderFailure["response_cause"]; got != "transport_failure" {
				w.t.Fatalf("last attempt cause=%v", got)
			}
			if or := wantSysErr(w.t, w.classified["other_reason"], "provider", "unavailable"); or.ProviderFailure["response_cause"] != nil {
				w.t.Fatalf("other reason classified: %#v", or.ProviderFailure)
			}
			ob := wantSysErr(w.t, w.classified["other_budget"], "provider", "unavailable")
			if ob.ProviderFailure != nil {
				w.t.Fatalf("other_budget modified: %#v", ob.ProviderFailure)
			}
			oe := wantSysErr(w.t, w.classified["other_err"], "provider", "refused")
			if oe.ProviderFailure != nil {
				w.t.Fatalf("other_err modified: %#v", oe.ProviderFailure)
			}
		},
		`WithOriginHint leaves cross-origin key refusals unchanged with empty OriginRelogin`: func(w *world) {
			if agent.OriginRelogin != "" {
				w.t.Fatalf("OriginRelogin=%q want empty", agent.OriginRelogin)
			}
			if len(w.hintedOnce.Lines) != 0 || len(w.hintedTwice.Lines) != 0 {
				w.t.Fatalf("cross-origin refusal got hint: %#v / %#v", w.hintedOnce.Lines, w.hintedTwice.Lines)
			}
			if len(w.hintedOther.Lines) != 0 || len(w.hintedNonRefused.Lines) != 0 {
				w.t.Fatalf("unrelated error got hint: %#v / %#v", w.hintedOther.Lines, w.hintedNonRefused.Lines)
			}
		},
		`the TestingRules prompt name, a template with known and unknown placeholders, and generic tool names`: func(w *world) {},
		`agent.Prompt, agent.Names, agent.Render, and agent.Defs run`: func(w *world) {
			w.promptText = agent.Prompt(agent.TestingRules)
			w.rendered = agent.Render("hello {{name}} keep {{unknown}}", map[string]string{"name": "world"})
			w.toolDefs = agent.Defs("read_file", "write_file", "list_files", "search_text", "shell", "view_image", "documentation")
		},
		`Prompt returns non-empty testing rules matching Names`: func(w *world) {
			rules, err := os.ReadFile(filepath.Join("..", "agent", "prompts", agent.TestingRules+".md"))
			if err != nil || !slices.Equal(agent.Names(), []string{agent.TestingRules}) || w.promptText != string(rules) {
				w.t.Fatalf("names=%v len=%d", agent.Names(), len(w.promptText))
			}
		},
		`Render replaces known placeholders and keeps unknown placeholders intact`: func(w *world) {
			if w.rendered != "hello world keep {{unknown}}" {
				w.t.Fatalf("rendered=%q", w.rendered)
			}
		},
		`Defs returns definitions for every requested generic tool`: func(w *world) {
			want := []string{"read_file", "write_file", "list_files", "search_text", "shell", "view_image", "documentation"}
			if len(w.toolDefs) != len(want) {
				w.t.Fatalf("defs len=%d want %d", len(w.toolDefs), len(want))
			}
			for i, name := range want {
				if w.toolDefs[i]["name"] != name {
					w.t.Fatalf("def[%d]=%v want %q", i, w.toolDefs[i]["name"], name)
				}
			}
		},
		`a command string containing 8-byte and 7-byte env secrets, PEM keys, URL credentials, Basic and Proxy auth flags, sensitive headers, API tokens, dotted assignments, and exempt names`: func(w *world) {
			w.redactIn = "env8=myenvsec env7=tiny123 " +
				"-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY----- " +
				"https://alice:urlpass123@example.test/api " +
				"curl -u bob:basicpw '-u qbob:qbasicpw' --user u2:u2pw -U 'proxyu:proxypw' --proxy-user p2:p2pw " +
				"-H 'X-Api-Key: hdrsecret' -H 'Authorization: Bearer hdrtok123' " +
				"Authorization: Bearer rawauthtok1\n" +
				"Cookie: theme=dark; sess=cooksecret\n" +
				"-H 'X-Session-Key: alpha hdrtail99' -HCookie:sid=attachedck app.api_token: colonsec99\n" +
				"seen " + strings.Join(knownTokens, " and ") + " here\n" +
				"ghp_abcdef1234567890 app.api_token=dottedsec --clientSecret camelSec --dbPassword camelPw99 sessionToken=camelTok99 pubenv=publicenvval " +
				"TOKEN_FILE=/tmp/tok TOKEN_PATH=/tmp/k SECRET_COUNT=3 PASSWORD_LIMIT=9 MAX_TOKENS=512"
		},
		`claudecode.RedactSecrets runs`: func(w *world) {
			w.redactOut = claudecode.RedactSecrets(w.redactIn, []string{"MY_API_SECRET=myenvsec", "SHORT_SECRET=tiny123", "PUBLIC_ENV_VAR=publicenvval"})
		},
		`every secret value, key, credential, auth password, sensitive header, token, and secret assignment is masked`: func(w *world) {
			for _, leaked := range []string{
				"myenvsec", "BEGIN PRIVATE KEY", "urlpass123", "basicpw", "qbasicpw", "u2pw",
				"proxypw", "p2pw", "hdrsecret", "hdrtail99", "attachedck", "colonsec99", "hdrtok123", "rawauthtok1", "cooksecret",
				"ghp_abcdef1234567890", "dottedsec", "camelSec", "camelPw99", "camelTok99",
			} {
				if strings.Contains(w.redactOut, leaked) {
					w.t.Fatalf("secret %q leaked in %q", leaked, w.redactOut)
				}
			}
			for _, token := range knownTokens {
				if strings.Contains(w.redactOut, token) {
					w.t.Fatalf("known token %q leaked in %q", token, w.redactOut)
				}
			}
			if !strings.Contains(w.redactOut, "[redacted]") {
				w.t.Fatalf("missing [redacted] in %q", w.redactOut)
			}
		},
		`short env values, exempt suffixes, and numeric TOKENS counts remain unmasked`: func(w *world) {
			for _, keep := range []string{"env7=tiny123", "pubenv=publicenvval", "TOKEN_FILE=/tmp/tok", "TOKEN_PATH=/tmp/k", "SECRET_COUNT=3", "PASSWORD_LIMIT=9", "MAX_TOKENS=512"} {
				if !strings.Contains(w.redactOut, keep) {
					w.t.Fatalf("exempt or short value %q masked in %q", keep, w.redactOut)
				}
			}
		},
		`a fake Claude Code runtime with inherited provider, cloud, nested-session, Git, and benign env vars plus a stored token`: func(w *world) {
			w.home = w.t.TempDir()
			w.state = w.t.TempDir()
			w.checkout = w.t.TempDir()
			w.artifactDir = filepath.Join(w.t.TempDir(), "art")
			installLinkedClaude(w.t, w.bins.claudeMaster, w.home)
			w.storedToken = "tok_fd3_secret_value_12345"
			w.baseEnv = []string{
				"PATH=" + w.bins.origPath,
				"HOME=" + w.home,
				"TMPDIR=" + w.t.TempDir(),
				"HTTPS_PROXY=http://proxy.local:8080",
				"LANG=C.UTF-8",
				"SPEC_CLAUDE_STATE=" + w.state,
				"ANTHROPIC_API_KEY=bad-api-key",
				"AWS_SECRET_ACCESS_KEY=bad-aws-secret",
				"CLAUDECODE=1",
				"ANTHROPIC_MODEL=bad-model",
				"GIT_DIR=/tmp/bad-git",
				"GIT_CONFIG_KEY_0=user.name",
				"MAX_THINKING_TOKENS=999",
				"BASH_DEFAULT_TIMEOUT_MS=1",
				"DISABLE_PROMPT_CACHING=1",
			}
		},
		`Start runs with invalid role, bad schema, missing hook command, and refused auth status`: func(w *world) {
			w.preflightErr = map[string]error{}
			opts := claudecode.Options{
				Home:        w.home,
				Env:         w.baseEnv,
				HookCommand: []string{w.bins.exe, claudecode.HookSubcommand},
				Token:       w.storedToken,
			}
			baseTask := executor.Task{
				Role: executor.RoleBuild, Root: w.checkout, Dir: w.artifactDir, Home: w.home,
				Schema: json.RawMessage(`{"type":"object"}`),
			}
			badRole := baseTask
			badRole.Role = "bogus"
			_, w.preflightErr["role"] = claudecode.New(opts).Start(context.Background(), badRole, nil)

			badSchema := baseTask
			badSchema.Schema = json.RawMessage(`[]`)
			_, w.preflightErr["schema"] = claudecode.New(opts).Start(context.Background(), badSchema, nil)

			noHook := opts
			noHook.HookCommand = nil
			_, w.preflightErr["hook"] = claudecode.New(noHook).Start(context.Background(), baseTask, nil)

			for name, authBody := range map[string]string{
				"auth_logged_out": `{"loggedIn":false,"authMethod":"claude.ai","apiProvider":"firstParty"}`,
				"auth_method":     `{"loggedIn":true,"authMethod":"apiKey","apiProvider":"firstParty"}`,
				"auth_provider":   `{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"bedrock"}`,
			} {
				_ = os.WriteFile(filepath.Join(w.state, "auth.json"), []byte(authBody+"\n"), 0o600)
				_, w.preflightErr[name] = claudecode.New(opts).Start(context.Background(), baseTask, nil)
			}
			noToken := opts
			noToken.Token = ""
			_ = os.WriteFile(filepath.Join(w.state, "auth.json"), []byte(`{"loggedIn":false,"authMethod":"claude.ai","apiProvider":"firstParty"}`+"\n"), 0o600)
			_, w.preflightErr["auth_signed_out"] = claudecode.New(noToken).Start(context.Background(), baseTask, nil)
			_ = os.Remove(filepath.Join(w.state, "auth.json"))
		},
		`invalid inputs fail with executor/unavailable and bad auth routes fail with executor/auth_refused`: func(w *world) {
			for _, k := range []string{"role", "schema", "hook"} {
				wantSysErr(w.t, w.preflightErr[k], "executor", executor.ReasonUnavailable)
			}
			for _, k := range []string{"auth_logged_out", "auth_signed_out", "auth_method", "auth_provider"} {
				wantSysErr(w.t, w.preflightErr[k], "executor", executor.ReasonAuthRefused)
			}
		},
		`Start and round 1 run for Shape with valid subscription auth`: func(w *world) {
			opts := claudecode.Options{
				Home:        w.home,
				Env:         w.baseEnv,
				HookCommand: []string{w.bins.exe, claudecode.HookSubcommand},
				Token:       w.storedToken,
			}
			_ = os.WriteFile(filepath.Join(w.state, "stderr-1.txt"), []byte("warn "+w.storedToken+"\n"), 0o600)
			_ = os.WriteFile(filepath.Join(w.state, "round-1.jsonl"), []byte(
				defaultInitLine(map[string]any{"model": "obs-" + w.storedToken})+defaultResultLine(map[string]any{
					"result":            "echo " + w.storedToken,
					"structured_output": map[string]any{"ok": true},
				}),
			), 0o600)
			s, err := claudecode.New(opts).Start(context.Background(), executor.Task{
				Role: executor.RoleShape, Root: w.checkout, Dir: w.artifactDir, Home: w.home,
				Model:  "claude-sonnet-5-5",
				Schema: json.RawMessage(`{"type":"object"}`),
				Brief:  executor.Brief{Stable: "stable", Dynamic: "dynamic"},
			}, func(ev map[string]any) { w.events = append(w.events, ev) })
			if err != nil {
				w.t.Fatal(err)
			}
			defer s.Close()
			res, err := s.Round(context.Background(), executor.Input{})
			if err != nil {
				w.t.Fatal(err)
			}
			w.round1Res = res

			st2 := w.t.TempDir()
			_ = os.WriteFile(filepath.Join(st2, "round-1.jsonl"), []byte(
				defaultInitLine(map[string]any{"model": "obs-" + w.storedToken})+defaultResultLine(map[string]any{
					"structured_output": map[string]any{"ok": true},
				}),
			), 0o600)
			opts2 := opts
			opts2.Env = append(slices.Clone(w.baseEnv), "SPEC_CLAUDE_STATE="+st2)
			s2, err := claudecode.New(opts2).Start(context.Background(), executor.Task{
				Role: executor.RoleShape, Root: w.checkout, Dir: filepath.Join(w.t.TempDir(), "art-model"), Home: w.home,
				Model:  "req-" + w.storedToken,
				Schema: json.RawMessage(`{"type":"object"}`),
				Brief:  executor.Brief{Stable: "stable", Dynamic: "dynamic"},
			}, func(ev map[string]any) { w.modelEvs = append(w.modelEvs, ev) })
			if err != nil {
				w.t.Fatal(err)
			}
			defer s2.Close()
			if _, err := s2.Round(context.Background(), executor.Input{}); err != nil {
				w.t.Fatal(err)
			}
		},
		`the child receives benign vars, managed Kogen vars, and GIT_OPTIONAL_LOCKS=0 with sensitive env vars stripped`: func(w *world) {
			raw, err := os.ReadFile(filepath.Join(w.state, "env-1.txt"))
			if err != nil {
				w.t.Fatal(err)
			}
			envMap := map[string]string{}
			for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
				if k, v, ok := strings.Cut(line, "="); ok {
					envMap[k] = v
				}
			}
			for _, stripped := range []string{"ANTHROPIC_API_KEY", "AWS_SECRET_ACCESS_KEY", "CLAUDECODE", "ANTHROPIC_MODEL", "GIT_DIR", "GIT_CONFIG_KEY_0", "MAX_THINKING_TOKENS", "BASH_DEFAULT_TIMEOUT_MS", "DISABLE_PROMPT_CACHING"} {
				if _, exists := envMap[stripped]; exists {
					w.t.Fatalf("sensitive env %s leaked", stripped)
				}
			}
			if envMap["PATH"] != w.bins.origPath || envMap["HTTPS_PROXY"] != "http://proxy.local:8080" || envMap["LANG"] != "C.UTF-8" {
				w.t.Fatalf("benign env lost: %#v", envMap)
			}
			for k, want := range map[string]string{
				"CLAUDE_CONFIG_DIR":                       claudecode.ConfigDir(w.home),
				"DISABLE_UPDATES":                         "1",
				"CLAUDE_CODE_DISABLE_BACKGROUND_TASKS":    "1",
				"CLAUDE_CODE_DISABLE_AUTO_MEMORY":         "1",
				"GIT_OPTIONAL_LOCKS":                      "0",
				"CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR": "3",
			} {
				if envMap[k] != want {
					w.t.Fatalf("env %s=%q want %q", k, envMap[k], want)
				}
			}
		},
		`the stored token arrives on fd 3 and never appears in child env, emitted events, or round artifacts`: func(w *world) {
			tb, err := os.ReadFile(filepath.Join(w.state, "token-1.bin"))
			if err != nil || string(tb) != w.storedToken {
				w.t.Fatalf("fd3 token=%q err=%v want %q", string(tb), err, w.storedToken)
			}
			envRaw, _ := os.ReadFile(filepath.Join(w.state, "env-1.txt"))
			if strings.Contains(string(envRaw), w.storedToken) {
				w.t.Fatal("stored token leaked in child env")
			}
			evBytes, _ := json.Marshal(w.events)
			if strings.Contains(string(evBytes), w.storedToken) || strings.Contains(w.round1Res.Claim, w.storedToken) {
				w.t.Fatal("stored token leaked in events or claim")
			}
			seenRedactedModel := false
			for _, ev := range w.events {
				if ev["event"] == "executor_round_ended" && ev["model"] == "obs-[redacted]" {
					seenRedactedModel = true
				}
			}
			if !seenRedactedModel {
				w.t.Fatalf("emitted executor_round_ended did not redact model: %s", string(evBytes))
			}
			seenReqRedacted := false
			for _, ev := range w.modelEvs {
				if ev["event"] == "executor_round_ended" {
					if req, _ := ev["requested_model"].(string); req == "req-[redacted]" && !strings.Contains(req, w.storedToken) {
						seenReqRedacted = true
					}
				}
			}
			if !seenReqRedacted {
				mb, _ := json.Marshal(w.modelEvs)
				w.t.Fatalf("emitted executor_round_ended did not redact requested_model: %s", string(mb))
			}
			for _, name := range []string{"round-1.jsonl", "round-1.stderr"} {
				b, err := os.ReadFile(filepath.Join(w.artifactDir, name))
				if err != nil || strings.Contains(string(b), w.storedToken) {
					w.t.Fatalf("artifact %s leaked token or unreadable: err=%v", name, err)
				}
			}
		},
		`a fake Claude Code runtime in a temporary checkout`: func(w *world) {
			w.home = w.t.TempDir()
			w.state = w.t.TempDir()
			w.checkout = w.t.TempDir()
			w.artifactDir = filepath.Join(w.t.TempDir(), "art")
			installLinkedClaude(w.t, w.bins.claudeMaster, w.home)
			w.baseEnv = []string{"PATH=" + w.bins.origPath, "SPEC_CLAUDE_STATE=" + w.state}
		},
		`round 1 and round 2 run for Build and a lean round 1 runs for Review`: func(w *world) {
			opts := claudecode.Options{
				Home:        w.home,
				Env:         w.baseEnv,
				HookCommand: []string{w.bins.exe, claudecode.HookSubcommand},
			}
			ex := claudecode.New(opts)
			brief := executor.Brief{Stable: "stable-body", Dynamic: "dynamic-body"}
			w.promptBytes = ex.(executor.PromptSizer).FirstPromptBytes(executor.RoleBuild, brief)
			s, err := ex.Start(context.Background(), executor.Task{
				Role: executor.RoleBuild, Root: w.checkout, Dir: w.artifactDir, Home: w.home,
				Schema: json.RawMessage(`{"type":"object","properties":{"blocker":{"type":"object"}}}`),
				Brief:  brief,
			}, nil)
			if err != nil {
				w.t.Fatal(err)
			}
			defer s.Close()
			if w.round1Res, err = s.Round(context.Background(), executor.Input{}); err != nil {
				w.t.Fatal(err)
			}
			if w.round2Res, err = s.Round(context.Background(), executor.Input{Feedback: "fix check"}); err != nil {
				w.t.Fatal(err)
			}
			w.leanState = w.t.TempDir()
			leanOpts := opts
			leanOpts.Env = []string{"PATH=" + w.bins.origPath, "SPEC_CLAUDE_STATE=" + w.leanState}
			ls, err := claudecode.New(leanOpts).Start(context.Background(), executor.Task{
				Role: executor.RoleReview, Root: w.checkout, Dir: filepath.Join(w.t.TempDir(), "art-lean"), Home: w.home,
				Schema: json.RawMessage(`{"type":"object"}`),
				Brief:  executor.Brief{Stable: "s", Dynamic: "d", Lean: true},
			}, nil)
			if err != nil {
				w.t.Fatal(err)
			}
			defer ls.Close()
			if _, err := ls.Round(context.Background(), executor.Input{}); err != nil {
				w.t.Fatal(err)
			}
			if _, err := ls.Round(context.Background(), executor.Input{Feedback: "recheck lean"}); err != nil {
				w.t.Fatal(err)
			}
		},
		`round 1 passes --session-id, --json-schema, --disallowedTools ScheduleWakeup, and a system prompt with target framing without --max-turns`: func(w *world) {
			argsB, err := os.ReadFile(filepath.Join(w.state, "args-1.txt"))
			if err != nil {
				w.t.Fatal(err)
			}
			args := strings.Split(strings.TrimSpace(string(argsB)), "\n")
			if !slices.Contains(args, "--session-id") || !slices.Contains(args, "--json-schema") {
				w.t.Fatalf("missing session-id or json-schema in %v", args)
			}
			if slices.Contains(args, "--max-turns") {
				w.t.Fatalf("unexpected --max-turns in %v", args)
			}
			idx := slices.Index(args, "--disallowedTools")
			if idx < 0 || idx+1 >= len(args) || args[idx+1] != "ScheduleWakeup" {
				w.t.Fatalf("missing ScheduleWakeup in %v", args)
			}
			promptB, err := os.ReadFile(filepath.Join(w.state, "prompt-1.bin"))
			if err != nil {
				w.t.Fatal(err)
			}
			si := slices.Index(args, "--system-prompt")
			if si < 0 || slices.Contains(args, "--append-system-prompt") {
				w.t.Fatalf("Build round 1 does not pass its framing as the system prompt: %v", args)
			}
			p := strings.Join(args[si+1:], "\n")
			if !strings.Contains(p, "6 rounds") || !strings.Contains(p, "150 turns") || !strings.Contains(strings.ToLower(p), "target") {
				w.t.Fatalf("system prompt missing target framing: %q", p[:min(len(p), 300)])
			}
			if string(promptB) != "stable-body\n\ndynamic-body" {
				w.t.Fatalf("Build prompt repeats the framing: %q", promptB[:min(len(promptB), 300)])
			}
		},
		`FirstPromptBytes matches the exact stdin bytes sent on round 1 and round 2 passes --resume`: func(w *world) {
			promptB, err := os.ReadFile(filepath.Join(w.state, "prompt-1.bin"))
			if err != nil {
				w.t.Fatal(err)
			}
			if len(promptB) != w.promptBytes {
				w.t.Fatalf("FirstPromptBytes=%d actual=%d", w.promptBytes, len(promptB))
			}
			args2B, err := os.ReadFile(filepath.Join(w.state, "args-2.txt"))
			if err != nil {
				w.t.Fatal(err)
			}
			args2 := strings.Split(strings.TrimSpace(string(args2B)), "\n")
			if !slices.Contains(args2, "--resume") || slices.Contains(args2, "--session-id") {
				w.t.Fatalf("round 2 args=%v", args2)
			}
		},
		`the lean Review round passes --system-prompt, --tools Bash,Read,Edit,Write, --disable-slash-commands, lean env vars, and empty attribution`: func(w *world) {
			for round := 1; round <= 2; round++ {
				argsB, err := os.ReadFile(filepath.Join(w.leanState, fmt.Sprintf("args-%d.txt", round)))
				if err != nil {
					w.t.Fatal(err)
				}
				args := strings.Split(strings.TrimSpace(string(argsB)), "\n")
				spi := slices.Index(args, "--system-prompt")
				if spi < 0 || spi+1 >= len(args) || strings.TrimSpace(args[spi+1]) == "" || slices.Contains(args, "--append-system-prompt") || !slices.Contains(args, "--disable-slash-commands") {
					w.t.Fatalf("lean round %d args=%v", round, args)
				}
				ti := slices.Index(args, "--tools")
				if ti < 0 || ti+1 >= len(args) || args[ti+1] != "Bash,Read,Edit,Write" {
					w.t.Fatalf("lean round %d tools args=%v", round, args)
				}
				if round == 2 && !slices.Contains(args, "--resume") {
					w.t.Fatalf("lean round 2 missing --resume: %v", args)
				}
			}
			envB, _ := os.ReadFile(filepath.Join(w.leanState, "env-1.txt"))
			if !strings.Contains(string(envB), "CLAUDE_CODE_DISABLE_ATTACHMENTS=1\n") || !strings.Contains(string(envB), "FORCE_PROMPT_CACHING_5M=1\n") || strings.Contains(string(envB), "GIT_OPTIONAL_LOCKS=") {
				w.t.Fatalf("lean env missing flags")
			}
			setB, err := os.ReadFile(filepath.Join(w.leanState, "settings-1.json"))
			if err != nil {
				w.t.Fatal(err)
			}
			var setObj struct {
				Attribution map[string]string `json:"attribution"`
			}
			if err := json.Unmarshal(setB, &setObj); err != nil || setObj.Attribution["commit"] != "" || setObj.Attribution["pr"] != "" || len(setObj.Attribution) != 2 {
				w.t.Fatalf("lean settings attribution=%s", string(setB))
			}
		},
		`a running Claude Code session on the fake runtime`: func(w *world) {
			w.home = w.t.TempDir()
			w.state = w.t.TempDir()
			w.checkout = w.t.TempDir()
			w.artifactDir = filepath.Join(w.t.TempDir(), "art")
			installLinkedClaude(w.t, w.bins.claudeMaster, w.home)
			w.baseEnv = []string{"PATH=" + w.bins.origPath, "SPEC_CLAUDE_STATE=" + w.state}
			opts := claudecode.Options{
				Home: w.home, Env: w.baseEnv, HookCommand: []string{w.bins.exe, claudecode.HookSubcommand},
			}
			s, err := claudecode.New(opts).Start(context.Background(), executor.Task{
				Role: executor.RoleBuild, Root: w.checkout, Dir: w.artifactDir, Home: w.home,
				Schema: json.RawMessage(`{"type":"object"}`),
			}, nil)
			if err != nil {
				w.t.Fatal(err)
			}
			w.sess = s
		},
		`alternating feedbacks run across rounds and then an identical feedback repeats consecutively`: func(w *world) {
			defer w.sess.Close()
			for _, fb := range []string{"", "fail-A", "fail-B", "fail-A"} {
				if _, err := w.sess.Round(context.Background(), executor.Input{Feedback: fb}); err != nil {
					w.t.Fatalf("alternating feedback %q failed: %v", fb, err)
				}
			}
			_, w.repeatErr = w.sess.Round(context.Background(), executor.Input{Feedback: "fail-A"})
			b, _ := os.ReadFile(filepath.Join(w.state, "calls"))
			w.repeatCalls, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		},
		`alternating feedbacks succeed and the consecutive repeat stops before launching with executor/repeated_failure naming the feedback`: func(w *world) {
			e := wantSysErr(w.t, w.repeatErr, "executor", executor.ReasonRepeatedFailure)
			if !strings.Contains(e.Detail, "fail-A") {
				w.t.Fatalf("detail=%q missing feedback", e.Detail)
			}
			if w.repeatCalls != 4 {
				w.t.Fatalf("calls=%d want 4 (5th must not launch)", w.repeatCalls)
			}
		},
		`a session receives empty feedback on round 2 or another round after failing or closing`: func(w *world) {
			state2 := w.t.TempDir()
			opts := claudecode.Options{
				Home: w.home, Env: []string{"PATH=" + w.bins.origPath, "SPEC_CLAUDE_STATE=" + state2},
				HookCommand: []string{w.bins.exe, claudecode.HookSubcommand},
			}
			s1, err := claudecode.New(opts).Start(context.Background(), executor.Task{
				Role: executor.RoleBuild, Root: w.checkout, Dir: filepath.Join(w.t.TempDir(), "a1"), Home: w.home,
				Schema: json.RawMessage(`{"type":"object"}`),
			}, nil)
			if err != nil {
				w.t.Fatal(err)
			}
			defer s1.Close()
			if _, err := s1.Round(context.Background(), executor.Input{Feedback: "first"}); err != nil {
				w.t.Fatal(err)
			}
			_, w.emptyFBErr = s1.Round(context.Background(), executor.Input{Feedback: ""})
			_, w.afterFailErr = s1.Round(context.Background(), executor.Input{Feedback: "after-fail"})

			w.closeArtDir = filepath.Join(w.t.TempDir(), "a2")
			s2, err := claudecode.New(opts).Start(context.Background(), executor.Task{
				Role: executor.RoleBuild, Root: w.checkout, Dir: w.closeArtDir, Home: w.home,
				Schema: json.RawMessage(`{"type":"object"}`),
			}, func(ev map[string]any) { w.closeEvents = append(w.closeEvents, ev) })
			if err != nil {
				w.t.Fatal(err)
			}
			if err := s2.Close(); err != nil {
				w.t.Fatal(err)
			}
			_, w.afterCloseErr = s2.Round(context.Background(), executor.Input{})
			b, _ := os.ReadFile(filepath.Join(state2, "calls"))
			w.terminalCalls, _ = strconv.Atoi(strings.TrimSpace(string(b)))

			state3 := w.t.TempDir()
			_ = os.WriteFile(filepath.Join(state3, "exit-1.txt"), []byte("1\n"), 0o600)
			opts3 := claudecode.Options{
				Home: w.home, Env: []string{"PATH=" + w.bins.origPath, "SPEC_CLAUDE_STATE=" + state3},
				HookCommand: []string{w.bins.exe, claudecode.HookSubcommand},
			}
			w.execFailArtDir = filepath.Join(w.t.TempDir(), "a3")
			s3, err := claudecode.New(opts3).Start(context.Background(), executor.Task{
				Role: executor.RoleBuild, Root: w.checkout, Dir: w.execFailArtDir, Home: w.home,
				Schema: json.RawMessage(`{"type":"object"}`),
			}, nil)
			if err != nil {
				w.t.Fatal(err)
			}
			defer s3.Close()
			if _, err := s3.Round(context.Background(), executor.Input{}); err == nil {
				w.t.Fatal("expected executed round 1 to fail")
			}
			_, w.afterExecFailErr = s3.Round(context.Background(), executor.Input{Feedback: "after-exec-fail"})
			b3, _ := os.ReadFile(filepath.Join(state3, "calls"))
			w.execFailCalls, _ = strconv.Atoi(strings.TrimSpace(string(b3)))
		},
		`Round fails with executor/failed without launching Claude Code`: func(w *world) {
			wantSysErr(w.t, w.emptyFBErr, "executor", executor.ReasonFailed)
			wantSysErr(w.t, w.afterFailErr, "executor", executor.ReasonFailed)
			wantSysErr(w.t, w.afterCloseErr, "executor", executor.ReasonFailed)
			wantSysErr(w.t, w.afterExecFailErr, "executor", executor.ReasonFailed)
			if w.terminalCalls != 1 {
				w.t.Fatalf("calls=%d want 1", w.terminalCalls)
			}
			if _, err := os.Stat(filepath.Join(w.closeArtDir, "round-1.jsonl")); !os.IsNotExist(err) {
				w.t.Fatalf("closed session created round-1.jsonl: %v", err)
			}
			for _, ev := range w.closeEvents {
				if ev["event"] == "executor_round_started" {
					w.t.Fatalf("closed session emitted executor_round_started: %#v", ev)
				}
			}
			if w.execFailCalls != 1 {
				w.t.Fatalf("execFailCalls=%d want 1", w.execFailCalls)
			}
			if _, err := os.Stat(filepath.Join(w.execFailArtDir, "round-2.jsonl")); !os.IsNotExist(err) {
				w.t.Fatalf("failed session created round-2.jsonl: %v", err)
			}
		},
		`a checkout with protected files, a protected directory, a hard link, an escaping symlink, an artifact directory, and a regular editable file`: func(w *world) {
			w.checkout = w.t.TempDir()
			if real, err := filepath.EvalSymlinks(w.checkout); err == nil {
				w.checkout = real
			}
			w.artifactDir = filepath.Join(w.checkout, ".art")
			if err := os.MkdirAll(filepath.Join(w.checkout, "pdir"), 0o700); err != nil {
				w.t.Fatal(err)
			}
			if err := os.MkdirAll(w.artifactDir, 0o700); err != nil {
				w.t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(w.checkout, "protected.txt"), []byte("keep\n"), 0o600); err != nil {
				w.t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(w.checkout, "pdir", "inner.txt"), []byte("keep\n"), 0o600); err != nil {
				w.t.Fatal(err)
			}
			if err := os.Link(filepath.Join(w.checkout, "protected.txt"), filepath.Join(w.checkout, "hardlink.txt")); err != nil {
				w.t.Fatal(err)
			}
			outside := filepath.Join(w.t.TempDir(), "outside.txt")
			if err := os.WriteFile(outside, []byte("out\n"), 0o600); err != nil {
				w.t.Fatal(err)
			}
			if err := os.Symlink(outside, filepath.Join(w.checkout, "escape-link.txt")); err != nil {
				w.t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(w.checkout, "editable.txt"), []byte("edit\n"), 0o600); err != nil {
				w.t.Fatal(err)
			}
		},
		`RunHook pretool runs for every denied target, an allowed target, ReadOnly mode, and invalid input, and posttool runs`: func(w *world) {
			w.hookLogPath = filepath.Join(w.artifactDir, "hook-log.jsonl")
			polPath := filepath.Join(w.artifactDir, "policy.json")
			pol := map[string]any{
				"root":         w.checkout,
				"protected":    []string{"protected.txt", "pdir"},
				"log":          w.hookLogPath,
				"nonce":        "n1",
				"artifact_dir": w.artifactDir,
			}
			pb, _ := json.Marshal(pol)
			if err := os.WriteFile(polPath, pb, 0o600); err != nil {
				w.t.Fatal(err)
			}
			roPath := filepath.Join(w.artifactDir, "policy-ro.json")
			pol["read_only"] = true
			pbRO, _ := json.Marshal(pol)
			if err := os.WriteFile(roPath, pbRO, 0o600); err != nil {
				w.t.Fatal(err)
			}
			runPre := func(policyFile, id, filePath string) (int, string) {
				in, _ := json.Marshal(map[string]any{
					"cwd": w.checkout, "tool_name": "Write", "tool_use_id": id,
					"tool_input": map[string]any{"file_path": filePath},
				})
				var out, errb bytes.Buffer
				code := claudecode.RunHook([]string{"pretool", "--policy", policyFile}, bytes.NewReader(in), &out, &errb)
				return code, out.String()
			}
			w.hookDenied = map[string]struct {
				code int
				out  string
			}{}
			for name, target := range map[string]string{
				"protected_file": "protected.txt",
				"protected_dir":  "pdir/inner.txt",
				"hard_link":      "hardlink.txt",
				"git_file":       ".git/config",
				"escape_rel":     "../outside.txt",
				"escape_sym":     "escape-link.txt",
				"artifact_dir":   ".art/hook-log.jsonl",
				"missing_path":   "",
			} {
				c, o := runPre(polPath, "id-"+name, target)
				w.hookDenied[name] = struct {
					code int
					out  string
				}{code: c, out: o}
			}
			cRO, oRO := runPre(roPath, "id-read_only", "editable.txt")
			w.hookDenied["read_only"] = struct {
				code int
				out  string
			}{code: cRO, out: oRO}

			w.hookAllowCode, w.hookAllowOut = runPre(polPath, "id-allow", "editable.txt")

			var outBad, errBad bytes.Buffer
			w.hookBadCode = claudecode.RunHook([]string{"pretool", "--policy", polPath}, strings.NewReader("{bad"), &outBad, &errBad)

			var outBadPol, errBadPol bytes.Buffer
			w.hookBadPolCode = claudecode.RunHook([]string{"pretool", "--policy", filepath.Join(w.artifactDir, "missing-policy.json")}, strings.NewReader("{}"), &outBadPol, &errBadPol)

			badLogPol := filepath.Join(w.artifactDir, "policy-badlog.json")
			blb, _ := json.Marshal(map[string]any{"root": w.checkout, "protected": []string{"protected.txt"}, "log": w.artifactDir, "nonce": "n2"})
			_ = os.WriteFile(badLogPol, blb, 0o600)
			w.hookBadLogCode, w.hookBadLogOut = runPre(badLogPol, "id-badlog", "protected.txt")

			postIn, _ := json.Marshal(map[string]any{"cwd": w.checkout, "tool_name": "Bash", "tool_use_id": "id-bash"})
			var outPost, errPost bytes.Buffer
			w.hookPostCode = claudecode.RunHook([]string{"posttool", "--policy", polPath}, bytes.NewReader(postIn), &outPost, &errPost)
		},
		`pretool denies every protected, hard-linked, .git, escaping, artifact-dir, missing-path, and ReadOnly target with PreToolUse deny JSON and sentinel records`: func(w *world) {
			for name, r := range w.hookDenied {
				var resp struct {
					HookSpecificOutput struct {
						HookEventName      string `json:"hookEventName"`
						PermissionDecision string `json:"permissionDecision"`
					} `json:"hookSpecificOutput"`
				}
				if r.code != 0 || json.Unmarshal([]byte(r.out), &resp) != nil || resp.HookSpecificOutput.HookEventName != "PreToolUse" || resp.HookSpecificOutput.PermissionDecision != "deny" {
					w.t.Fatalf("denied case %q: code=%d out=%q", name, r.code, r.out)
				}
			}
			logB, err := os.ReadFile(w.hookLogPath)
			if err != nil {
				w.t.Fatal(err)
			}
			for name := range w.hookDenied {
				if !strings.Contains(string(logB), `"tool_use_id":"id-`+name+`"`) {
					w.t.Fatalf("missing sentinel for %q", name)
				}
			}
			if !strings.Contains(string(logB), `"tool_use_id":"id-allow"`) {
				w.t.Fatal("missing sentinel for allowed call")
			}
			if w.hookBadLogCode != 2 || w.hookBadLogOut != "" {
				w.t.Fatalf("unwritable log emitted output or wrong code: code=%d out=%q", w.hookBadLogCode, w.hookBadLogOut)
			}
		},
		`pretool allows the regular editable file and exits 2 on invalid policy or input`: func(w *world) {
			if w.hookAllowCode != 0 || w.hookAllowOut != "" {
				w.t.Fatalf("allow: code=%d out=%q", w.hookAllowCode, w.hookAllowOut)
			}
			if w.hookBadCode != 2 || w.hookBadPolCode != 2 {
				w.t.Fatalf("bad input/policy codes=%d/%d want 2/2", w.hookBadCode, w.hookBadPolCode)
			}
		},
		`posttool logs observed and always exits 0`: func(w *world) {
			if w.hookPostCode != 0 {
				w.t.Fatalf("posttool code=%d want 0", w.hookPostCode)
			}
			logB, _ := os.ReadFile(w.hookLogPath)
			if !strings.Contains(string(logB), `"decision":"observed"`) {
				w.t.Fatalf("posttool did not log observed: %s", string(logB))
			}
			var out, errb bytes.Buffer
			if c := claudecode.RunHook([]string{"posttool", "--policy", "/nonexistent/policy.json"}, strings.NewReader("{}"), &out, &errb); c != 0 {
				w.t.Fatalf("posttool with missing policy exited %d want 0", c)
			}
		},
		`a fake Claude Code runtime scripted for bad init fields, unhooked writes, denied writes that ran, Build blockers, and Review structured output`: func(w *world) {
			w.home = w.t.TempDir()
			w.checkout = w.t.TempDir()
			if real, err := filepath.EvalSymlinks(w.checkout); err == nil {
				w.checkout = real
			}
			installLinkedClaude(w.t, w.bins.claudeMaster, w.home)
			w.streamErrs = map[string]error{}
		},
		`Round executes each scripted stream`: func(w *world) {
			runStream := func(role string, lines string, writeSentinel func(artDir string)) (executor.RoundResult, error) {
				st := w.t.TempDir()
				art := filepath.Join(w.t.TempDir(), "art")
				_ = os.WriteFile(filepath.Join(st, "round-1.jsonl"), []byte(lines), 0o600)
				opts := claudecode.Options{
					Home: w.home, Env: []string{"PATH=" + w.bins.origPath, "SPEC_CLAUDE_STATE=" + st},
					HookCommand: []string{w.bins.exe, claudecode.HookSubcommand},
				}
				s, err := claudecode.New(opts).Start(context.Background(), executor.Task{
					Role: role, Root: w.checkout, Dir: art, Home: w.home,
					Schema: json.RawMessage(`{"type":"object"}`),
				}, nil)
				if err != nil {
					w.t.Fatal(err)
				}
				defer s.Close()
				if writeSentinel != nil {
					writeSentinel(art)
				}
				return s.Round(context.Background(), executor.Input{})
			}
			_, w.streamErrs["apiKey"] = runStream(executor.RoleBuild, defaultInitLine(map[string]any{"apiKeySource": "env"})+defaultResultLine(nil), nil)
			_, w.streamErrs["sid"] = runStream(executor.RoleBuild, defaultInitLine(map[string]any{"session_id": "wrong"})+defaultResultLine(nil), nil)
			_, w.streamErrs["perm"] = runStream(executor.RoleBuild, defaultInitLine(map[string]any{"permissionMode": "default"})+defaultResultLine(nil), nil)
			_, w.streamErrs["mcp"] = runStream(executor.RoleBuild, defaultInitLine(map[string]any{"mcp_servers": []any{map[string]any{"name": "s"}}})+defaultResultLine(nil), nil)
			_, w.streamErrs["cwd"] = runStream(executor.RoleBuild, defaultInitLine(map[string]any{"cwd": w.t.TempDir()})+defaultResultLine(nil), nil)

			unhooked := defaultInitLine(nil) +
				jline(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
					map[string]any{"type": "tool_use", "id": "tu-1", "name": "Write", "input": map[string]any{"file_path": filepath.Join(w.checkout, "a.txt")}},
				}}}) +
				jline(map[string]any{"type": "user", "message": map[string]any{"content": []any{
					map[string]any{"type": "tool_result", "tool_use_id": "tu-1", "is_error": false, "content": "wrote"},
				}}}) +
				defaultResultLine(nil)
			_, w.streamErrs["unhooked"] = runStream(executor.RoleBuild, unhooked, nil)
			for _, tool := range []string{"Edit", "MultiEdit", "NotebookEdit"} {
				inp := map[string]any{"file_path": filepath.Join(w.checkout, "a.txt")}
				if tool == "NotebookEdit" {
					inp = map[string]any{"notebook_path": filepath.Join(w.checkout, "nb.ipynb")}
				}
				u := defaultInitLine(nil) +
					jline(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
						map[string]any{"type": "tool_use", "id": "tu-" + tool, "name": tool, "input": inp},
					}}}) +
					jline(map[string]any{"type": "user", "message": map[string]any{"content": []any{
						map[string]any{"type": "tool_result", "tool_use_id": "tu-" + tool, "is_error": false, "content": "wrote"},
					}}}) +
					defaultResultLine(nil)
				_, w.streamErrs["unhooked_"+tool] = runStream(executor.RoleBuild, u, nil)
			}

			_, w.streamErrs["denied_ran"] = runStream(executor.RoleBuild, unhooked, func(artDir string) {
				pb, err := os.ReadFile(filepath.Join(artDir, "hook-policy.json"))
				if err != nil {
					w.t.Fatal(err)
				}
				var p struct{ Nonce, Log string }
				_ = json.Unmarshal(pb, &p)
				line, _ := json.Marshal(map[string]any{
					"nonce": p.Nonce, "hook": "pretool", "tool_use_id": "tu-1", "tool_name": "Write", "decision": "deny", "reason": "protected",
				})
				_ = os.WriteFile(p.Log, append(line, '\n'), 0o600)
			})

			var err error
			w.blockerRes, err = runStream(executor.RoleBuild, defaultInitLine(nil)+defaultResultLine(map[string]any{
				"structured_output": map[string]any{
					"blocker": map[string]any{"paths": []string{"p.txt"}, "reason": "contradiction", "evidence": "cmd failed"},
				},
			}), nil)
			if err != nil {
				w.t.Fatalf("blocker stream failed: %v", err)
			}
			w.reviewRes, err = runStream(executor.RoleReview, defaultInitLine(nil)+defaultResultLine(map[string]any{
				"structured_output": map[string]any{"verdict": "approve"},
			}), nil)
			if err != nil {
				w.t.Fatalf("review stream failed: %v", err)
			}
			w.shapeRes, err = runStream(executor.RoleShape, defaultInitLine(nil)+defaultResultLine(map[string]any{
				"structured_output": map[string]any{"proposal": "ready"},
			}), nil)
			if err != nil {
				w.t.Fatalf("shape stream failed: %v", err)
			}
			_, w.streamErrs["review_missing"] = runStream(executor.RoleReview, defaultInitLine(nil)+defaultResultLine(nil), nil)
			_, w.streamErrs["shape_missing"] = runStream(executor.RoleShape, defaultInitLine(nil)+defaultResultLine(nil), nil)
		},
		`non-none apiKeySource fails with executor/auth_refused and bad session_id, permissionMode, mcp_servers, or cwd fails with executor/protocol`: func(w *world) {
			wantSysErr(w.t, w.streamErrs["apiKey"], "executor", executor.ReasonAuthRefused)
			for _, k := range []string{"sid", "perm", "mcp", "cwd"} {
				wantSysErr(w.t, w.streamErrs[k], "executor", executor.ReasonProtocol)
			}
		},
		`an unhooked write or a hook-denied write that ran fails with executor/protocol`: func(w *world) {
			for _, k := range []string{"unhooked", "unhooked_Edit", "unhooked_MultiEdit", "unhooked_NotebookEdit", "denied_ran"} {
				wantSysErr(w.t, w.streamErrs[k], "executor", executor.ReasonProtocol)
			}
		},
		`Build blockers return EndBlocker with typed BlockerClaim and Review returns Structured JSON while missing structured_output fails with executor/protocol`: func(w *world) {
			if w.blockerRes.Ending != executor.EndBlocker || w.blockerRes.Blocker == nil || !slices.Equal(w.blockerRes.Blocker.Paths, []string{"p.txt"}) {
				w.t.Fatalf("blockerRes=%#v", w.blockerRes)
			}
			if !strings.Contains(string(w.reviewRes.Structured), `"approve"`) || !strings.Contains(string(w.shapeRes.Structured), `"ready"`) {
				w.t.Fatalf("structured review=%s shape=%s", string(w.reviewRes.Structured), string(w.shapeRes.Structured))
			}
			wantSysErr(w.t, w.streamErrs["review_missing"], "executor", executor.ReasonProtocol)
			wantSysErr(w.t, w.streamErrs["shape_missing"], "executor", executor.ReasonProtocol)
		},
		`a fake Claude Code runtime scripted for complete, partial, and unknown usage across rounds plus error streams`: func(w *world) {
			w.home = w.t.TempDir()
			w.checkout = w.t.TempDir()
			if real, err := filepath.EvalSymlinks(w.checkout); err == nil {
				w.checkout = real
			}
			installLinkedClaude(w.t, w.bins.claudeMaster, w.home)
			w.usageErrs = map[string]error{}
		},
		`Round runs the usage and error scripts`: func(w *world) {
			st := w.t.TempDir()
			_ = os.WriteFile(filepath.Join(st, "round-1.jsonl"), []byte(
				defaultInitLine(nil)+defaultResultLine(map[string]any{
					"usage":          map[string]any{"input_tokens": 10, "cache_read_input_tokens": 20, "cache_creation_input_tokens": 30, "output_tokens": 5},
					"total_cost_usd": 0.25,
				}),
			), 0o600)
			_ = os.WriteFile(filepath.Join(st, "round-2.jsonl"), []byte(
				defaultInitLine(nil)+defaultResultLine(map[string]any{
					"usage":          map[string]any{"cache_creation_input_tokens": 7},
					"total_cost_usd": 0.40,
				}),
			), 0o600)
			_ = os.WriteFile(filepath.Join(st, "round-3.jsonl"), []byte(
				defaultInitLine(nil)+defaultResultLine(nil),
			), 0o600)
			_ = os.WriteFile(filepath.Join(st, "round-4.jsonl"), []byte(
				defaultInitLine(nil)+defaultResultLine(map[string]any{
					"usage": map[string]any{"input_tokens": 10, "cache_read_input_tokens": 20, "output_tokens": 5},
				}),
			), 0o600)
			_ = os.WriteFile(filepath.Join(st, "round-5.jsonl"), []byte(
				defaultInitLine(nil)+defaultResultLine(map[string]any{
					"usage": map[string]any{"input_tokens": 10, "cache_read_input_tokens": 20, "cache_creation_input_tokens": 30},
				}),
			), 0o600)
			opts := claudecode.Options{
				Home: w.home, Env: []string{"PATH=" + w.bins.origPath, "SPEC_CLAUDE_STATE=" + st},
				HookCommand: []string{w.bins.exe, claudecode.HookSubcommand},
			}
			s, err := claudecode.New(opts).Start(context.Background(), executor.Task{
				Role: executor.RoleBuild, Root: w.checkout, Dir: filepath.Join(w.t.TempDir(), "u"), Home: w.home,
				Schema: json.RawMessage(`{"type":"object"}`),
			}, nil)
			if err != nil {
				w.t.Fatal(err)
			}
			defer s.Close()
			for i, fb := range []string{"", "f2", "f3", "f4", "f5"} {
				r, err := s.Round(context.Background(), executor.Input{Feedback: fb})
				if err != nil {
					w.t.Fatalf("usage round %d failed: %v", i+1, err)
				}
				w.usageResults = append(w.usageResults, r)
			}
			runErr := func(lines string) error {
				es := w.t.TempDir()
				_ = os.WriteFile(filepath.Join(es, "round-1.jsonl"), []byte(lines), 0o600)
				eopts := opts
				eopts.Env = []string{"PATH=" + w.bins.origPath, "SPEC_CLAUDE_STATE=" + es}
				esess, err := claudecode.New(eopts).Start(context.Background(), executor.Task{
					Role: executor.RoleBuild, Root: w.checkout, Dir: filepath.Join(w.t.TempDir(), "e"), Home: w.home,
					Schema: json.RawMessage(`{"type":"object"}`),
				}, nil)
				if err != nil {
					w.t.Fatal(err)
				}
				defer esess.Close()
				_, err = esess.Round(context.Background(), executor.Input{})
				return err
			}
			w.usageErrs["org"] = runErr(
				defaultInitLine(nil) +
					jline(map[string]any{"type": "assistant", "error": "oauth_org_not_allowed", "message": map[string]any{"content": []any{}}}) +
					defaultResultLine(map[string]any{"subtype": "error_during_execution", "is_error": true, "result": "You have hit your usage limit"}),
			)
			w.usageErrs["prompt_long"] = runErr(
				defaultInitLine(nil) +
					defaultResultLine(map[string]any{"subtype": "error_during_execution", "is_error": true, "result": "Prompt is too long"}),
			)
			w.usageErrs["blocking_limit"] = runErr(
				defaultInitLine(nil) +
					defaultResultLine(map[string]any{"subtype": "error_during_execution", "is_error": true, "terminal_reason": "blocking_limit", "result": "context refused"}),
			)
			w.usageErrs["usage_limit"] = runErr(
				defaultInitLine(nil) +
					defaultResultLine(map[string]any{"subtype": "error_during_execution", "is_error": true, "result": "You have hit your usage limit"}),
			)
			pendingTool := jline(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
				map[string]any{"type": "tool_use", "id": "b1", "name": "Bash", "input": map[string]any{"command": "true"}},
			}}})
			w.usageErrs["provider_5xx"] = runErr(
				defaultInitLine(nil) + pendingTool +
					defaultResultLine(map[string]any{"subtype": "error_during_execution", "is_error": true, "result": "API Error: 503 service unavailable"}),
			)
			w.usageErrs["provider_overload"] = runErr(
				defaultInitLine(nil) + pendingTool +
					defaultResultLine(map[string]any{"subtype": "error_during_execution", "is_error": true, "result": "overloaded_error"}),
			)
			w.usageErrs["provider_status"] = runErr(
				defaultInitLine(nil) + pendingTool +
					defaultResultLine(map[string]any{"subtype": "error_during_execution", "is_error": true, "result": "request failed", "api_error_status": 529}),
			)
			w.usageErrs["provider_conn"] = runErr(
				defaultInitLine(nil) + pendingTool +
					defaultResultLine(map[string]any{"subtype": "error_during_execution", "is_error": true, "result": "read tcp: ECONNRESET"}),
			)
		},
		`complete usage sums input, cache_read, and cache_write with CostUSD deltas while partial and unknown states stay accurate`: func(w *world) {
			u1 := w.usageResults[0].Usage
			if u1.State != executor.UsageComplete || u1.Input == nil || *u1.Input != 60 || *u1.Cached != 20 || *u1.CacheWrite != 30 || *u1.Output != 5 || u1.CostUSD == nil || *u1.CostUSD != 0.25 {
				w.t.Fatalf("u1=%#v", u1)
			}
			u2 := w.usageResults[1].Usage
			if u2.State != executor.UsagePartial || u2.Input != nil || u2.CacheWrite == nil || *u2.CacheWrite != 7 || u2.CostUSD == nil || *u2.CostUSD != 0.15 {
				w.t.Fatalf("u2=%#v", u2)
			}
			u3 := w.usageResults[2].Usage
			if u3.State != executor.UsageUnknown || u3.Input != nil || u3.Output != nil {
				w.t.Fatalf("u3=%#v", u3)
			}
			u4 := w.usageResults[3].Usage
			if u4.State != executor.UsagePartial || u4.Input != nil || u4.Cached == nil || *u4.Cached != 20 || u4.Output == nil || *u4.Output != 5 {
				w.t.Fatalf("u4=%#v", u4)
			}
			u5 := w.usageResults[4].Usage
			if u5.State != executor.UsagePartial || u5.Input == nil || *u5.Input != 60 || u5.Cached == nil || *u5.Cached != 20 || u5.Output != nil {
				w.t.Fatalf("u5=%#v", u5)
			}
		},
		`oauth_org_not_allowed returns executor/auth_refused, Prompt is too long returns candidate/context_budget_exceeded, hard usage limit returns executor/usage_limit, and 5xx or overload returns executor/provider_unavailable`: func(w *world) {
			wantSysErr(w.t, w.usageErrs["org"], "executor", executor.ReasonAuthRefused)
			wantSysErr(w.t, w.usageErrs["prompt_long"], "candidate", "context_budget_exceeded")
			wantSysErr(w.t, w.usageErrs["blocking_limit"], "candidate", "context_budget_exceeded")
			wantSysErr(w.t, w.usageErrs["usage_limit"], "executor", executor.ReasonUsageLimit)
			for _, k := range []string{"provider_5xx", "provider_overload", "provider_conn", "provider_status"} {
				wantSysErr(w.t, w.usageErrs[k], "executor", executor.ReasonProviderUnavailable)
			}
		},
		`a Claude Code config directory with old, recent, non-transcript, and symlinked project files`: func(w *world) {
			w.home = w.t.TempDir()
			w.state = w.t.TempDir()
			w.checkout = w.t.TempDir()
			installLinkedClaude(w.t, w.bins.claudeMaster, w.home)
			w.trConfigDir = claudecode.ConfigDir(w.home)
			projDir := filepath.Join(w.trConfigDir, "projects", "-work")
			if err := os.MkdirAll(projDir, 0o700); err != nil {
				w.t.Fatal(err)
			}
			oldTime := time.Now().Add(-25 * time.Hour)
			recentTime := time.Now().Add(-23 * time.Hour)
			w.trOldFile = filepath.Join(projDir, "11111111-1111-4111-8111-111111111111.jsonl")
			w.trRecentFile = filepath.Join(projDir, "22222222-2222-4222-8222-222222222222.jsonl")
			w.trOtherFile = filepath.Join(projDir, "notes.txt")
			plain := filepath.Join(projDir, "notes.jsonl")
			if err := os.WriteFile(plain, []byte("{}\n"), 0o600); err != nil {
				w.t.Fatal(err)
			}
			_ = os.Chtimes(plain, oldTime, oldTime)
			w.trLinkFile = filepath.Join(projDir, "33333333-3333-4333-8333-333333333333.jsonl")
			for _, p := range []string{w.trOldFile, w.trRecentFile, w.trOtherFile} {
				if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
					w.t.Fatal(err)
				}
			}
			_ = os.Chtimes(w.trOldFile, oldTime, oldTime)
			_ = os.Chtimes(w.trRecentFile, recentTime, recentTime)
			_ = os.Chtimes(w.trOtherFile, oldTime, oldTime)
			target := filepath.Join(w.t.TempDir(), "target.jsonl")
			_ = os.WriteFile(target, []byte("{}\n"), 0o600)
			_ = os.Chtimes(target, oldTime, oldTime)
			if err := os.Symlink(target, w.trLinkFile); err != nil {
				w.t.Fatal(err)
			}
			if err := exec.Command("touch", "-h", "-t", "202001010000", w.trLinkFile).Run(); err != nil {
				w.t.Fatal(err)
			}
		},
		`Start runs with default retention while another session is open, then that session closes and Start runs again, and another Start disables retention`: func(w *world) {
			opts := claudecode.Options{
				Home: w.home, Env: []string{"PATH=" + w.bins.origPath, "HOME=" + w.home, "SPEC_CLAUDE_STATE=" + w.state},
				HookCommand: []string{w.bins.exe, claudecode.HookSubcommand},
			}
			startOne := func(o claudecode.Options, sink executor.Sink) executor.Session {
				s, err := claudecode.New(o).Start(context.Background(), executor.Task{
					Role: executor.RoleBuild, Root: w.checkout, Dir: filepath.Join(w.t.TempDir(), "art"), Home: o.Home,
					Schema: json.RawMessage(`{"type":"object"}`),
				}, sink)
				if err != nil {
					w.t.Fatal(err)
				}
				return s
			}
			sOpen := startOne(opts, nil)
			projDir := filepath.Join(w.trConfigDir, "projects", "-work")
			w.trOpenFile = filepath.Join(projDir, sOpen.Handle().SessionID+".jsonl")
			if err := os.WriteFile(w.trOpenFile, []byte("{}\n"), 0o600); err != nil {
				w.t.Fatal(err)
			}
			oldTime := time.Now().Add(-25 * time.Hour)
			_ = os.Chtimes(w.trOpenFile, oldTime, oldTime)

			aliasHome := w.t.TempDir()
			installLinkedClaude(w.t, w.bins.claudeMaster, aliasHome)
			if err := os.Symlink(w.trConfigDir, claudecode.ConfigDir(aliasHome)); err != nil {
				w.t.Fatal(err)
			}
			aliasOpts := opts
			aliasOpts.Home = aliasHome
			aliasOpts.Env = []string{"PATH=" + w.bins.origPath, "HOME=" + aliasHome, "SPEC_CLAUDE_STATE=" + w.state}
			s2 := startOne(aliasOpts, func(ev map[string]any) { w.trDefaultEvs = append(w.trDefaultEvs, ev) })
			_ = s2.Close()
			if _, err := os.Stat(w.trOpenFile); err != nil {
				w.t.Fatalf("open session transcript was pruned early: %v", err)
			}
			if _, err := os.Stat(w.trOldFile); !os.IsNotExist(err) {
				w.t.Fatalf("old unprotected transcript still present: %v", err)
			}

			_ = sOpen.Close()
			s3 := startOne(opts, nil)
			_ = s3.Close()

			for _, dur := range []time.Duration{0, -time.Minute} {
				d := dur
				old2 := filepath.Join(projDir, fmt.Sprintf("44444444-4444-4444-8444-%012d.jsonl", int(dur/time.Minute)+10))
				_ = os.WriteFile(old2, []byte("{}\n"), 0o600)
				_ = os.Chtimes(old2, oldTime, oldTime)
				optsDis := opts
				optsDis.TranscriptRetention = &d
				s4 := startOne(optsDis, func(ev map[string]any) { w.trDisabledEvs = append(w.trDisabledEvs, ev) })
				_ = s4.Close()
				if _, err := os.Stat(old2); err != nil {
					w.t.Fatalf("non-positive retention %v pruned %s: %v", dur, old2, err)
				}
			}
		},
		`default retention prunes old unprotected transcripts while keeping recent, non-transcript, symlink, and open-session transcripts`: func(w *world) {
			if _, err := os.Stat(w.trOldFile); !os.IsNotExist(err) {
				w.t.Fatal("old file not pruned")
			}
			for _, kept := range []string{w.trRecentFile, w.trOtherFile, filepath.Join(filepath.Dir(w.trOtherFile), "notes.jsonl")} {
				if _, err := os.Stat(kept); err != nil {
					w.t.Fatalf("expected %s kept: %v", kept, err)
				}
			}
			if _, err := os.Lstat(w.trLinkFile); err != nil {
				w.t.Fatalf("expected symlink kept: %v", err)
			}
			sawTranscripts := false
			for _, ev := range w.trDefaultEvs {
				if ev["event"] == "executor_started" && ev["transcripts"] != nil {
					sawTranscripts = true
				}
			}
			if !sawTranscripts {
				w.t.Fatalf("default retention did not emit transcripts report: %#v", w.trDefaultEvs)
			}
		},
		`closing the open session allows a later Start to prune its old transcript`: func(w *world) {
			if _, err := os.Stat(w.trOpenFile); !os.IsNotExist(err) {
				w.t.Fatalf("closed session transcript not pruned: %v", err)
			}
		},
		`non-positive TranscriptRetention skips pruning without a transcripts report`: func(w *world) {
			for _, ev := range w.trDisabledEvs {
				if ev["event"] == "executor_started" {
					if _, has := ev["transcripts"]; has {
						w.t.Fatalf("disabled retention emitted transcripts field: %#v", ev)
					}
				}
			}
		},
		`a loopback download origin serving passing, hook-failing, manifest-mismatch, current, and malformed candidate releases`: func(w *world) {
			w.updHome = w.t.TempDir()
			w.updNewer = bumpPatch(claudecode.Version)
		},
		`claudecode.Update runs against manifest-mismatch, failing, passing, current, malformed, and unreachable origins`: func(w *world) {
			platform, ok := claudecode.Supported()
			if !ok {
				w.t.Skip("unsupported platform")
			}
			makeCand := func(ver, mode string) []byte {
				return []byte("#!/bin/sh\nSPEC_HELPER=candidate SPEC_CANDIDATE_VER=" + shQuote(ver) + " SPEC_CANDIDATE_MODE=" + shQuote(mode) + " exec " + shQuote(w.bins.exe) + " \"$@\"\n")
			}
			var mu sync.Mutex
			var reqs []string
			latestBody := w.updNewer + "\n"
			candBytes := makeCand(w.updNewer, "pass")
			manifestBadSHA := true
			manifestBadSize := false
			latestStatus := http.StatusOK
			srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				mu.Lock()
				reqs = append(reqs, r.URL.Path)
				lb := latestBody
				cb := candBytes
				badSHA := manifestBadSHA
				badSize := manifestBadSize
				st := latestStatus
				mu.Unlock()
				switch {
				case r.URL.Path == "/latest":
					if st != http.StatusOK {
						http.Error(rw, "down", st)
						return
					}
					_, _ = io.WriteString(rw, lb)
				case strings.HasSuffix(r.URL.Path, "/manifest.json"):
					sum := sha256.Sum256(cb)
					hexSum := hex.EncodeToString(sum[:])
					sz := len(cb)
					if badSHA {
						hexSum = strings.Repeat("0", 64)
					}
					if badSize {
						sz += 10
					}
					fmt.Fprintf(rw, `{"platforms":{%q:{"checksum":%q,"size":%d}}}`, platform, hexSum, sz)
				case strings.HasSuffix(r.URL.Path, "/claude"):
					_, _ = rw.Write(cb)
				default:
					http.NotFound(rw, r)
				}
			}))
			w.t.Cleanup(srv.Close)
			w.t.Setenv(claudecode.SeamEnv, srv.URL)
			takeReqs := func() []string {
				mu.Lock()
				defer mu.Unlock()
				out := slices.Clone(reqs)
				reqs = nil
				return out
			}
			opts := claudecode.Options{
				Home:        w.updHome,
				Env:         []string{"PATH=" + w.bins.origPath, "HOME=" + w.updHome},
				Stderr:      io.Discard,
				HookCommand: []string{w.bins.exe, claudecode.HookSubcommand},
			}

			var bSHA bytes.Buffer
			w.updBadSHAErr = claudecode.Update(context.Background(), opts, &bSHA)
			_ = takeReqs()

			mu.Lock()
			manifestBadSHA = false
			manifestBadSize = true
			mu.Unlock()
			var bSize bytes.Buffer
			w.updBadSizeErr = claudecode.Update(context.Background(), opts, &bSize)
			_ = takeReqs()
			if ab, err := os.ReadFile(filepath.Join(claudecode.Root(w.updHome), claudecode.ActiveFile)); err == nil {
				w.updActiveAfterBad = strings.TrimSpace(string(ab))
			}

			failVer := bumpPatch(w.updNewer)
			w.updFailVer = failVer
			mu.Lock()
			manifestBadSize = false
			latestBody = failVer + "\n"
			candBytes = makeCand(failVer, "ignore_deny")
			mu.Unlock()

			var b1 bytes.Buffer
			if err := claudecode.Update(context.Background(), opts, &b1); err != nil {
				w.t.Fatalf("failing candidate Update err: %v", err)
			}
			w.updFailOut1 = b1.String()
			w.updFailReqs1 = takeReqs()
			if ab, err := os.ReadFile(filepath.Join(claudecode.Root(w.updHome), claudecode.ActiveFile)); err == nil {
				w.updActiveAfterFail = strings.TrimSpace(string(ab))
			}

			var b2 bytes.Buffer
			if err := claudecode.Update(context.Background(), opts, &b2); err != nil {
				w.t.Fatalf("cached failing Update err: %v", err)
			}
			w.updFailOut2 = b2.String()
			w.updFailReqs2 = takeReqs()

			passVer := bumpPatch(failVer)
			mu.Lock()
			latestBody = passVer + "\n"
			candBytes = makeCand(passVer, "pass")
			mu.Unlock()
			w.updNewer = passVer

			var b3 bytes.Buffer
			if err := claudecode.Update(context.Background(), opts, &b3); err != nil {
				w.t.Fatalf("passing candidate Update err: %v", err)
			}
			w.updPassOut = b3.String()
			_ = takeReqs()

			var b4 bytes.Buffer
			if err := claudecode.Update(context.Background(), opts, &b4); err != nil {
				w.t.Fatalf("current Update err: %v", err)
			}
			w.updCurOut = b4.String()
			w.updCurReqs = takeReqs()

			mu.Lock()
			latestBody = "not-a-version"
			mu.Unlock()
			var b5 bytes.Buffer
			w.updMalErr = claudecode.Update(context.Background(), opts, &b5)

			mu.Lock()
			latestStatus = http.StatusServiceUnavailable
			mu.Unlock()
			var b6 bytes.Buffer
			w.updUnreachErr = claudecode.Update(context.Background(), opts, &b6)
		},
		`manifest size and SHA-256 mismatches fail with environment/claude_code_update_unfinished exit 3 without changing active`: func(w *world) {
			for name, err := range map[string]error{"sha256": w.updBadSHAErr, "size": w.updBadSizeErr} {
				e := wantSysErr(w.t, err, "environment", "claude_code_update_unfinished")
				if e.Exit != 3 {
					w.t.Fatalf("%s exit=%d want 3", name, e.Exit)
				}
			}
			badDir := filepath.Join(claudecode.Root(w.updHome), bumpPatch(claudecode.Version))
			if _, err := os.Stat(badDir); !os.IsNotExist(err) {
				w.t.Fatalf("bad manifest candidate left on disk: %v", err)
			}
			if w.updActiveAfterBad != "" && w.updActiveAfterBad != claudecode.Version {
				w.t.Fatalf("active=%q after manifest mismatch want %q", w.updActiveAfterBad, claudecode.Version)
			}
		},
		`a failing candidate is removed and recorded in harness.json failed without changing active and is not redownloaded`: func(w *world) {
			if w.updActiveAfterFail != "" && w.updActiveAfterFail != claudecode.Version {
				w.t.Fatalf("active=%q after failed hook self-test want %q", w.updActiveAfterFail, claudecode.Version)
			}
			if !strings.Contains(w.updFailOut1, w.updFailVer) || !strings.Contains(w.updFailOut2, w.updFailVer) {
				w.t.Fatalf("fail outputs: %q / %q", w.updFailOut1, w.updFailOut2)
			}
			if !slices.Equal(w.updFailReqs2, []string{"/latest"}) {
				w.t.Fatalf("previously failed version redownloaded: %v", w.updFailReqs2)
			}
			failDir := filepath.Join(claudecode.Root(w.updHome), w.updFailVer)
			if _, err := os.Stat(failDir); !os.IsNotExist(err) {
				w.t.Fatalf("failing candidate folder not removed: %v", err)
			}
			hb, err := os.ReadFile(filepath.Join(claudecode.Root(w.updHome), "harness.json"))
			if err != nil {
				w.t.Fatal(err)
			}
			var rec struct {
				Failed map[string]string `json:"failed"`
			}
			if err := json.Unmarshal(hb, &rec); err != nil || rec.Failed[w.updFailVer] == "" {
				w.t.Fatalf("harness.json failed missing %s: %s", w.updFailVer, string(hb))
			}
		},
		`a passing candidate passes the hook self-test, updates active, and is reported by claudecode.Active while present`: func(w *world) {
			if !strings.Contains(w.updPassOut, w.updNewer) || !strings.Contains(w.updCurOut, w.updNewer) {
				w.t.Fatalf("passOut=%q curOut=%q want %q", w.updPassOut, w.updCurOut, w.updNewer)
			}
			if !slices.Equal(w.updCurReqs, []string{"/latest"}) {
				w.t.Fatalf("current version redownloaded: %v", w.updCurReqs)
			}
			ab, err := os.ReadFile(filepath.Join(claudecode.Root(w.updHome), claudecode.ActiveFile))
			if err != nil || strings.TrimSpace(string(ab)) != w.updNewer {
				w.t.Fatalf("active=%q err=%v want %q", string(ab), err, w.updNewer)
			}
			v, p := claudecode.Active(w.updHome)
			if v != w.updNewer || !strings.Contains(p, w.updNewer) {
				w.t.Fatalf("Active=%q, %q want %q", v, p, w.updNewer)
			}
			if err := os.Chmod(p, 0o600); err != nil {
				w.t.Fatal(err)
			}
			if vPlain, _ := claudecode.Active(w.updHome); vPlain != claudecode.Version {
				w.t.Fatalf("Active with a non-executable file=%q want %q", vPlain, claudecode.Version)
			}
			older := filepath.Join(claudecode.Root(w.updHome), "1.0.0", "claude")
			if err := os.MkdirAll(filepath.Dir(older), 0o700); err != nil {
				w.t.Fatal(err)
			}
			if err := os.WriteFile(older, nil, 0o700); err != nil {
				w.t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(claudecode.Root(w.updHome), claudecode.ActiveFile), []byte("1.0.0\n"), 0o600); err != nil {
				w.t.Fatal(err)
			}
			if vOld, _ := claudecode.Active(w.updHome); vOld != claudecode.Version {
				w.t.Fatalf("Active with an older adopted version=%q want %q", vOld, claudecode.Version)
			}
			if err := os.WriteFile(filepath.Join(claudecode.Root(w.updHome), claudecode.ActiveFile), []byte(w.updNewer+"\n"), 0o600); err != nil {
				w.t.Fatal(err)
			}
			if err := os.Chmod(p, 0o700); err != nil {
				w.t.Fatal(err)
			}
			if vAgain, _ := claudecode.Active(w.updHome); vAgain != w.updNewer {
				w.t.Fatalf("Active after restoring newer executable=%q want %q", vAgain, w.updNewer)
			}
			if err := os.Remove(p); err != nil {
				w.t.Fatal(err)
			}
			vMiss, _ := claudecode.Active(w.updHome)
			if vMiss != claudecode.Version {
				w.t.Fatalf("Active with missing executable=%q want %q", vMiss, claudecode.Version)
			}
		},
		`a malformed or unreachable origin returns environment/claude_code_update_unfinished exit 3`: func(w *world) {
			for name, err := range map[string]error{"malformed": w.updMalErr, "unreachable": w.updUnreachErr} {
				e := wantSysErr(w.t, err, "environment", "claude_code_update_unfinished")
				if e.Exit != 3 {
					w.t.Fatalf("%s exit=%d want 3", name, e.Exit)
				}
			}
		},
		`Start runs with DailyUpdate against an unreachable origin when harness.json is missing, fresh, and older than 24 hours`: func(w *world) {
			home := w.t.TempDir()
			st := w.t.TempDir()
			co := w.t.TempDir()
			installLinkedClaude(w.t, w.bins.claudeMaster, home)
			var deadHits int
			dead := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				deadHits++
				http.Error(rw, "down", http.StatusServiceUnavailable)
			}))
			w.t.Cleanup(dead.Close)
			w.t.Setenv(claudecode.SeamEnv, dead.URL)
			opts := claudecode.Options{
				Home: home, Stderr: io.Discard, DailyUpdate: true,
				Env:         []string{"PATH=" + w.bins.origPath, "HOME=" + home, "SPEC_CLAUDE_STATE=" + st},
				HookCommand: []string{w.bins.exe, claudecode.HookSubcommand},
			}
			start := func(tag string) error {
				s, err := claudecode.New(opts).Start(context.Background(), executor.Task{
					Role: executor.RoleBuild, Root: co, Dir: filepath.Join(w.t.TempDir(), tag), Home: home,
					Schema: json.RawMessage(`{"type":"object"}`),
				}, nil)
				if s != nil {
					_ = s.Close()
				}
				return err
			}
			w.dailyStartErr = start("art1")
			w.dailyHits = []int{deadHits}

			if err := start("art2"); err != nil {
				w.t.Fatalf("fresh DailyUpdate Start failed: %v", err)
			}
			w.dailyHits = append(w.dailyHits, deadHits)

			hPath := filepath.Join(claudecode.Root(home), "harness.json")
			old := time.Now().Add(-25 * time.Hour).UTC().Format(time.RFC3339)
			stale, _ := json.Marshal(map[string]any{"checked_at": old, "last_result": "prior", "failed": map[string]string{}})
			if err := os.WriteFile(hPath, stale, 0o600); err != nil {
				w.t.Fatal(err)
			}
			if err := start("art3"); err != nil {
				w.t.Fatalf("stale DailyUpdate Start failed: %v", err)
			}
			w.dailyHits = append(w.dailyHits, deadHits)
			w.updHome = home
		},
		`Start still succeeds, checks only when missing or older than 24 hours, and records the problem in harness.json`: func(w *world) {
			if w.dailyStartErr != nil {
				w.t.Fatalf("DailyUpdate blocked Start: %v", w.dailyStartErr)
			}
			if !slices.Equal(w.dailyHits, []int{1, 1, 2}) {
				w.t.Fatalf("DailyUpdate hits=%v want [1 1 2]", w.dailyHits)
			}
			hb, err := os.ReadFile(filepath.Join(claudecode.Root(w.updHome), "harness.json"))
			if err != nil {
				w.t.Fatal(err)
			}
			var rec struct {
				CheckedAt  string `json:"checked_at"`
				LastResult string `json:"last_result"`
			}
			if err := json.Unmarshal(hb, &rec); err != nil || rec.CheckedAt == "" || rec.LastResult == "" || rec.LastResult == "prior" {
				w.t.Fatalf("harness.json=%s err=%v", string(hb), err)
			}
		},
		`a fake agy executable scripted for two stream-JSON Review rounds`: func(w *world) {
			w.agyState = w.t.TempDir()
			w.agyHome = w.t.TempDir()
			w.agyCheckout = w.t.TempDir()
			tokenDir := filepath.Join(w.agyHome, ".gemini", "antigravity-cli")
			if err := os.MkdirAll(tokenDir, 0o700); err != nil {
				w.t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(tokenDir, "antigravity-oauth-token"), []byte("x"), 0o600); err != nil {
				w.t.Fatal(err)
			}
			w.t.Setenv("HOME", w.agyHome)
			w.t.Setenv("PATH", w.bins.agyBinDir+":"+w.bins.origPath)
			w.t.Setenv("SPEC_AGY_STATE", w.agyState)
			w.t.Setenv("AGY_CLI_FORCE_FILE_TOKEN_STORAGE", "")
			_ = os.Unsetenv("AGY_CLI_FORCE_FILE_TOKEN_STORAGE")
			r1 := `{"event":"init","init":{"permission_mode":"always-proceed"}}` + "\n" +
				`{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-1","structured_output":{"verdict":"repair"},"usage":{"input_tokens":100,"output_tokens":20,"cache_read_tokens":50,"thinking_tokens":10}}}` + "\n"
			r2 := `{"event":"init","init":{"permission_mode":"always-proceed"}}` + "\n" +
				`{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-1","structured_output":{"verdict":"approve"},"usage":{"input_tokens":140,"output_tokens":35,"cache_read_tokens":75,"thinking_tokens":16}}}` + "\n"
			r3 := `{"event":"init","init":{"permission_mode":"ask"}}` + "\n" +
				`{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-2","structured_output":{"verdict":"approve"}}}` + "\n"
			r4 := `{"event":"init","init":{"permission_mode":"always-proceed"}}` + "\n" +
				`{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-3","structured_output":{"verdict":"approve"}}}` + "\n"
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-1.txt"), []byte(r1), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-2.txt"), []byte(r2), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-3.txt"), []byte(r3), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-4.txt"), []byte(r4), 0o600)
		},
		`Start and two rounds run with a JSON schema`: func(w *world) {
			task := executor.Task{
				Role: executor.RoleReview, Root: w.agyCheckout, Home: w.agyHome, Model: "m", Effort: "low",
				Schema: json.RawMessage(`{"type":"object"}`),
				Brief:  executor.Brief{Stable: "stable-prompt", Dynamic: "dynamic-prompt"},
			}
			s, err := antigravity.New().Start(context.Background(), task, nil)
			if err != nil {
				w.t.Fatal(err)
			}
			w.agyR1, err = s.Round(context.Background(), executor.Input{})
			if err != nil {
				w.t.Fatal(err)
			}
			w.agyR2, err = s.Round(context.Background(), executor.Input{Feedback: "recheck"})
			if err != nil {
				w.t.Fatal(err)
			}
			sBad, err := antigravity.New().Start(context.Background(), task, nil)
			if err != nil {
				w.t.Fatal(err)
			}
			_, w.agyBadInitErr = sBad.Round(context.Background(), executor.Input{})

			w.t.Setenv("AGY_CLI_FORCE_FILE_TOKEN_STORAGE", "0")
			sKeep, err := antigravity.New().Start(context.Background(), task, nil)
			if err != nil {
				w.t.Fatal(err)
			}
			if _, err := sKeep.Round(context.Background(), executor.Input{}); err != nil {
				w.t.Fatal(err)
			}
			eb, _ := os.ReadFile(filepath.Join(w.agyState, "env-4.txt"))
			w.agyPreservedEnv = string(eb)
			sb, _ := os.ReadFile(filepath.Join(w.agyState, "stdin-1.bin"))
			w.agyR1Stdin = string(sb)
			sb2, _ := os.ReadFile(filepath.Join(w.agyState, "stdin-2.bin"))
			w.agyR2Stdin = string(sb2)
		},
		`round 1 passes stream-json flags, --json-schema, and AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 and returns Structured output`: func(w *world) {
			argsB, _ := os.ReadFile(filepath.Join(w.agyState, "args-1.txt"))
			args := strings.Split(strings.TrimSpace(string(argsB)), "\n")
			hasPair := func(k, v string) bool {
				i := slices.Index(args, k)
				return i >= 0 && i+1 < len(args) && args[i+1] == v
			}
			if !hasPair("--input-format", "stream-json") || !hasPair("--output-format", "stream-json") || !slices.Contains(args, "--json-schema") {
				w.t.Fatalf("agy r1 args=%v", args)
			}
			if slices.Contains(args, "--conversation") {
				w.t.Fatalf("agy r1 passed --conversation: %v", args)
			}
			if !strings.Contains(w.agyR1Stdin, "stable-prompt") || !strings.Contains(w.agyR1Stdin, "dynamic-prompt") {
				w.t.Fatalf("stdin missing prompt: %q", w.agyR1Stdin)
			}
			envB, _ := os.ReadFile(filepath.Join(w.agyState, "env-1.txt"))
			if !strings.Contains(string(envB), "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1\n") {
				w.t.Fatal("missing AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1")
			}
			if !strings.Contains(w.agyPreservedEnv, "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=0\n") {
				w.t.Fatal("did not preserve caller AGY_CLI_FORCE_FILE_TOKEN_STORAGE=0")
			}
			if !strings.Contains(string(w.agyR1.Structured), `"repair"`) {
				w.t.Fatalf("r1 structured=%s", string(w.agyR1.Structured))
			}
		},
		`round 2 passes --conversation with the round 1 ID and reports only the usage deltas`: func(w *world) {
			argsB, _ := os.ReadFile(filepath.Join(w.agyState, "args-2.txt"))
			args := strings.Split(strings.TrimSpace(string(argsB)), "\n")
			idx := slices.Index(args, "--conversation")
			if idx < 0 || idx+1 >= len(args) || args[idx+1] != "conv-1" {
				w.t.Fatalf("agy r2 args=%v", args)
			}
			if !strings.Contains(w.agyR2Stdin, "recheck") || strings.Contains(w.agyR2Stdin, "stable-prompt") {
				w.t.Fatalf("agy r2 stdin=%q want feedback recheck", w.agyR2Stdin)
			}
			u := w.agyR2.Usage
			if u.Input == nil || *u.Input != 40 || u.Output == nil || *u.Output != 15 || u.Cached == nil || *u.Cached != 25 || u.Reasoning == nil || *u.Reasoning != 6 {
				w.t.Fatalf("r2 usage deltas=%#v", u)
			}
		},
		`a non-always-proceed init permission_mode fails with executor/protocol`: func(w *world) {
			wantSysErr(w.t, w.agyBadInitErr, "executor", executor.ReasonProtocol)
		},
		`a fake agy executable and a temporary home directory`: func(w *world) {
			w.agyHome = w.t.TempDir()
			w.agyCheckout = w.t.TempDir()
			w.t.Setenv("PATH", w.bins.agyBinDir+":"+w.bins.origPath)
		},
		`Start and Round run for Build and Review with protected paths`: func(w *world) {
			okBuild := `{"event":"init","init":{"permission_mode":"always-proceed"}}` + "\n" +
				`{"event":"result","result":{"status":"SUCCESS","conversation_id":"cb-1","structured_output":{"summary":"ok"}}}` + "\n"
			okRev := `{"event":"init","init":{"permission_mode":"always-proceed"}}` + "\n" +
				`{"event":"result","result":{"status":"SUCCESS","conversation_id":"cr-1","structured_output":{"verdict":"approve"}}}` + "\n"

			w.agyLeanBState = w.t.TempDir()
			_ = os.WriteFile(filepath.Join(w.agyLeanBState, "stdout-1.txt"), []byte(okBuild), 0o600)
			w.t.Setenv("SPEC_AGY_STATE", w.agyLeanBState)
			sb, err := antigravity.New().Start(context.Background(), executor.Task{
				Role: executor.RoleBuild, Root: w.agyCheckout, Home: w.agyHome, Model: "m", Effort: "low",
				Protected: []string{".kogen/project.yaml", "spec/README.md"},
				Schema:    json.RawMessage(`{"type":"object"}`),
				Brief:     executor.Brief{Stable: "s", Dynamic: "d"},
			}, nil)
			if err != nil {
				w.t.Fatal(err)
			}
			w.agyLeanBRes, err = sb.Round(context.Background(), executor.Input{})
			if err != nil {
				w.t.Fatal(err)
			}

			w.agyLeanRState = w.t.TempDir()
			_ = os.WriteFile(filepath.Join(w.agyLeanRState, "stdout-1.txt"), []byte(okRev), 0o600)
			w.t.Setenv("SPEC_AGY_STATE", w.agyLeanRState)
			sr, err := antigravity.New().Start(context.Background(), executor.Task{
				Role: executor.RoleReview, Root: w.agyCheckout, Home: w.agyHome, Model: "m", Effort: "low",
				Protected: []string{".kogen/project.yaml"},
				Schema:    json.RawMessage(`{"type":"object"}`),
				Brief:     executor.Brief{Stable: "s", Dynamic: "d"},
			}, nil)
			if err != nil {
				w.t.Fatal(err)
			}
			w.agyLeanRRes, err = sr.Round(context.Background(), executor.Input{})
			if err != nil {
				w.t.Fatal(err)
			}
		},
		`Start creates kogen-build.md and kogen-review.md under .gemini/config/agents with the 5 fixed tools`: func(w *world) {
			if w.agyLeanBRes.Ending != executor.EndFinish || len(w.agyLeanBRes.Structured) != 0 {
				w.t.Fatalf("build stream result=%#v", w.agyLeanBRes)
			}
			if !strings.Contains(string(w.agyLeanRRes.Structured), `"approve"`) {
				w.t.Fatalf("review stream structured=%s", string(w.agyLeanRRes.Structured))
			}
			for _, name := range []string{"kogen-build.md", "kogen-review.md"} {
				b, err := os.ReadFile(filepath.Join(w.agyHome, ".gemini", "config", "agents", name))
				if err != nil {
					w.t.Fatal(err)
				}
				txt := string(b)
				_, rest, _ := strings.Cut(txt, "\ntools:\n")
				list, _, _ := strings.Cut(rest, "---")
				if list != "  - read_file\n  - edit_file\n  - write_file\n  - run_command\n  - finish\n" {
					w.t.Fatalf("%s tool list:\n%s", name, txt)
				}
			}
		},
		`Round passes --agent, --disable-slash-commands, and --settings denying write_file and edit_file on every protected path`: func(w *world) {
			for _, tc := range []struct {
				state, agentName string
				deny             []string
			}{
				{w.agyLeanBState, "kogen-build", []string{"write_file(.kogen/project.yaml)", "edit_file(.kogen/project.yaml)", "write_file(spec/README.md)", "edit_file(spec/README.md)"}},
				{w.agyLeanRState, "kogen-review", []string{"write_file(.kogen/project.yaml)", "edit_file(.kogen/project.yaml)"}},
			} {
				argsB, _ := os.ReadFile(filepath.Join(tc.state, "args-1.txt"))
				args := strings.Split(strings.TrimSpace(string(argsB)), "\n")
				ai := slices.Index(args, "--agent")
				if ai < 0 || ai+1 >= len(args) || args[ai+1] != tc.agentName || !slices.Contains(args, "--disable-slash-commands") {
					w.t.Fatalf("lean args=%v", args)
				}
				si := slices.Index(args, "--settings")
				if si < 0 || si+1 >= len(args) {
					w.t.Fatalf("missing --settings in %v", args)
				}
				var st struct {
					Permissions struct {
						Deny []string `json:"deny"`
					} `json:"permissions"`
				}
				if err := json.Unmarshal([]byte(args[si+1]), &st); err != nil {
					w.t.Fatal(err)
				}
				for _, want := range tc.deny {
					if !slices.Contains(st.Permissions.Deny, want) {
						w.t.Fatalf("settings deny=%v missing %q", st.Permissions.Deny, want)
					}
				}
			}
		},
		`a fake agy executable supporting Shape rounds and conversations list`: func(w *world) {
			w.agyState = w.t.TempDir()
			w.agyHome = w.t.TempDir()
			w.agyCheckout = w.t.TempDir()
			w.t.Setenv("PATH", w.bins.agyBinDir+":"+w.bins.origPath)
			w.t.Setenv("SPEC_AGY_STATE", w.agyState)
			_ = os.WriteFile(filepath.Join(w.agyState, "version.txt"), []byte("1.2.3\n"), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "conversations.txt"), []byte("conv-shape-1 title\n"), 0o600)
			r1 := `{"event":"init","init":{"permission_mode":"always-proceed"}}` + "\n" +
				`{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-shape-1","structured_output":{"question":"q"},"usage":{"input_tokens":50,"output_tokens":10,"cache_read_tokens":20}}}` + "\n"
			r2 := `{"event":"init","init":{"permission_mode":"always-proceed"}}` + "\n" +
				`{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-shape-1","structured_output":{"proposal":"ok"},"usage":{"input_tokens":85,"output_tokens":25,"cache_read_tokens":30}}}` + "\n"
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-1.txt"), []byte(r1), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-2.txt"), []byte(r2), 0o600)
		},
		`a Shape round produces a QuestionCheckpoint and ResumeQuestion restores it on matching and mismatched inputs`: func(w *world) {
			type checkpointSession interface {
				QuestionCheckpoint() (json.RawMessage, error)
			}
			type questionResumer interface {
				ResumeQuestion(context.Context, executor.Task, executor.Sink, json.RawMessage) (executor.Session, error)
			}
			ex := antigravity.New()
			task := executor.Task{
				Role: executor.RoleShape, Root: w.agyCheckout, Home: w.agyHome, Model: "m", Effort: "low", RunID: "run-1",
				Schema: json.RawMessage(`{"type":"object"}`),
				Brief:  executor.Brief{Stable: "s", Dynamic: "d"},
			}
			s, err := ex.Start(context.Background(), task, nil)
			if err != nil {
				w.t.Fatal(err)
			}
			w.agyQRound1, err = s.Round(context.Background(), executor.Input{})
			if err != nil {
				w.t.Fatal(err)
			}
			raw, err := s.(checkpointSession).QuestionCheckpoint()
			if err != nil {
				w.t.Fatal(err)
			}
			resumer := ex.(questionResumer)
			resumed, err := resumer.ResumeQuestion(context.Background(), task, nil, raw)
			if err != nil {
				w.t.Fatal(err)
			}
			w.agyQResumed, err = resumed.Round(context.Background(), executor.Input{Feedback: "1: answer"})
			if err != nil {
				w.t.Fatal(err)
			}
			mismatches := []func(*executor.Task){
				func(t *executor.Task) { t.Root = w.t.TempDir() },
				func(t *executor.Task) { t.Model = "other-model" },
				func(t *executor.Task) { t.Effort = "high" },
				func(t *executor.Task) { t.RunID = "run-other" },
				func(t *executor.Task) { t.Schema = json.RawMessage(`{"type":"object","required":["x"]}`) },
			}
			w.agyQBadTaskErrs = nil
			for _, mutate := range mismatches {
				bad := task
				mutate(&bad)
				_, err := resumer.ResumeQuestion(context.Background(), bad, nil, raw)
				w.agyQBadTaskErrs = append(w.agyQBadTaskErrs, err)
			}

			_ = os.WriteFile(filepath.Join(w.agyState, "version.txt"), []byte("9.9.9\n"), 0o600)
			_, w.agyQBadVerErr = resumer.ResumeQuestion(context.Background(), task, nil, raw)

			_ = os.WriteFile(filepath.Join(w.agyState, "version.txt"), []byte("1.2.3\n"), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "conversations.txt"), []byte("other-conv title\n"), 0o600)
			_, w.agyQBadConvErr = resumer.ResumeQuestion(context.Background(), task, nil, raw)

			_ = os.WriteFile(filepath.Join(w.agyState, "conversations.txt"), []byte("conv-shape-1-extra title\n"), 0o600)
			_, w.agyQSubstrConvErr = resumer.ResumeQuestion(context.Background(), task, nil, raw)
		},
		`a matching task, version, and conversation ID resumes and reports only new usage deltas on the next round`: func(w *world) {
			if !strings.Contains(string(w.agyQRound1.Structured), `"q"`) || !strings.Contains(string(w.agyQResumed.Structured), `"ok"`) {
				w.t.Fatalf("shape structured=%s / %s", string(w.agyQRound1.Structured), string(w.agyQResumed.Structured))
			}
			u := w.agyQResumed.Usage
			if u.Input == nil || *u.Input != 35 || u.Output == nil || *u.Output != 15 || u.Cached == nil || *u.Cached != 10 {
				w.t.Fatalf("resumed usage=%#v", u)
			}
		},
		`a mismatched task fails with executor/protocol and a missing version or conversation fails with executor/unavailable`: func(w *world) {
			if len(w.agyQBadTaskErrs) != 5 {
				w.t.Fatalf("badTaskErrs len=%d want 5", len(w.agyQBadTaskErrs))
			}
			for _, err := range w.agyQBadTaskErrs {
				wantSysErr(w.t, err, "executor", executor.ReasonProtocol)
			}
			wantSysErr(w.t, w.agyQBadVerErr, "executor", executor.ReasonUnavailable)
			wantSysErr(w.t, w.agyQBadConvErr, "executor", executor.ReasonUnavailable)
			wantSysErr(w.t, w.agyQSubstrConvErr, "executor", executor.ReasonUnavailable)
		},
		`a fake agy executable without a JSON schema`: func(w *world) {
			w.agyState = w.t.TempDir()
			w.agyHome = w.t.TempDir()
			w.agyCheckout = w.t.TempDir()
			w.t.Setenv("PATH", w.bins.agyBinDir+":"+w.bins.origPath)
			w.t.Setenv("SPEC_AGY_STATE", w.agyState)
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-1.txt"), []byte(`{"ok":true,"usage":{"input":10,"cached":2,"output":5}}`+"\n"), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-2.txt"), []byte(`{"ending":"no_call"}`+"\n"), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-3.txt"), []byte(`not-json`+"\n"), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-4.txt"), []byte(`[1,2]`+"\n"), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-5.txt"), []byte(`{"usage":{"input":-5,"cached":0,"output":1}}`+"\n"), 0o600)
		},
		`Round runs against valid object, no_call, invalid JSON, array JSON, and negative usage outputs`: func(w *world) {
			task := executor.Task{Role: executor.RoleBuild, Root: w.agyCheckout, Home: w.agyHome, Model: "m", Effort: "low"}
			s, err := antigravity.New().Start(context.Background(), task, nil)
			if err != nil {
				w.t.Fatal(err)
			}
			w.agyNSFinish, err = s.Round(context.Background(), executor.Input{})
			if err != nil {
				w.t.Fatal(err)
			}
			w.agyNSNoCall, err = s.Round(context.Background(), executor.Input{})
			if err != nil {
				w.t.Fatal(err)
			}
			for i := 0; i < 3; i++ {
				_, e := s.Round(context.Background(), executor.Input{})
				w.agyNSErrs = append(w.agyNSErrs, e)
			}
		},
		`Round passes non-stream JSON flags with --disable-slash-commands and valid object and no_call return EndFinish and EndNoCall`: func(w *world) {
			argsB, err := os.ReadFile(filepath.Join(w.agyState, "args-1.txt"))
			if err != nil {
				w.t.Fatal(err)
			}
			args := strings.Split(strings.TrimSpace(string(argsB)), "\n")
			oi := slices.Index(args, "--output-format")
			if oi < 0 || oi+1 >= len(args) || args[oi+1] != "json" {
				w.t.Fatalf("non-stream args missing --output-format json: %v", args)
			}
			if !slices.Contains(args, "--disable-slash-commands") || slices.Contains(args, "--input-format") || slices.Contains(args, "--json-schema") {
				w.t.Fatalf("non-stream args=%v", args)
			}
			hasP := slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "-p=") })
			if !hasP {
				w.t.Fatalf("non-stream args missing -p=...: %v", args)
			}
			if w.agyNSFinish.Ending != executor.EndFinish || w.agyNSNoCall.Ending != executor.EndNoCall {
				w.t.Fatalf("endings=%q / %q", w.agyNSFinish.Ending, w.agyNSNoCall.Ending)
			}
		},
		`invalid JSON, non-object JSON, and negative usage fail with executor/protocol`: func(w *world) {
			if len(w.agyNSErrs) != 3 {
				w.t.Fatalf("len=%d", len(w.agyNSErrs))
			}
			for _, e := range w.agyNSErrs {
				wantSysErr(w.t, e, "executor", executor.ReasonProtocol)
			}
		},
		`a fake agy executable for slow, failing, and missing-binary cases`: func(w *world) {
			w.agyState = w.t.TempDir()
			w.agyHome = w.t.TempDir()
			w.agyCheckout = w.t.TempDir()
			w.t.Setenv("SPEC_AGY_STATE", w.agyState)
			_ = os.WriteFile(filepath.Join(w.agyState, "sleep-1.txt"), []byte("5000\n"), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "sleep-2.txt"), []byte("2000\n"), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "stderr-3.txt"), []byte("failed with api_key=agysecret999\n"), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "exit-3.txt"), []byte("1\n"), 0o600)
		},
		`Round runs under cancelled context, expired deadline, missing agy on PATH, and nonzero exit with secret stderr`: func(w *world) {
			w.t.Setenv("PATH", w.bins.agyBinDir+":"+w.bins.origPath)
			task := executor.Task{Role: executor.RoleBuild, Root: w.agyCheckout, Home: w.agyHome, Model: "m", Effort: "low"}
			s, _ := antigravity.New().Start(context.Background(), task, nil)

			cctx, cancel := context.WithCancel(context.Background())
			started1 := filepath.Join(w.agyState, "started-1.txt")
			go func() {
				for i := 0; i < 400; i++ {
					if _, err := os.Stat(started1); err == nil {
						break
					}
					time.Sleep(5 * time.Millisecond)
				}
				cancel()
			}()
			t0 := time.Now()
			_, w.agyCancelErr = s.Round(cctx, executor.Input{})
			w.agyCancelDur = time.Since(t0)
			_, survErr := os.Stat(filepath.Join(w.agyState, "after-sleep-1.txt"))
			w.agyCancelSurvived = survErr == nil

			dctx, dcancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
			defer dcancel()
			_, w.agyDeadlineErr = s.Round(dctx, executor.Input{})

			_, w.agyExitErr = s.Round(context.Background(), executor.Input{})

			w.t.Setenv("PATH", w.t.TempDir())
			sMiss, _ := antigravity.New().Start(context.Background(), task, nil)
			_, w.agyMissingErr = sMiss.Round(context.Background(), executor.Input{})
		},
		`cancellation returns executor/interrupted, deadline returns executor/deadline, and missing agy returns executor/unavailable`: func(w *world) {
			wantSysErr(w.t, w.agyCancelErr, "executor", executor.ReasonInterrupted)
			if w.agyCancelSurvived || w.agyCancelDur >= 3*time.Second {
				w.t.Fatalf("cancelled agy was not killed promptly: survived=%v dur=%v", w.agyCancelSurvived, w.agyCancelDur)
			}
			wantSysErr(w.t, w.agyDeadlineErr, "executor", executor.ReasonDeadline)
			wantSysErr(w.t, w.agyMissingErr, "executor", executor.ReasonUnavailable)
		},
		`nonzero exit returns executor/failed with redacted stderr cause`: func(w *world) {
			e := wantSysErr(w.t, w.agyExitErr, "executor", executor.ReasonFailed)
			if strings.Contains(e.Detail, "agysecret999") || !strings.Contains(e.Detail, "[redacted]") {
				w.t.Fatalf("detail=%q", e.Detail)
			}
		},
		`a fake agy executable for stream-JSON protocol validation`: func(w *world) {
			w.agyState = w.t.TempDir()
			w.agyHome = w.t.TempDir()
			w.agyCheckout = w.t.TempDir()
			w.t.Setenv("PATH", w.bins.agyBinDir+":"+w.bins.origPath)
			w.t.Setenv("SPEC_AGY_STATE", w.agyState)
			mk := func(cid string) []byte {
				return []byte(`{"event":"init","init":{"permission_mode":"always-proceed"}}` + "\n" +
					fmt.Sprintf(`{"event":"result","result":{"status":"SUCCESS","conversation_id":%q,"structured_output":{"summary":"ok"}}}`, cid) + "\n")
			}
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-1.txt"), mk("-bad"), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-2.txt"), mk("bad id"), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-3.txt"), mk("good-1"), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-4.txt"), mk("changed-2"), 0o600)
			_ = os.WriteFile(filepath.Join(w.agyState, "stdout-5.txt"), mk("should-not-run"), 0o600)
		},
		`Round receives a dash-prefixed conversation ID, a whitespace ID, a changed ID on round 2, or an oversized prompt`: func(w *world) {
			task := executor.Task{
				Role: executor.RoleBuild, Root: w.agyCheckout, Home: w.agyHome, Model: "m", Effort: "low",
				Schema: json.RawMessage(`{"type":"object"}`),
			}
			s1, _ := antigravity.New().Start(context.Background(), task, nil)
			_, e1 := s1.Round(context.Background(), executor.Input{})
			s2, _ := antigravity.New().Start(context.Background(), task, nil)
			_, e2 := s2.Round(context.Background(), executor.Input{})
			s3, _ := antigravity.New().Start(context.Background(), task, nil)
			if _, err := s3.Round(context.Background(), executor.Input{}); err != nil {
				w.t.Fatal(err)
			}
			_, e3 := s3.Round(context.Background(), executor.Input{Feedback: "next"})

			bigTask := task
			bigTask.Brief.Stable = strings.Repeat("a", (16<<20)+1024)
			s4, _ := antigravity.New().Start(context.Background(), bigTask, nil)
			_, e4 := s4.Round(context.Background(), executor.Input{})
			if cb, err := os.ReadFile(filepath.Join(w.agyState, "calls")); err != nil || strings.TrimSpace(string(cb)) != "4" {
				w.t.Fatalf("oversized prompt launched agy: calls=%q err=%v", strings.TrimSpace(string(cb)), err)
			}
			w.agyProtoErrs = []error{e1, e2, e3, e4}
		},
		`every one of those protocol violations fails with executor/protocol`: func(w *world) {
			if len(w.agyProtoErrs) != 4 {
				w.t.Fatalf("len=%d", len(w.agyProtoErrs))
			}
			for i, e := range w.agyProtoErrs {
				wantSysErr(w.t, e, "executor", executor.ReasonProtocol)
				_ = i
			}
		},
	}
}

func TestLivingSpec(t *testing.T) {
	scenarios, err := parseFeatures("features")
	if err != nil {
		t.Fatal(err)
	}
	blackhole := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected download origin request: %s", r.URL.Path)
		http.Error(rw, "offline", http.StatusServiceUnavailable)
	}))
	t.Cleanup(blackhole.Close)
	t.Setenv(claudecode.SeamEnv, blackhole.URL)
	t.Setenv("HOME", t.TempDir())
	bins := prepareSharedBinaries(t)
	bindings := buildSteps()
	used := map[string]bool{}
	for _, sc := range scenarios {
		sc := sc
		t.Run(sc.file+"/"+sc.name, func(t *testing.T) {
			w := &world{t: t, bins: bins}
			for _, st := range sc.steps {
				fn, ok := bindings[st.text]
				if !ok {
					t.Fatalf("%s:%d: unbound step %q", sc.file, st.line, st.text)
				}
				used[st.text] = true
				fn(w)
			}
		})
	}
	for text := range bindings {
		if !used[text] {
			t.Errorf("unused step binding: %q", text)
		}
	}
}
