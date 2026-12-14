'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const prefix = 'executor-setup-token-screen-ansi-marker: ';
const test = 'TestAcceptanceSetupTokenScreenANSI';
const pkg = './executor/claudecode';

function checkScreen(input, source) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'setup-token-screen-'));
  try {
    const replace = {
      [path.resolve(pkg, 'zz_setup_token_screen_ansi_acceptance_test.go')]:
        path.resolve(__dirname, 'executor-setup-token-screen-ansi-marker__driver/screen_test.go.txt'),
    };
    if (source !== undefined) {
      const file = path.join(dir, 'setup_token.go');
      fs.writeFileSync(file, source);
      replace[path.resolve(pkg, 'setup_token.go')] = file;
    }
    const overlay = path.join(dir, 'overlay.json');
    fs.writeFileSync(overlay, JSON.stringify({Replace: replace}));
    const result = spawnSync('go', ['test', '-json', '-overlay', overlay, '-count=1', '-run', `^${test}$`, pkg], {
      encoding: 'utf8', env: {...process.env, TOKEN_SCREEN_ACCEPTANCE_INPUT: JSON.stringify(input)},
      maxBuffer: 8 * 1024 * 1024,
    });
    const label = `${test} in ${pkg} (got go test exit ${result.status}, want 0)`;
    assert.ok(!result.error, `${label}: ${result.error}`);
    const events = result.stdout.trim().split('\n').filter(Boolean).map(line => JSON.parse(line));
    const started = events.filter(event => event.Test === test && event.Action === 'run').length;
    const finished = events.filter(event => event.Test === test && event.Action === 'pass').length;
    const diagnostics = [...new Set(events.filter(event => event.Action === 'output' && event.Output.includes('got '))
      .map(event => event.Output.trim()))].slice(0, 8).join('\n');
    assert.ok(result.status === 0 && started === 1 && finished === 1,
      `${label}: got ${started} runs and ${finished} passes, want one each\n${diagnostics || (result.stderr + result.stdout).slice(-2000)}`);
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

if (require.main === module) {
  const controls = require('../../.kogen/intents/executor-setup-token-screen-ansi-marker/controls.json');
  const mode = process.argv[2];
  assert.ok(mode === 'good' || mode === 'bad', `got ${mode}, want good or bad`);
  const fixture = {
    stdout: 'Prompt\nYo\x1b]8;;https://example.test\x1b\\ur\x1b[0m OAuth token:\nfixture-token\n',
    writes: 'split', prompt: 'Prompt\n', beforeMarker: 'Prompt\n', token: 'fixture-token',
  };
  const control = mode === 'good' ? controls.correct : controls.wrong.find(item => item.name === 'stop capturing after the cutoff');
  try {
    checkScreen(fixture, control.files['executor/claudecode/setup_token.go']);
    assert.equal(mode, 'good', 'got passing observer, want token capture rejection');
    console.log('screen observer accepted intact capture');
  } catch (error) {
    if (mode !== 'bad' || !error.message.includes('got parsed token "", want "fixture-token"')) throw error;
    console.log('screen observer rejected lost capture');
    process.exitCode = 1;
  }
} else {
  const {Given, Then} = require('@cucumber/cucumber');
  Given(prefix + 'this setup stdout and expected result', function (fixture) {
    this.tokenScreenInput = JSON.parse(fixture);
  });
  Then(prefix + 'the screen forwards the prompt but not the success screen and the capture parses as expected',
    {timeout: 120000}, function () { checkScreen(this.tokenScreenInput); });
}
