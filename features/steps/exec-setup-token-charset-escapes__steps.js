'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const prefix = 'exec-setup-token-charset-escapes: ';
const pkg = './executor/claudecode';
const test = 'TestAcceptanceSetupTokenCharsetEscapes';

function check(fixture, source) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'setup-token-charset-'));
  try {
    const replace = {
      [path.resolve(pkg, 'zz_setup_token_charset_acceptance_test.go')]:
        path.resolve(__dirname, 'exec-setup-token-charset-escapes__driver/screen_test.go.txt'),
    };
    if (source !== undefined) {
      const file = path.join(dir, 'setup_token.go');
      fs.writeFileSync(file, source);
      replace[path.resolve(pkg, 'setup_token.go')] = file;
    }
    const overlay = path.join(dir, 'overlay.json');
    fs.writeFileSync(overlay, JSON.stringify({Replace: replace}));
    const result = spawnSync('go', ['test', '-json', '-overlay', overlay, '-count=1', '-run', `^${test}$`, pkg], {
      encoding: 'utf8', env: {...process.env, SETUP_TOKEN_CHARSET_FIXTURE: fixture},
    });
    const label = `go test ${test} in ${pkg}: got exit ${result.status}, want 0`;
    assert.ok(!result.error, `${label}: ${result.error}`);
    const events = result.stdout.trim().split('\n').filter(Boolean).map(line => JSON.parse(line));
    const named = events.filter(event => event.Test === test);
    const runs = named.filter(event => event.Action === 'run').length;
    const passes = named.filter(event => event.Action === 'pass').length;
    const skips = named.filter(event => event.Action === 'skip').length;
    assert.ok(result.status === 0 && runs === 1 && passes === 1 && skips === 0,
      `${label}, got ${runs} runs, ${passes} passes and ${skips} skips, want 1 run, 1 pass and 0 skips\n${result.stderr}${events.map(event => event.Output || '').join('')}`);
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

if (require.main === module) {
  const controls = require('../../.kogen/intents/exec-setup-token-charset-escapes/controls.json');
  const mode = process.argv[2];
  assert.ok(mode === 'good' || mode === 'bad', `got ${mode}, want good or bad`);
  const fixture = JSON.stringify({
    stdout: 'Sign in\nYour \x1b(BOAuth token:\n\n\x1b(Bfixture-\nwrap\x1b(Bped\x1b(B\n\nStore this token securely\n',
    split: true, out: 'Sign in\n', token: 'fixture-wrapped',
  });
  const control = mode === 'good' ? controls.correct : controls.wrong.find(item => item.name === 'clean only the heading');
  try {
    check(fixture, control.files['executor/claudecode/setup_token.go']);
  } catch (error) {
    if (mode !== 'bad' || !error.message.includes('got parsed token "", want "fixture-wrapped"') || error.message.includes('got terminal output')) throw error;
    console.log('observer rejected a lost wrapped token after successful screening');
    process.exitCode = 1;
  }
  if (!process.exitCode) {
    assert.equal(mode, 'good', 'got a passing observer, want rejection of the lost wrapped token');
    console.log('observer accepted the screened and parsed token');
  }
} else {
  const {Then} = require('@cucumber/cucumber');
  for (const sentence of ['the real screen and parser produce these results', 'the real parser produces this result']) {
    Then(prefix + sentence, {timeout: 120000}, checkFixture);
  }
}

function checkFixture(fixture) {
  check(fixture);
}
