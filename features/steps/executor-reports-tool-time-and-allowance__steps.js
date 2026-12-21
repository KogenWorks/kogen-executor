'use strict';
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const cp = require('node:child_process');
const assert = require('node:assert/strict');

const P = 'executor-reports-tool-time-and-allowance: ';

const source = String.raw`package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
)

type Fixture struct {
	BashDelayMS     int            "json:\"bash_delay_ms\""
	RejectedEdit    bool           "json:\"rejected_edit\""
	UnansweredWrite bool           "json:\"unanswered_write\""
	RateLimitInfo   map[string]any "json:\"rate_limit_info\""
	Usage           map[string]any "json:\"usage\""
	FailResult      bool           "json:\"fail_result\""
}

func must(e error) {
	if e != nil {
		panic(e)
	}
}

func emit(v any) {
	b, e := json.Marshal(v)
	must(e)
	fmt.Println(string(b))
}

func flag(a []string, k string) string {
	for i, s := range a {
		if s == k && i+1 < len(a) {
			return a[i+1]
		}
	}
	return ""
}

func installStandIn(home, exe string) {
	p := claudecode.RuntimePath(home)
	must(os.MkdirAll(filepath.Dir(p), 0o700))
	script := "#!/bin/sh\nexec '" + strings.ReplaceAll(exe, "'", "'\\''") + "' \"$@\"\nexit\n"
	must(os.WriteFile(p, []byte(script), 0o755))
	if size, ok := claudecode.RuntimeSize(); ok {
		must(os.Truncate(p, size))
	}
}

func main() {
	a := os.Args[1:]
	if len(a) > 0 && a[0] == "hook" {
		os.Exit(claudecode.RunHook(a[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	if len(a) > 0 && a[0] == "--version" {
		fmt.Println(claudecode.Version + " (Claude Code)")
		return
	}
	if len(a) > 0 && a[0] == "auth" {
		fmt.Println("{\"loggedIn\":true,\"authMethod\":\"claude.ai\",\"apiProvider\":\"firstParty\"}")
		return
	}
	if len(a) > 0 && a[0] == "-p" {
		os.Exit(fake(a))
	}
	if len(a) != 1 {
		panic("expected fixture path")
	}
	tmp, e := os.MkdirTemp("", "tool-time-round-")
	must(e)
	defer os.RemoveAll(tmp)
	root, home := filepath.Join(tmp, "checkout"), filepath.Join(tmp, "home")
	must(os.MkdirAll(root, 0o700))
	exe, e := os.Executable()
	must(e)
	installStandIn(home, exe)
	adapter := claudecode.New(claudecode.Options{
		Home:        home,
		HookCommand: []string{exe, "hook"},
		Env:         append(os.Environ(), "TOOL_TIME_FIXTURE="+a[0]),
	})
	var mu sync.Mutex
	events := []map[string]any{}
	s, e := adapter.Start(context.Background(), executor.Task{
		Role:      executor.RoleBuild,
		Root:      root,
		Home:      home,
		Dir:       filepath.Join(tmp, "artifacts"),
		Model:     "claude-sonnet-5-5",
		Effort:    "high",
		RunID:     "tool-time-allowance",
		MaxRounds: 1,
		Schema:    []byte("{\"type\":\"object\"}"),
		Brief:     executor.Brief{Stable: "synthetic tool time and allowance"},
	}, func(v map[string]any) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, v)
	})
	must(e)
	defer s.Close()
	_, err := s.Round(context.Background(), executor.Input{})
	errText := ""
	if err != nil {
		errText = err.Error()
	}
	mu.Lock()
	defer mu.Unlock()
	emit(map[string]any{"error": errText, "events": events})
}

func fake(a []string) int {
	var prompt bytes.Buffer
	_, e := prompt.ReadFrom(os.Stdin)
	must(e)
	var f Fixture
	b, e := os.ReadFile(os.Getenv("TOOL_TIME_FIXTURE"))
	must(e)
	must(json.Unmarshal(b, &f))
	sid := flag(a, "--session-id")
	cwd, e := os.Getwd()
	must(e)
	cwd, e = filepath.EvalSymlinks(cwd)
	must(e)
	emit(map[string]any{
		"type": "system", "subtype": "init", "cwd": cwd, "session_id": sid,
		"mcp_servers": []any{}, "model": "claude-sonnet-5-5",
		"permissionMode": "bypassPermissions", "apiKeySource": "none",
		"claude_code_version": "fixture",
	})
	if f.BashDelayMS > 0 {
		emit(map[string]any{
			"type": "assistant", "session_id": sid,
			"message": map[string]any{
				"role": "assistant",
				"content": []any{map[string]any{
					"type": "tool_use", "id": "call_bash", "name": "Bash",
					"input": map[string]any{"command": "echo ok"},
				}},
			},
		})
		time.Sleep(time.Duration(f.BashDelayMS) * time.Millisecond)
		emit(map[string]any{
			"type": "user", "session_id": sid,
			"message": map[string]any{
				"role": "user",
				"content": []any{map[string]any{
					"type": "tool_result", "tool_use_id": "call_bash",
					"content": "ok\n", "is_error": false,
				}},
			},
		})
	}
	if f.RejectedEdit {
		target := filepath.Join(cwd, "unchanged.txt")
		emit(map[string]any{
			"type": "assistant", "session_id": sid,
			"message": map[string]any{
				"role": "assistant",
				"content": []any{map[string]any{
					"type": "tool_use", "id": "call_reject", "name": "Edit",
					"input": map[string]any{"file_path": target},
				}},
			},
		})
		emit(map[string]any{
			"type": "user", "session_id": sid,
			"message": map[string]any{
				"role": "user",
				"content": []any{map[string]any{
					"type": "tool_result", "tool_use_id": "call_reject",
					"content": "rejected before hook", "is_error": true,
				}},
			},
		})
	}
	if f.UnansweredWrite {
		target := filepath.Join(cwd, "unanswered.txt")
		input := map[string]any{"file_path": target, "content": "x"}
		emit(map[string]any{
			"type": "assistant", "session_id": sid,
			"message": map[string]any{
				"role": "assistant",
				"content": []any{map[string]any{
					"type": "tool_use", "id": "call_unanswered", "name": "Write",
					"input": input,
				}},
			},
		})
		var settings struct {
			Hooks map[string][]struct {
				Hooks []struct {
					Command string   "json:\"command\""
					Args    []string "json:\"args\""
				} "json:\"hooks\""
			} "json:\"hooks\""
		}
		sb, e := os.ReadFile(flag(a, "--settings"))
		must(e)
		must(json.Unmarshal(sb, &settings))
		h := settings.Hooks["PreToolUse"][0].Hooks[0]
		in, e := json.Marshal(map[string]any{
			"session_id": sid, "cwd": cwd, "hook_event_name": "PreToolUse",
			"permission_mode": "bypassPermissions", "tool_name": "Write",
			"tool_input": input, "tool_use_id": "call_unanswered",
		})
		must(e)
		cmd := exec.Command(h.Command, h.Args...)
		cmd.Stdin = bytes.NewReader(in)
		out, e := cmd.Output()
		must(e)
		if len(bytes.TrimSpace(out)) != 0 {
			panic("expected silent allow hook, got: " + string(out))
		}
	}
	if f.RateLimitInfo != nil {
		emit(map[string]any{"type": "rate_limit_event", "rate_limit_info": f.RateLimitInfo})
	}
	if f.FailResult {
		emit(map[string]any{
			"type": "result", "subtype": "error_during_execution", "is_error": true,
			"num_turns": 1, "session_id": sid, "terminal_reason": "model_error",
			"errors": []any{"boom"}, "permission_denials": []any{},
		})
		return 1
	}
	res := map[string]any{
		"type": "result", "subtype": "success", "is_error": false,
		"num_turns": 2, "session_id": sid, "result": "done",
		"terminal_reason": "completed", "permission_denials": []any{},
	}
	if f.Usage != nil {
		res["usage"] = f.Usage
	}
	emit(res)
	return 0
}
`;

let dir, bin;
function run(fixture) {
  if (!bin) {
    dir = fs.mkdtempSync(path.join(os.tmpdir(), 'tool-time-driver-'));
    process.on('exit', () => fs.rmSync(dir, { recursive: true, force: true }));
    const src = path.join(dir, 'main.go');
    bin = path.join(dir, 'driver');
    fs.writeFileSync(src, source);
    const r = cp.spawnSync('go', ['build', '-o', bin, src], { encoding: 'utf8', timeout: 180000 });
    assert.equal(r.status, 0, `build driver: ${r.error || ''}${r.stdout}${r.stderr}`);
  }
  const input = path.join(dir, 'fixture.json');
  fs.writeFileSync(input, JSON.stringify(fixture));
  const r = cp.spawnSync(bin, [input], { encoding: 'utf8', timeout: 60000, maxBuffer: 8 << 20 });
  assert.equal(r.status, 0, `run driver: ${r.error || ''}${r.stdout}${r.stderr}`);
  return JSON.parse(r.stdout);
}

function verifyBashElapsed(res, expectedMS) {
  assert.equal(res.error, '', `round must succeed: ${res.error}`);
  const tools = res.events.filter(e => e.event === 'executor_tool' && e.tool_use_id === 'call_bash');
  assert.equal(tools.length, 1, 'exactly one Bash executor_tool event');
  const e = tools[0];
  assert.equal(e.name, 'Bash', 'tool name');
  assert.ok(Object.hasOwn(e, 'elapsed_ms'), 'executor_tool must include elapsed_ms');
  assert.equal(typeof e.elapsed_ms, 'number', `elapsed_ms must be a number, got ${typeof e.elapsed_ms}`);
  assert.ok(Number.isInteger(e.elapsed_ms), `elapsed_ms must be whole milliseconds, got ${e.elapsed_ms}`);
  assert.ok(
    e.elapsed_ms >= expectedMS - 100 && e.elapsed_ms <= expectedMS + 3500,
    `elapsed_ms ${e.elapsed_ms} outside expected window around ${expectedMS}`
  );
}

function verifyNullElapsed(res) {
  assert.equal(res.error, '', `round must succeed: ${res.error}`);
  const rejected = res.events.filter(e => e.event === 'executor_tool' && e.tool_use_id === 'call_reject');
  assert.equal(rejected.length, 1, 'exactly one rejected_before_hook executor_tool event');
  assert.equal(rejected[0].rejected_before_hook, true, 'rejected_before_hook preserved');
  assert.ok(Object.hasOwn(rejected[0], 'elapsed_ms'), 'rejected_before_hook event must include elapsed_ms');
  assert.strictEqual(rejected[0].elapsed_ms, null, 'rejected_before_hook elapsed_ms must be null');

  const unanswered = res.events.filter(e => e.event === 'executor_tool' && e.tool_use_id === 'call_unanswered');
  assert.equal(unanswered.length, 1, 'exactly one unanswered executor_tool event');
  assert.equal(unanswered[0].unanswered, true, 'unanswered preserved');
  assert.ok(Object.hasOwn(unanswered[0], 'elapsed_ms'), 'unanswered event must include elapsed_ms');
  assert.strictEqual(unanswered[0].elapsed_ms, null, 'unanswered elapsed_ms must be null');
}

function verifyEndedUtilization(res, expectedUtil, expectedUsage) {
  assert.equal(res.error, '', `round must succeed: ${res.error}`);
  const ended = res.events.filter(e => e.event === 'executor_round_ended');
  assert.equal(ended.length, 1, 'exactly one executor_round_ended event');
  const ev = ended[0];
  assert.ok(ev.rate_limit_info && typeof ev.rate_limit_info === 'object', 'rate_limit_info present');
  assert.equal(ev.rate_limit_info.status, 'allowed', 'rate_limit_info.status preserved');
  assert.equal(ev.rate_limit_info.resetsAt, 1800000000, 'rate_limit_info.resetsAt preserved');
  assert.ok(Object.hasOwn(ev.rate_limit_info, 'utilization'), 'rate_limit_info.utilization present');
  assert.strictEqual(ev.rate_limit_info.utilization, expectedUtil, 'rate_limit_info.utilization');
  if (expectedUsage) {
    assert.ok(ev.usage && typeof ev.usage === 'object', 'usage present');
    for (const [k, v] of Object.entries(expectedUsage)) {
      assert.strictEqual(ev.usage[k], v, `usage.${k}`);
    }
  }
}

function verifyFailedUtilization(res, expectedUtil) {
  assert.notEqual(res.error, '', 'round must fail');
  const failed = res.events.filter(e => e.event === 'executor_round_failed');
  assert.equal(failed.length, 1, 'exactly one executor_round_failed event');
  const ev = failed[0];
  assert.ok(ev.rate_limit_info && typeof ev.rate_limit_info === 'object', 'rate_limit_info present');
  assert.equal(ev.rate_limit_info.status, 'rejected', 'rate_limit_info.status preserved');
  assert.ok(Object.hasOwn(ev.rate_limit_info, 'utilization'), 'rate_limit_info.utilization present');
  assert.strictEqual(ev.rate_limit_info.utilization, expectedUtil, 'rate_limit_info.utilization');
}

function verifyUtilizationOmitted(cases) {
  assert.ok(cases.length > 0, 'at least one omitted-utilization case');
  for (const { label, res } of cases) {
    assert.equal(res.error, '', `${label}: round must succeed: ${res.error}`);
    const ended = res.events.filter(e => e.event === 'executor_round_ended');
    assert.equal(ended.length, 1, `${label}: exactly one executor_round_ended event`);
    const info = ended[0].rate_limit_info;
    assert.ok(info && typeof info === 'object', `${label}: rate_limit_info present`);
    assert.equal(info.status, 'allowed', `${label}: status preserved`);
    assert.equal(info.resetsAt, 1800000000, `${label}: resetsAt preserved`);
    assert.ok(!Object.hasOwn(info, 'utilization'), `${label}: utilization must be absent, got ${JSON.stringify(info)}`);
  }
}

function controls(bad) {
  const base = run({
    bash_delay_ms: 10,
    rate_limit_info: { status: 'allowed', resetsAt: 1800000000 },
    usage: { input_tokens: 100, cache_read_input_tokens: 20, cache_creation_input_tokens: 30, output_tokens: 40 },
  });
  assert.equal(base.error, '', 'baseline fixture succeeds');

  const goodBash = structuredClone(base);
  goodBash.events.find(e => e.event === 'executor_tool' && e.tool_use_id === 'call_bash').elapsed_ms = 1500;
  verifyBashElapsed(goodBash, 1500);

  const goodNull = {
    error: '',
    events: [
      { event: 'executor_tool', tool_use_id: 'call_reject', name: 'Edit', rejected_before_hook: true, elapsed_ms: null },
      { event: 'executor_tool', tool_use_id: 'call_unanswered', name: 'Write', unanswered: true, elapsed_ms: null },
    ],
  };
  verifyNullElapsed(goodNull);

  const goodUtil = structuredClone(base);
  goodUtil.events.find(e => e.event === 'executor_round_ended').rate_limit_info.utilization = 0.38;
  const expectedUsage = { cache_write: 30, input: 150, output: 40, cached: 20 };
  verifyEndedUtilization(goodUtil, 0.38, expectedUsage);

  const goodFail = {
    error: 'executor/failed: boom',
    events: [{ event: 'executor_round_failed', rate_limit_info: { status: 'rejected', resetsAt: 1800000000, utilization: 1 } }],
  };
  verifyFailedUtilization(goodFail, 1);

  const goodOmitted = [{ label: 'absent', res: structuredClone(base) }];
  delete goodOmitted[0].res.events.find(e => e.event === 'executor_round_ended').rate_limit_info.utilization;
  verifyUtilizationOmitted(goodOmitted);

  if (!bad) {
    console.log('observer good');
    return;
  }

  for (const mutate of [
    x => { delete x.events.find(e => e.event === 'executor_tool').elapsed_ms; },
    x => { x.events.find(e => e.event === 'executor_tool').elapsed_ms = 0; },
    x => { x.events.find(e => e.event === 'executor_tool').elapsed_ms = 1500.5; },
    x => { x.events.find(e => e.event === 'executor_tool').elapsed_ms = null; },
  ]) {
    const copy = structuredClone(goodBash);
    mutate(copy);
    assert.throws(() => verifyBashElapsed(copy, 1500));
  }
  for (const mutate of [
    x => { x.events[0].elapsed_ms = 0; },
    x => { delete x.events[0].elapsed_ms; },
    x => { x.events[1].elapsed_ms = 0; },
    x => { delete x.events[1].unanswered; },
  ]) {
    const copy = structuredClone(goodNull);
    mutate(copy);
    assert.throws(() => verifyNullElapsed(copy));
  }
  for (const mutate of [
    x => { delete x.events.find(e => e.event === 'executor_round_ended').rate_limit_info.utilization; },
    x => { x.events.find(e => e.event === 'executor_round_ended').rate_limit_info.utilization = 0.5; },
    x => { x.events.find(e => e.event === 'executor_round_ended').usage.cache_write = 0; },
  ]) {
    const copy = structuredClone(goodUtil);
    mutate(copy);
    assert.throws(() => verifyEndedUtilization(copy, 0.38, expectedUsage));
  }
  for (const mutate of [
    x => { delete x.events[0].rate_limit_info.utilization; },
    x => { x.events[0].rate_limit_info.utilization = 0.5; },
  ]) {
    const copy = structuredClone(goodFail);
    mutate(copy);
    assert.throws(() => verifyFailedUtilization(copy, 1));
  }
  const badOmitted = structuredClone(goodOmitted);
  badOmitted[0].res.events.find(e => e.event === 'executor_round_ended').rate_limit_info.utilization = 1.5;
  assert.throws(() => verifyUtilizationOmitted(badOmitted));

  console.log('observer rejected all bad controls');
  process.exitCode = 1;
}

if (require.main === module) {
  controls(process.argv[2] === 'bad');
} else {
  const { When, Then } = require('@cucumber/cucumber');

  When(P + 'a scripted round runs a Bash call answered after {int} ms', { timeout: 120000 }, function (ms) {
    this.bashDelayMS = ms;
    this.roundResult = run({ bash_delay_ms: ms });
  });

  Then(P + 'the Bash tool event reports elapsed_ms around {int}', function (ms) {
    verifyBashElapsed(this.roundResult, ms);
  });

  When(P + 'a scripted round has a rejected-before-hook Edit call and an unanswered Write call', { timeout: 120000 }, function () {
    this.roundResult = run({ rejected_edit: true, unanswered_write: true });
  });

  Then(P + 'the rejected-before-hook and unanswered tool events report null elapsed_ms', function () {
    verifyNullElapsed(this.roundResult);
  });

  When(P + 'a scripted round receives rate-limit utilization {float} and completes with usage', { timeout: 120000 }, function (util) {
    this.roundResult = run({
      rate_limit_info: { status: 'allowed', resetsAt: 1800000000, utilization: util },
      usage: { input_tokens: 100, cache_read_input_tokens: 20, cache_creation_input_tokens: 30, output_tokens: 40 },
    });
  });

  Then(P + 'executor_round_ended reports utilization {float} and unchanged usage', function (util) {
    verifyEndedUtilization(this.roundResult, util, { cache_write: 30, input: 150, output: 40, cached: 20 });
  });

  When(P + 'a scripted round receives rate-limit utilization {float} and fails', { timeout: 120000 }, function (util) {
    this.roundResult = run({
      rate_limit_info: { status: 'rejected', resetsAt: 1800000000, utilization: util },
      fail_result: true,
    });
  });

  Then(P + 'executor_round_failed reports utilization {float}', function (util) {
    verifyFailedUtilization(this.roundResult, util);
  });

  When(P + 'scripted rounds receive rate-limit lines with absent or invalid utilization:', { timeout: 120000 }, function (doc) {
    const specs = JSON.parse(doc);
    this.omittedCases = specs.map(({ label, rate_limit_info }) => ({
      label,
      res: run({ rate_limit_info }),
    }));
  });

  Then(P + 'executor_round_ended omits utilization from rate_limit_info', function () {
    verifyUtilizationOmitted(this.omittedCases);
  });

  When(P + 'a scripted round receives rate-limit utilization 0 and completes', { timeout: 120000 }, function () {
    this.roundResult = run({
      rate_limit_info: { status: 'allowed', resetsAt: 1800000000, utilization: 0 },
    });
  });

  Then(P + 'executor_round_ended reports utilization 0', function () {
    verifyEndedUtilization(this.roundResult, 0, null);
  });
}
