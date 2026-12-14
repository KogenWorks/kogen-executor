'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {isDeepStrictEqual} = require('node:util');

const root = path.resolve(__dirname, '../..');
const pkg = './executor/antigravity';
const test = 'TestStrictBuildSubmissionAcceptance';
const marker = 'AGY_STRICT_BUILD_OUTCOMES ';
const prefix = 'exec-antigravity-strict-build-submission: ';

function observe(rows) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-strict-build-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const target = path.resolve(root, pkg, 'zz_strict_build_submission_acceptance_test.go');
    const driver = path.join(__dirname, 'exec-antigravity-strict-build-submission__driver/submission_test.go.txt');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {[target]: driver}}));
    const inputs = rows.map(row => `{"role":${JSON.stringify(row.role)},"object":${row.structured_output}}`);
    const args = ['test', '-overlay', overlay, '-count=1', '-run', `^${test}$`, '-v', pkg];
    const result = spawnSync('go', args, {
      cwd: root, encoding: 'utf8', env: {...process.env, AGY_STRICT_BUILD_INPUTS: `[${inputs.join(',')}]`},
    });
    const output = (result.stdout || '') + (result.stderr || '');
    const run = `go ${args.join(' ')}: got ${result.error || result.signal || `exit ${result.status}`}\n${output}`;
    assert.equal(result.status, 0, `${run}\nwant ${test} to exit successfully`);
    assert.match(output, /^--- PASS: TestStrictBuildSubmissionAcceptance \(/m, `${run}\nwant ${test} to run and pass`);
    const records = output.split('\n').filter(line => line.startsWith(marker));
    assert.equal(records.length, 1, `${run}\nwant one ${test} outcome report`);
    const actual = JSON.parse(records[0].slice(marker.length));
    assert.equal(actual.length, rows.length, `${run}\nwant ${test} to report one outcome per input`);
    return {run, actual};
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

function mismatches(rows, actual) {
  return rows.flatMap((row, i) => {
    const want = JSON.parse(row.want);
    const got = {...actual[i]};
    if (!Object.hasOwn(want, 'detail')) delete got.detail;
    return isDeepStrictEqual(got, want) ? [] :
      [`${row.case} (${row.role}, ${row.structured_output}): got ${JSON.stringify(got)}, want ${row.want}`];
  });
}

if (require.main === module) {
  const claim = '{"paths":["b.go","a.go"],"reason":"blocked","evidence":"err"}';
  const rows = [
    {case: 'protocol', role: 'build', structured_output: '{"blocker":{"paths":[],"reason":"blocked","evidence":"err"}}', want: '{"class":"executor","reason":"protocol","detail":"invalid agy blocker"}'},
    {case: 'finish', role: 'build', structured_output: '{"summary":"done"}', want: '{"ending":"finish","blocker":null,"structured":null}'},
    {case: 'blocker', role: 'build', structured_output: `{"blocker":${claim}}`, want: `{"ending":"blocker","blocker":${claim},"structured":null}`},
    {case: 'passthrough', role: 'review', structured_output: '{"verdict":"approve"}', want: '{"ending":"finish","blocker":null,"structured":{"verdict":"approve"}}'},
  ];
  const {run, actual} = observe(rows);
  assert.deepStrictEqual(mismatches(rows, actual), [], `${run}\nwant ${test} known-good fixture to match`);
  if (process.argv[2] === 'good') {
    console.log('observer accepted real protocol, finish, blocker and passthrough outcomes');
  } else {
    assert.equal(process.argv[2], 'bad', `${run}\nwant ${test} observer control mode bad`);
    const [protocol, finish, blocker, passthrough] = actual;
    const corruptions = [
      [0, {...protocol, class: 'other'}], [0, {...protocol, reason: 'failed'}], [0, {...protocol, detail: 'other'}],
      [1, {...finish, ending: 'no_call'}], [2, {...blocker, blocker: null}],
      [2, {...blocker, blocker: {...blocker.blocker, paths: ['a.go', 'b.go']}}],
      [3, {...passthrough, structured: null}],
    ];
    for (const [index, corrupt] of corruptions) {
      const changed = actual.with(index, corrupt);
      assert.equal(mismatches(rows, changed).length, 1, `${run}\nwant ${test} observer to reject ${JSON.stringify(corrupt)}`);
    }
    console.log('observer rejected each corrupt error, ending, blocker and passthrough outcome');
    process.exitCode = 1;
  }
} else {
  const {Given, Then} = require('@cucumber/cucumber');
  Given(prefix + 'the following successful agy envelopes with fresh sessions', function (table) {
    this.rows = table.hashes();
  });
  Then(prefix + 'submission returns every expected outcome', {timeout: 110000}, function () {
    const {run, actual} = observe(this.rows);
    const problems = mismatches(this.rows, actual);
    assert.equal(problems.length, 0, `${run}\nwant ${test} outcomes to match all acceptance rows:\n${problems.join('\n')}`);
  });
}
