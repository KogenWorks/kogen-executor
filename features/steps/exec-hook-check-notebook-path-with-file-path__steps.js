'use strict';

const assert = require('node:assert/strict');
const {execFileSync, spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const slug = 'exec-hook-check-notebook-path-with-file-path';
const nonce = 'notebook-policy';

function withHook(run) {
  const dir = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), `${slug}-`)));
  try {
    const root = path.join(dir, 'checkout');
    fs.mkdirSync(path.join(root, '.git'), {recursive: true});
    fs.mkdirSync(path.join(dir, 'outside'));
    fs.writeFileSync(path.join(root, 'protected.yaml'), 'fixture\n');
    const policy = path.join(dir, 'policy.json');
    const log = path.join(dir, 'hook.jsonl');
    fs.writeFileSync(policy, JSON.stringify({root, protected: ['protected.yaml'], log, nonce}), {mode: 0o600});
    const binary = path.join(dir, 'hook');
    execFileSync('go', ['build', '-o', binary, `./features/steps/${slug}__driver`], {
      cwd: path.resolve(__dirname, '../..'), encoding: 'utf8', stdio: 'pipe',
    });
    return run(input => {
      fs.rmSync(log, {force: true});
      const {error, status, signal, stdout, stderr} = spawnSync(binary, ['pretool', '--policy', policy], {
        input, encoding: 'utf8', cwd: root,
      });
      if (error) throw error;
      if (signal) throw new Error(`hook process: got signal ${signal}, want a normal exit`);
      return {root, status, stdout, stderr, log: fs.existsSync(log) ? fs.readFileSync(log, 'utf8') : ''};
    });
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

function verify(actual, decision, deniedPath, reason) {
  const failures = [];
  function equal(label, got, want) {
    try {
      assert.deepStrictEqual(got, want);
    } catch (error) {
      if (error.code !== 'ERR_ASSERTION') throw error;
      failures.push(`${label}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
    }
  }
  function decode(label, text) {
    try {
      return JSON.parse(text);
    } catch (error) {
      if (!(error instanceof SyntaxError)) throw error;
      failures.push(`${label}: got ${JSON.stringify(text)}, want valid JSON`);
    }
  }
  equal('hook exit', actual.status, 0);
  equal('hook stderr', actual.stderr, '');
  if (decision === 'allow') {
    equal('hook stdout on allow', actual.stdout, '');
  } else {
    equal('hook deny JSON', decode('hook stdout', actual.stdout), {hookSpecificOutput: {
      hookEventName: 'PreToolUse', permissionDecision: 'deny', permissionDecisionReason: `Kogen: ${reason}`,
    }});
  }
  const lines = actual.log.trimEnd().split('\n').filter(line => line !== '');
  equal('sentinel count', lines.length, 1);
  if (lines.length === 1) {
    const rec = decode('sentinel', lines[0]);
    equal('sentinel identity', [rec?.nonce, rec?.hook, rec?.tool_name], [nonce, 'pretool', 'NotebookEdit']);
    equal('sentinel decision', rec?.decision, decision);
    if (decision === 'deny') {
      equal('denied sentinel path', rec?.path, path.resolve(actual.root, deniedPath));
    }
  }
  assert.ok(failures.length === 0, failures.join('\n'));
}

if (require.main === module) {
  const mode = process.argv[2];
  assert.ok(mode === 'good' || mode === 'bad', `observer control: got ${mode}, want good or bad`);
  withHook(run => {
    const input = tool_input => JSON.stringify({tool_name: 'NotebookEdit', tool_input});
    const protectedPath = 'protected.yaml';
    const reason = 'this is a protected path (protected.yaml)';
    const deny = run(input({notebook_path: protectedPath}));
    const allow = run(input({file_path: 'safe.go', notebook_path: 'safe.ipynb'}));
    verify(deny, 'deny', protectedPath, reason);
    verify(allow, 'allow', '', '');
    if (mode === 'bad') {
      const row = JSON.parse(deny.log);
      const withRecord = fields => ({...deny, log: `${JSON.stringify({...row, ...fields})}\n`});
      for (const [wrong, diagnostic] of [
        [{...deny, status: 2}, /hook exit: got 2, want 0/],
        [{...deny, stdout: '{}'}, /hook deny JSON: got/],
        [{...deny, log: ''}, /sentinel count: got 0, want 1/],
        [withRecord({path: path.join(deny.root, 'safe.go')}), /denied sentinel path: got/],
        [withRecord({decision: 'allow'}), /sentinel decision: got "allow", want "deny"/],
      ]) {
        assert.throws(() => verify(wrong, 'deny', protectedPath, reason), diagnostic);
      }
      const wrongAllow = {...allow, log: `${JSON.stringify({...JSON.parse(allow.log), decision: 'deny'})}\n`};
      assert.throws(() => verify(wrongAllow, 'allow', '', ''), /sentinel decision: got "deny", want "allow"/);
      console.log('observer rejected each wrong hook observation');
      process.exitCode = 1;
    } else {
      console.log('observer accepted known deny and allow hook observations');
    }
  });
} else {
  const {When, Then} = require('@cucumber/cucumber');
  When(`${slug}: RunHook receives this pretool payload under the notebook policy:`, {timeout: 120000}, function (input) {
    this.hook = withHook(run => run(input));
  });
  Then(`${slug}: RunHook denies the call and logs the resolved path {string} with denial reason {string}`, function (deniedPath, reason) {
    verify(this.hook, 'deny', deniedPath, reason);
  });
  Then(`${slug}: RunHook allows the call and logs an allow sentinel`, function () {
    verify(this.hook, 'allow', '', '');
  });
}
