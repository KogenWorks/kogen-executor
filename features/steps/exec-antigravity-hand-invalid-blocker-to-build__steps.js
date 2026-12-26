'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {isDeepStrictEqual} = require('node:util');

const root = path.resolve(__dirname, '../..');
const pkg = './executor/antigravity';
const test = 'TestInvalidBlockerHandoffAcceptance';
const marker = 'AGY_HANDOFF_OUTCOMES ';
const prefix = 'exec-antigravity-hand-invalid-blocker-to-build: ';
const totals = {input_tokens: 42, output_tokens: 9, cache_read_tokens: 81, thinking_tokens: 3};
const noTotals = {input_tokens: null, output_tokens: null, cache_read_tokens: null, thinking_tokens: null};

function observe(rows) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-handoff-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const target = path.resolve(root, pkg, 'zz_invalid_blocker_handoff_acceptance_test.go');
    const driver = path.join(__dirname, 'exec-antigravity-hand-invalid-blocker-to-build__driver/handoff_test.go.txt');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {[target]: driver}}));
    const inputs = rows.map(row => `{"role":${JSON.stringify(row.role)},"ending":${JSON.stringify(row['agy ending'])},"object":${row.structured_output}}`);
    const args = ['test', '-overlay', overlay, '-count=1', '-run', `^${test}$`, '-v', pkg];
    const result = spawnSync('go', args, {
      cwd: root, encoding: 'utf8', env: {...process.env, AGY_HANDOFF_INPUTS: `[${inputs.join(',')}]`},
    });
    const output = (result.stdout || '') + (result.stderr || '');
    const run = `go ${args.join(' ')}: got ${result.error || result.signal || `exit ${result.status}`}\n${output}`;
    assert.equal(result.status, 0, `${run}\nwant ${test} to exit successfully`);
    assert.match(output, /^--- PASS: TestInvalidBlockerHandoffAcceptance \(/m, `${run}\nwant ${test} to run and pass`);
    const records = output.split('\n').filter(line => line.startsWith(marker));
    assert.equal(records.length, 1, `${run}\nwant one ${test} outcome report`);
    const actual = JSON.parse(records[0].slice(marker.length));
    assert.equal(actual.length, rows.length, `${run}\nwant ${test} to report one outcome per input`);
    return {run, actual};
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

// An accepted submission saves its conversation and usage totals; a refused one saves neither.
function mismatches(rows, actual) {
  return rows.flatMap((row, i) => {
    const result = JSON.parse(row.want);
    const refused = Object.hasOwn(result, 'reason');
    const want = {result, conversation: refused ? '' : 'one', totals: refused ? noTotals : totals};
    return isDeepStrictEqual(actual[i], want) ? [] :
      [`${row.case} (${row.role}, ${row.structured_output}): got ${JSON.stringify(actual[i])}, want ${JSON.stringify(want)}`];
  });
}

if (require.main === module) {
  const claim = '{"paths":["b.go","a.go"],"reason":"blocked","evidence":"err"}';
  const rows = [
    {case: 'protocol', role: 'build', 'agy ending': '', structured_output: '{"extra_field":1}', want: '{"class":"executor","reason":"protocol","detail":"invalid agy build submission"}'},
    {case: 'no call', role: 'build', 'agy ending': 'no_call', structured_output: '{"summary":"done"}', want: '{"ending":"no_call","blocker":null,"structured":null}'},
    {case: 'blocker', role: 'build', 'agy ending': 'no_call', structured_output: `{"blocker":${claim}}`, want: `{"ending":"blocker","blocker":${claim},"structured":null}`},
    {case: 'passthrough', role: 'review', 'agy ending': '', structured_output: '{"verdict":"approve"}', want: '{"ending":"finish","blocker":null,"structured":{"verdict":"approve"}}'},
  ];
  const {run, actual} = observe(rows);
  assert.deepStrictEqual(mismatches(rows, actual), [], `${run}\nwant ${test} known-good fixture to match`);
  if (process.argv[2] === 'good') {
    console.log('observer accepted real protocol, no_call, blocker and passthrough outcomes');
  } else {
    assert.equal(process.argv[2], 'bad', `${run}\nwant ${test} observer control mode bad`);
    const [protocol, noCall, blocker, passthrough] = actual;
    const result = (outcome, change) => ({...outcome, result: {...outcome.result, ...change}});
    const corruptions = [
      [0, result(protocol, {reason: 'failed'})], [0, result(protocol, {detail: 'invalid agy blocker'})],
      [0, {...protocol, conversation: 'one'}], [1, result(noCall, {ending: 'finish'})],
      [2, result(blocker, {blocker: null})], [2, result(blocker, {blocker: {...blocker.result.blocker, paths: ['a.go', 'b.go']}})],
      [2, {...blocker, conversation: ''}], [2, {...blocker, totals: noTotals}],
      [3, result(passthrough, {structured: null})],
    ];
    for (const [index, corrupt] of corruptions) {
      const changed = actual.with(index, corrupt);
      assert.equal(mismatches(rows, changed).length, 1, `${run}\nwant ${test} observer to reject ${JSON.stringify(corrupt)}`);
    }
    console.log('observer rejected each corrupt error, ending, blocker, state and passthrough outcome');
    process.exitCode = 1;
  }
} else {
  const {Given, Then} = require('@cucumber/cucumber');
  Given(prefix + 'these successful agy envelopes go to fresh sessions', function (table) {
    this.rows = table.hashes();
  });
  Then(prefix + 'every submission returns its expected outcome and saved state', {timeout: 110000}, function () {
    const {run, actual} = observe(this.rows);
    const problems = mismatches(this.rows, actual);
    assert.equal(problems.length, 0, `${run}\nwant ${test} outcomes to match all acceptance rows:\n${problems.join('\n')}`);
  });
}
