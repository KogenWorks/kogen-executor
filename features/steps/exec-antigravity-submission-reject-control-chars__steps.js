'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {execFileSync} = require('node:child_process');
const {isDeepStrictEqual} = require('node:util');

const prefix = 'exec-antigravity-submission-reject-control-chars: ';
const root = path.resolve(__dirname, '../..');
const pkg = './executor/antigravity';
const test = 'TestSubmissionControlCharsAcceptance';
const marker = 'AGY_SUBMISSION_ID ';

function observe(input) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-submission-id-'));
  try {
    const destination = path.resolve(root, pkg, 'zz_submission_control_chars_acceptance_test.go');
    const source = path.join(__dirname, 'exec-antigravity-submission-reject-control-chars__driver/submission_test.go.txt');
    const overlay = path.join(dir, 'overlay.json');
    const binary = path.join(dir, 'submission.test');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {[destination]: source}}));
    const options = {cwd: root, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe']};
    execFileSync('go', ['test', '-c', '-overlay', overlay, '-o', binary, pkg], options);
    const output = execFileSync(binary, [`-test.run=^${test}$`, '-test.v'], {
      ...options, env: {...process.env, AGY_SUBMISSION_ID_CASES: JSON.stringify(input)},
    });
    const records = output.split('\n').filter(line => line.startsWith(marker));
    assert.equal(records.length, 1, `${pkg} ${test} exited 0: got ${records.length} reports, want one (test must run)\n${output}`);
    return JSON.parse(records[0].slice(marker.length));
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

function verify(input, got, want) {
  const issues = [];
  if (got.length !== want.length || want.length !== input.length) {
    issues.push(`report rows: got ${got.length} observations and ${input.length} inputs, want ${want.length} of each`);
  }
  for (const [i, expected] of want.entries()) {
    for (const [field, value] of Object.entries(expected)) {
      if (!isDeepStrictEqual(got[i]?.[field], value)) {
        issues.push(`${JSON.stringify(input[i])} ${field}: got ${JSON.stringify(got[i]?.[field])}, want ${JSON.stringify(value)}`);
      }
    }
  }
  assert.equal(issues.length, 0, `${pkg} ${test} exited 0:\n${issues.join('\n')}`);
}

function controls(mode) {
  const input = [{id: '-flag'}, {prior: 'conv-id', id: 'conv-id'}];
  const got = observe(input);
  const want = [
    {reason: 'protocol', detail: 'agy conversation id missing or changed', conversation: '', structured: null},
    {reason: null, detail: null, conversation: 'conv-id', structured: {verdict: 'approve'}},
  ];
  verify(input, got, want);
  if (mode === 'good') {
    console.log('accepted real rejection and continuation');
    return;
  }
  assert.equal(mode, 'bad', `${pkg} ${test}: got control mode ${mode}, want bad`);
  for (const [row, field, value] of [[0, 'reason', null], [0, 'detail', 'wrong detail'], [0, 'conversation', '-flag'], [1, 'conversation', ''], [1, 'structured', {}]]) {
    const bad = want.map((record, i) => i === row ? {...record, [field]: value} : record);
    assert.throws(() => verify(input, got, bad), {name: 'AssertionError', message: new RegExp(` ${field}: got `)},
      `${pkg} ${test} exited 0: got an ineffective mismatch for ${field}, want rejection of that field`);
  }
  console.log('rejected isolated reason, detail, conversation and structured mismatches');
  process.exitCode = 1;
}

if (require.main === module) {
  controls(process.argv[2]);
} else {
  const {When, Then} = require('@cucumber/cucumber');
  When(prefix + 'structured submissions return these JSON conversation IDs:', {timeout: 110000}, function (json) {
    this.cases = JSON.parse(json);
    this.observed = observe(this.cases);
  });
  Then(prefix + 'submission reports these outcomes in order:', function (json) {
    verify(this.cases, this.observed, JSON.parse(json));
  });
}
