'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const prefix = 'exec-setup-token-control-strings: ';
const pkg = './executor/claudecode';
const test = 'TestAcceptanceSetupTokenControlStrings';
const target = 'executor/claudecode/setup_token.go';

function check(fixture, replacements = {}) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'setup-token-control-strings-'));
  try {
    const replace = {
      [path.resolve(pkg, 'zz_setup_token_control_strings_acceptance_test.go')]:
        path.resolve(__dirname, 'exec-setup-token-control-strings__driver/screen_test.go.txt'),
    };
    if (Object.hasOwn(replacements, target)) {
      const file = path.join(dir, 'setup_token.go');
      fs.writeFileSync(file, replacements[target]);
      replace[path.resolve(target)] = file;
    }
    const overlay = path.join(dir, 'overlay.json');
    fs.writeFileSync(overlay, JSON.stringify({Replace: replace}));
    const result = spawnSync('go', ['test', '-json', '-overlay', overlay, '-count=1', '-run', `^${test}$`, pkg], {
      encoding: 'utf8', env: {...process.env, SETUP_TOKEN_CONTROL_STRINGS_FIXTURE: fixture},
    });
    const label = `go test ${test} in ${pkg}: got exit ${result.status}, want 0`;
    assert.ok(!result.error, `${label}: ${result.error}`);
    const events = result.stdout.trim().split('\n').filter(Boolean).map(line => JSON.parse(line));
    const ran = events.filter(event => event.Test === test && event.Action === 'run').length;
    const passed = events.filter(event => event.Test === test && event.Action === 'pass').length;
    assert.ok(result.status === 0 && ran === 1 && passed === 1,
      `${label}, got ${ran} runs and ${passed} passes, want one of each\n${result.stderr}${events.map(event => event.Output || '').join('')}`);
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

if (require.main === module) {
  const controls = require('../../.kogen/intents/exec-setup-token-control-strings/controls.json');
  const mode = process.argv[2];
  const fixture = JSON.stringify({
    prompt: 'Sign in\n\x1bPYour OAuth token\x1b\\Continue\n',
    stdout: 'Your \x1bPmarker=1\x1b\\OAuth token:\n\nsk-ant-\x1bPtoken=1\x1b\\oat01-SECRET12345\n',
    token: 'sk-ant-oat01-SECRET12345',
  });
  if (mode === 'good') {
    check(fixture, controls.correct.files);
    console.log('observer accepted the screened and parsed token');
  } else {
    assert.equal(mode, 'bad', `got ${mode}, want good or bad`);
    const wrong = controls.wrong.find(item => item.name === 'strip control strings only before the token body');
    assert.throws(() => check(fixture, wrong.files), error =>
      error.message.includes(`go test ${test} in ${pkg}: got exit 1, want 0`) &&
      error.message.includes('got captured token "", want "sk-ant-oat01-SECRET12345"') &&
      !error.message.includes('got output before flush') && !error.message.includes('got output after flush') &&
      !error.message.includes('got capture '),
    `go test ${test} in ${pkg}: got an unexpected observer outcome, want a captured-token failure only`);
    console.log('observer rejected the lost token after successful screening');
    process.exitCode = 1;
  }
} else {
  const {Then} = require('@cucumber/cucumber');
  for (const sentence of [
    'the parser returns the exact token from this stdout',
    'whole and bytewise writes show only the prompt and yield the exact token from capture',
  ]) {
    Then(prefix + sentence, {timeout: 120000}, function (fixture) { check(fixture); });
  }
}
