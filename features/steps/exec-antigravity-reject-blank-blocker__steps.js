'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const root = path.resolve(__dirname, '../..');
const pkg = './executor/antigravity';
const test = 'TestBuildBlockerAcceptance';
const marker = 'AGY_BLOCKER_OUTCOMES ';

function observe(claims) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-blocker-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const target = path.resolve(root, pkg, 'zz_build_blocker_acceptance_test.go');
    const driver = path.join(__dirname, 'exec-antigravity-reject-blank-blocker__driver/submission_test.go.txt');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {[target]: driver}}));
    const args = ['test', '-overlay', overlay, '-count=1', '-run', `^${test}$`, '-v', pkg];
    const result = spawnSync('go', args, {
      cwd: root, encoding: 'utf8', env: {...process.env, AGY_BLOCKER_ACCEPTANCE_CLAIMS: JSON.stringify(claims)},
    });
    const output = (result.stdout || '') + (result.stderr || '');
    const run = `go ${args.join(' ')}: got ${result.error || result.signal || `exit ${result.status}`}\n${output}`;
    assert.equal(result.status, 0, `${run}\nwant ${test} to exit successfully`);
    assert.match(output, /^--- PASS: TestBuildBlockerAcceptance \(/m, `${run}\nwant ${test} to run and pass`);
    const records = output.split('\n').filter(line => line.startsWith(marker));
    assert.equal(records.length, 1, `${run}\nwant one ${test} outcome report`);
    return {run, outcomes: JSON.parse(records[0].slice(marker.length))};
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

function verify({run, outcomes}, claims, expected) {
  assert.deepStrictEqual(outcomes, expected,
    `${run}\nclaims: ${JSON.stringify(claims)}\ngot ${JSON.stringify(outcomes)}\nwant ${JSON.stringify(expected)}`);
}

if (require.main === module) {
  const mode = process.argv[2];
  const valid = {paths: ['x', ' y '], reason: ' locked ', evidence: 'change required'};
  const claims = [{...valid, paths: []}, valid];
  const expected = [{class: 'executor', reason: 'protocol', detail: 'invalid agy blocker'}, {ending: 'blocker', blocker: valid}];
  const observed = observe(claims);
  verify(observed, claims, expected);
  if (mode === 'good') {
    console.log('observer accepted the real protocol error and valid claim');
  } else {
    assert.equal(mode, 'bad');
    const [failure, success] = observed.outcomes;
    const corruptions = [
      [{...failure, class: 'other'}, success],
      [{...failure, reason: 'failed'}, success],
      [{...failure, detail: 'other'}, success],
      [failure, {...success, ending: 'finish'}],
      [failure, {...success, blocker: null}],
      [failure, {...success, blocker: {...valid, paths: [' y ', 'x']}}],
    ];
    for (const outcomes of corruptions) {
      assert.throws(() => verify({...observed, outcomes}, claims, expected), {name: 'AssertionError'});
    }
    console.log('observer rejected corrupt error, ending and claim outcomes independently');
    process.exitCode = 1;
  }
} else {
  const {When, Then} = require('@cucumber/cucumber');
  const prefix = 'exec-antigravity-reject-blank-blocker: ';
  When(prefix + 'fresh Build sessions receive these blocker claims:', function (claims) {
    this.claims = JSON.parse(claims);
  });
  Then(prefix + 'the submissions return these outcomes in order:', {timeout: 110000}, function (expected) {
    verify(observe(this.claims), this.claims, JSON.parse(expected));
  });
}
