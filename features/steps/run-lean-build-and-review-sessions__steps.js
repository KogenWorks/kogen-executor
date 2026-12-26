const assert = require('assert');
const { execFileSync } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { Given, When, Then, AfterAll } = require('@cucumber/cucumber');

let driverDir = null;
let driverBin = null;

function ensureDriver() {
  if (driverBin && fs.existsSync(driverBin)) {
    return driverBin;
  }
  driverDir = fs.mkdtempSync(path.join(os.tmpdir(), 'kogen-lean-driver-'));
  driverBin = path.join(driverDir, 'driver');
  execFileSync('go', ['build', '-o', driverBin, './features/steps/run-lean-build-and-review-sessions__driver'], {
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  return driverBin;
}

AfterAll(function () {
  if (driverDir) {
    fs.rmSync(driverDir, { recursive: true, force: true });
    driverDir = null;
    driverBin = null;
  }
});

function runDriver(args) {
  const bin = ensureDriver();
  try {
    const stdout = execFileSync(bin, args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
    return { exitCode: 0, data: JSON.parse(stdout.trim()), raw: stdout };
  } catch (err) {
    const stdout = (err.stdout || '').toString().trim();
    let data = null;
    try {
      data = stdout ? JSON.parse(stdout) : null;
    } catch (_) {
      data = null;
    }
    return { exitCode: err.status || 1, data, raw: stdout, stderr: (err.stderr || '').toString() };
  }
}

function flagValue(args, flag) {
  for (let i = 0; i < args.length - 1; i++) {
    if (args[i] === flag) return args[i + 1];
  }
  return null;
}

function hasFlag(args, flag) {
  return args.includes(flag);
}

function envMatches(env, name) {
  const prefix = name + '=';
  return env.filter((kv) => kv.startsWith(prefix));
}

function decodeAgyPrompt(stdin) {
  const obj = JSON.parse(stdin.trim());
  return obj.message.content;
}

Given('run-lean-build-and-review-sessions: a fake Claude Code runtime is ready', function () {
  this.leanState = {};
});

Given('run-lean-build-and-review-sessions: fake Claude Code and Antigravity runtimes are ready', function () {
  this.leanState = {};
});

Given('run-lean-build-and-review-sessions: a fake Antigravity runtime is ready', function () {
  this.leanState = {};
});

When('run-lean-build-and-review-sessions: a lean Claude Code session runs two rounds for role {string}', function (role) {
  this.leanState.ccLean = runDriver(['-mode=claudecode-lean', '-role=' + role]);
});

When('run-lean-build-and-review-sessions: non-lean sessions run for Claude Code and Antigravity', function () {
  this.leanState.ccPlain = runDriver(['-mode=claudecode-plain', '-role=build']);
  this.leanState.agyPlain = runDriver(['-mode=antigravity-plain']);
});

When('run-lean-build-and-review-sessions: lean Antigravity sessions run for roles {string} and {string} with protected path {string}', function (_r1, _r2, protectedPath) {
  this.leanState.agyLean = runDriver(['-mode=antigravity-lean', '-protected=' + protectedPath]);
});

When('run-lean-build-and-review-sessions: an Antigravity session streams read, edit, write, and command tool calls', function () {
  this.leanState.agyTools = runDriver(['-mode=antigravity-tools']);
});

Then('run-lean-build-and-review-sessions: every Claude Code round passes {string} with the role constraints and no {string}', function (wantFlag, forbiddenFlag) {
  const res = this.leanState.ccLean;
  assert.strictEqual(res.exitCode, 0, 'driver failed: ' + (res.data ? res.data.error : res.stderr || res.raw));
  assert.strictEqual(res.data.rounds.length, 2, 'expected 2 rounds');
  for (let i = 0; i < res.data.rounds.length; i++) {
    const args = res.data.rounds[i].args;
    assert.strictEqual(hasFlag(args, forbiddenFlag), false, `round ${i + 1} unexpectedly passed ${forbiddenFlag}`);
    assert.strictEqual(flagValue(args, wantFlag), res.data.constraints, `round ${i + 1} ${wantFlag} did not match role constraints`);
  }
});

Then('run-lean-build-and-review-sessions: every Claude Code round passes {string} {string} and {string}', function (toolsFlag, toolsValue, slashFlag) {
  const res = this.leanState.ccLean;
  assert.strictEqual(res.exitCode, 0, 'driver failed: ' + (res.data ? res.data.error : res.stderr || res.raw));
  for (let i = 0; i < res.data.rounds.length; i++) {
    const args = res.data.rounds[i].args;
    assert.strictEqual(flagValue(args, toolsFlag), toolsValue, `round ${i + 1} ${toolsFlag} mismatch`);
    assert.strictEqual(hasFlag(args, slashFlag), true, `round ${i + 1} missing ${slashFlag}`);
  }
});

Then('run-lean-build-and-review-sessions: the Claude Code child environment sets {string} and {string} once each', function (entry1, entry2) {
  const res = this.leanState.ccLean;
  assert.strictEqual(res.exitCode, 0, 'driver failed: ' + (res.data ? res.data.error : res.stderr || res.raw));
  for (const entry of [entry1, entry2]) {
    const [name] = entry.split('=');
    for (let i = 0; i < res.data.rounds.length; i++) {
      const matches = envMatches(res.data.rounds[i].env, name);
      assert.deepStrictEqual(matches, [entry], `round ${i + 1} env ${name} got ${JSON.stringify(matches)}, want [${JSON.stringify(entry)}]`);
    }
  }
});

Then('run-lean-build-and-review-sessions: the Claude Code settings file sets empty commit and pull request attribution', function () {
  const res = this.leanState.ccLean;
  assert.strictEqual(res.exitCode, 0, 'driver failed: ' + (res.data ? res.data.error : res.stderr || res.raw));
  const settings = res.data.rounds[0].settings;
  assert.ok(settings && typeof settings === 'object', 'missing settings JSON');
  assert.deepStrictEqual(settings.attribution, { commit: '', pr: '' }, 'settings.attribution mismatch');
});

Then('run-lean-build-and-review-sessions: the non-lean Claude Code session keeps its stock flags, environment, and settings', function () {
  const res = this.leanState.ccPlain;
  assert.strictEqual(res.exitCode, 0, 'driver failed: ' + (res.data ? res.data.error : res.stderr || res.raw));
  const r1 = res.data.rounds[0];
  const r2 = res.data.rounds[1];
  assert.strictEqual(hasFlag(r1.args, '--system-prompt'), false, 'non-lean round 1 should not pass --system-prompt');
  assert.strictEqual(flagValue(r1.args, '--append-system-prompt'), res.data.constraints, 'non-lean round 1 should pass --append-system-prompt');
  assert.strictEqual(hasFlag(r1.args, '--tools'), false, 'non-lean round 1 should not pass --tools');
  assert.strictEqual(hasFlag(r1.args, '--disable-slash-commands'), false, 'non-lean round 1 should not pass --disable-slash-commands');
  assert.strictEqual(hasFlag(r2.args, '--system-prompt'), false, 'non-lean round 2 should not pass --system-prompt');
  assert.strictEqual(hasFlag(r2.args, '--append-system-prompt'), false, 'non-lean round 2 should not pass --append-system-prompt');
  assert.deepStrictEqual(envMatches(r1.env, 'CLAUDE_CODE_DISABLE_ATTACHMENTS'), ['CLAUDE_CODE_DISABLE_ATTACHMENTS=0'], 'non-lean should not override CLAUDE_CODE_DISABLE_ATTACHMENTS');
  assert.deepStrictEqual(envMatches(r1.env, 'FORCE_PROMPT_CACHING_5M'), ['FORCE_PROMPT_CACHING_5M=0'], 'non-lean should not override FORCE_PROMPT_CACHING_5M');
  assert.strictEqual(r1.settings.attribution, undefined, 'non-lean settings should not set attribution');
});

Then('run-lean-build-and-review-sessions: the non-lean Antigravity session keeps its stock flags, settings, prompt, and writes no agent file', function () {
  const res = this.leanState.agyPlain;
  assert.strictEqual(res.exitCode, 0, 'driver failed: ' + (res.data ? res.data.error : res.stderr || res.raw));
  assert.deepStrictEqual(Object.keys(res.data.agents), [], 'non-lean Antigravity should write no agent files');
  for (let i = 0; i < res.data.rounds.length; i++) {
    const args = res.data.rounds[i].args;
    assert.strictEqual(hasFlag(args, '--disable-slash-commands'), false, `non-lean round ${i + 1} should not pass --disable-slash-commands`);
    assert.strictEqual(hasFlag(args, '--agent'), false, `non-lean round ${i + 1} should not pass --agent`);
    assert.strictEqual(flagValue(args, '--settings'), '{"agentMode":""}', `non-lean round ${i + 1} settings mismatch`);
  }
  const p1 = decodeAgyPrompt(res.data.rounds[0].stdin);
  const p2 = decodeAgyPrompt(res.data.rounds[1].stdin);
  assert.strictEqual((p1.match(/You are running a headless Kogen task\./g) || []).length, 2, 'non-lean round 1 should keep doubled instructions');
  assert.strictEqual((p2.match(/You are running a headless Kogen task\./g) || []).length, 2, 'non-lean round 2 should keep doubled instructions');
});

Then('run-lean-build-and-review-sessions: Antigravity writes and replaces {string} and {string} with five tools and the role constraints', function (buildPath, reviewPath) {
  const res = this.leanState.agyLean;
  assert.strictEqual(res.exitCode, 0, 'driver failed: ' + (res.data ? res.data.error : res.stderr || res.raw));
  const cases = [
    { role: 'build', file: path.basename(buildPath), data: res.data.build },
    { role: 'review', file: path.basename(reviewPath), data: res.data.review },
  ];
  const expectedTools = ['read_file', 'edit_file', 'write_file', 'run_command', 'finish'];
  for (const tc of cases) {
    const content = tc.data.agents[tc.file];
    assert.ok(content, `missing agent file ${tc.file} for role ${tc.role}`);
    assert.strictEqual(content.includes('stale agent content'), false, `agent file ${tc.file} was not replaced`);
    for (const tool of expectedTools) {
      assert.ok(content.includes(tool), `agent file ${tc.file} missing tool ${tool}`);
    }
    assert.ok(content.includes('You are running a headless Kogen task.'), `agent file ${tc.file} missing role constraints`);
  }
});

Then('run-lean-build-and-review-sessions: every lean Antigravity streamed round passes {string} and the matching {string} flag', function (slashFlag, agentFlag) {
  const res = this.leanState.agyLean;
  assert.strictEqual(res.exitCode, 0, 'driver failed: ' + (res.data ? res.data.error : res.stderr || res.raw));
  for (const [role, wantAgent] of [['build', 'kogen-build'], ['review', 'kogen-review']]) {
    const rounds = res.data[role].rounds;
    assert.strictEqual(rounds.length, 2, `expected 2 rounds for ${role}`);
    for (let i = 0; i < rounds.length; i++) {
      assert.strictEqual(hasFlag(rounds[i].args, slashFlag), true, `${role} round ${i + 1} missing ${slashFlag}`);
      assert.strictEqual(flagValue(rounds[i].args, agentFlag), wantAgent, `${role} round ${i + 1} ${agentFlag} mismatch`);
    }
  }
});

Then('run-lean-build-and-review-sessions: lean Antigravity sends role constraints once in round 1 and only feedback in round 2', function () {
  const res = this.leanState.agyLean;
  assert.strictEqual(res.exitCode, 0, 'driver failed: ' + (res.data ? res.data.error : res.stderr || res.raw));
  for (const role of ['build', 'review']) {
    const roleData = res.data[role];
    const p1 = decodeAgyPrompt(roleData.rounds[0].stdin);
    const p2 = decodeAgyPrompt(roleData.rounds[1].stdin);
    assert.strictEqual((p1.match(/You are running a headless Kogen task\./g) || []).length, 1, `${role} round 1 should include role constraints exactly once`);
    assert.ok(p1.includes('STABLE brief') && p1.includes('DYNAMIC files'), `${role} round 1 missing brief`);
    assert.strictEqual(roleData.first_prompt_bytes, Buffer.byteLength(p1, 'utf8'), `${role} FirstPromptBytes mismatch`);
    assert.strictEqual(p2, 'second round feedback', `${role} round 2 should send only feedback`);
  }
});

Then('run-lean-build-and-review-sessions: lean Antigravity settings deny writes to {string}', function (protectedPath) {
  const res = this.leanState.agyLean;
  assert.strictEqual(res.exitCode, 0, 'driver failed: ' + (res.data ? res.data.error : res.stderr || res.raw));
  for (const role of ['build', 'review']) {
    const rawSettings = flagValue(res.data[role].rounds[0].args, '--settings');
    assert.ok(rawSettings, `${role} missing --settings`);
    const settings = JSON.parse(rawSettings);
    assert.strictEqual(settings.agentMode, '', `${role} settings.agentMode should stay empty`);
    const deny = settings.permissions && settings.permissions.deny;
    assert.ok(Array.isArray(deny), `${role} settings.permissions.deny missing`);
    const deniesWrite = deny.some((r) => typeof r === 'string' && r.includes('write_file') && r.includes(protectedPath));
    const deniesEdit = deny.some((r) => typeof r === 'string' && r.includes('edit_file') && r.includes(protectedPath));
    assert.ok(deniesWrite && deniesEdit, `${role} settings.permissions.deny ${JSON.stringify(deny)} does not deny write_file and edit_file for ${protectedPath}`);
  }
});

Then('run-lean-build-and-review-sessions: Antigravity emits executor_tool events for {string}, {string}, {string}, and {string}', function (t1, t2, t3, t4) {
  const res = this.leanState.agyTools;
  assert.strictEqual(res.exitCode, 0, 'driver failed: ' + (res.data ? res.data.error : res.stderr || res.raw));
  const tools = res.data.tools || [];
  const names = tools.map((e) => e.name);
  assert.deepStrictEqual(names, [t1, t2, t3, t4], `executor_tool names got ${JSON.stringify(names)}, want ${JSON.stringify([t1, t2, t3, t4])}`);
  assert.strictEqual(tools[0].arguments.file_path, 'a.go');
  assert.strictEqual(tools[1].arguments.file_path, 'b.go');
  assert.strictEqual(tools[2].arguments.file_path, 'c.go');
  assert.strictEqual(tools[3].arguments.command, 'echo hello');
});
