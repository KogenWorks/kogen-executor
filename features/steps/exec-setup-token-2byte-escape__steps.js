'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const slug = 'exec-setup-token-2byte-escape';
const pkg = './executor/claudecode';
const test = 'TestAcceptanceSetupTokenTwoByteEscape';

function check(fixture, source) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), `${slug}-`));
  try {
    const replace = {
      [path.join(pkg, 'zz_setup_token_two_byte_acceptance_test.go')]:
        path.join(__dirname, `${slug}__driver/screen_test.go.txt`),
    };
    if (source !== undefined) {
      const file = path.join(dir, 'setup_token.go');
      fs.writeFileSync(file, source);
      replace[path.join(pkg, 'setup_token.go')] = file;
    }
    const overlay = path.join(dir, 'overlay.json');
    fs.writeFileSync(overlay, JSON.stringify({Replace: replace}));
    const result = spawnSync('go', ['test', '-json', '-overlay', overlay, '-count=1', '-run', `^${test}$`, pkg], {
      encoding: 'utf8', env: {...process.env, SETUP_TOKEN_TWO_BYTE_FIXTURE: fixture},
    });
    const label = `go test ${test} in ${pkg}: got exit ${result.status}, want 0`;
    assert.ok(!result.error, `${label}: ${result.error}`);
    let events;
    try {
      events = result.stdout.trim().split('\n').filter(Boolean).map(line => JSON.parse(line));
    } catch (error) {
      assert.fail(`${label}: got invalid Go test JSON (${error.message}), want test events\n${result.stderr}${result.stdout}`);
    }
    const named = events.filter(event => event.Test === test);
    const runs = named.filter(event => event.Action === 'run').length;
    const passes = named.filter(event => event.Action === 'pass').length;
    const skips = named.filter(event => event.Action === 'skip').length;
    const outputs = events.filter(event => event.Output).map(event => event.Output);
    const failures = outputs.filter(output => /got (terminal output|parsed token|fixture error)/.test(output));
    const diagnostics = result.stderr + [...new Set(failures.length ? failures : outputs)].join('');
    assert.ok(result.status === 0 && runs === 1 && passes === 1 && skips === 0,
      `${label}; got ${runs} runs, ${passes} passes and ${skips} skips, want 1 run, 1 pass and 0 skips\n${diagnostics}`);
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

if (require.main === module) {
  const controls = require(`../../.kogen/intents/${slug}/controls.json`);
  const mode = process.argv[2];
  assert.ok(mode === 'good' || mode === 'bad', `${test} in ${pkg}: got ${mode}, want good or bad`);
  const fixture = JSON.stringify({
    stdout: 'Sign in\nYour\x1b7 OAuth token\x1b8:\n\x1b7fixture-\nwr\x1b8apped\x1b7\nStore this token securely\n',
    out: 'Sign in\n', token: 'fixture-wrapped',
  });
  const control = mode === 'good' ? controls.correct : controls.wrong.find(item => item.name === 'screen only');
  try {
    check(fixture, control.files['executor/claudecode/setup_token.go']);
    assert.equal(mode, 'good', `${test} in ${pkg}: got a passing observer, want rejection of an unparsed token`);
    console.log('observer accepted the hidden and parsed token');
  } catch (error) {
    if (mode !== 'bad' || !error.message.includes('got parsed token "", want "fixture-wrapped"') || error.message.includes('got terminal output')) throw error;
    console.log('observer rejected the unparsed token after successful screening');
    process.exitCode = 1;
  }
} else {
  const {Then} = require('@cucumber/cucumber');
  Then(`${slug}: the screen and parser yield the expected output for every partition tested`, {timeout: 120000}, fixture => check(fixture));
}
