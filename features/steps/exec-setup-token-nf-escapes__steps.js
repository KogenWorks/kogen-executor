'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const slug = 'exec-setup-token-nf-escapes';
const pkg = './executor/claudecode';
const test = 'TestAcceptanceSetupTokenNF';
const intentDir = path.resolve(__dirname, '../../.kogen/intents', slug);

function check(fixtures, files = {}) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), `${slug}-`));
  try {
    const replace = {
      [path.join(pkg, 'zz_setup_token_nf_acceptance_test.go')]:
        path.join(__dirname, `${slug}__driver/screen_test.go.txt`),
    };
    for (const [file, content] of Object.entries(files)) {
      const backing = path.join(dir, path.basename(file));
      fs.writeFileSync(backing, content);
      replace[file] = backing;
    }
    const overlay = path.join(dir, 'overlay.json');
    fs.writeFileSync(overlay, JSON.stringify({Replace: replace}));
    const result = spawnSync('go', ['test', '-json', '-overlay', overlay, '-count=1', '-run', `^${test}$`, pkg], {
      encoding: 'utf8', env: {...process.env, SETUP_TOKEN_NF_FIXTURES: JSON.stringify(fixtures)},
    });
    const label = `go test ${test} in ${pkg}: got exit ${result.status}, want 0`;
    assert.ok(!result.error, `${label}: ${result.error}`);
    const events = result.stdout.trim().split('\n').filter(Boolean).map(line => {
      try {
        return JSON.parse(line);
      } catch (error) {
        assert.fail(`${label}: got invalid Go test JSON (${error.message}), want test events\n${result.stderr}${result.stdout}`);
      }
    });
    const named = events.filter(event => event.Test === test);
    const runs = named.filter(event => event.Action === 'run').length;
    const passes = named.filter(event => event.Action === 'pass').length;
    const skips = named.filter(event => event.Action === 'skip').length;
    const output = [...new Set(events.filter(event => event.Output).map(event => event.Output))].join('');
    assert.ok(result.status === 0 && runs === 1 && passes === 1 && skips === 0,
      `${label}; got ${runs} runs, ${passes} passes and ${skips} skips, want 1 run, 1 pass and 0 skips\n${result.stderr}${output}`);
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

if (require.main === module) {
  const {correct, wrong} = require(path.join(intentDir, 'controls.json'));
  const feature = fs.readFileSync(path.join(intentDir, 'acceptance.feature'), 'utf8');
  const fixtures = [...feature.matchAll(/"""\s*({[^]*?})\s*"""/g)].map(match => JSON.parse(match[1]));
  const mode = process.argv[2];
  if (mode === 'good') {
    check(fixtures, correct.files);
    console.log('observer accepted the screened and parsed transcripts');
  } else {
    assert.equal(mode, 'bad', `${test} in ${pkg}: got ${mode}, want good or bad`);
    const cases = [
      ['release incomplete nF sequence', 2, 'after write 1 got terminal output', 'got parsed token'],
      ['old parser', 3, 'got parsed token "", want "sk-oat01-secret123"', 'got terminal output'],
    ];
    for (const [name, index, expected, unexpected] of cases) {
      const broken = wrong.find(control => control.name === name);
      assert.throws(() => check([fixtures[index]], {...correct.files, ...broken.files}),
        error => error.message.includes(expected) && !error.message.includes(unexpected),
        `${test} in ${pkg}: got no specific rejection for ${name}, want ${expected}`);
    }
    console.log('observer rejected premature output and token loss independently');
    process.exitCode = 1;
  }
} else {
  const {Then} = require('@cucumber/cucumber');
  Then(`${slug}: the setup-token transcript yields the expected terminal output and token`,
    {timeout: 120000}, doc => check([JSON.parse(doc)]));
}
