'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const {isDeepStrictEqual} = require('node:util');

const pkg = './executor/antigravity';
const test = 'TestShapeQuestionIDAcceptance';
const marker = 'QUESTION_ID_RESULTS ';
const root = path.resolve(__dirname, '../..');

function observe(ids) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-question-id-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const target = path.resolve(root, pkg, 'zz_shape_question_id_acceptance_test.go');
    const source = path.join(__dirname, 'exec-antigravity-question-reject-control-chars__driver/question_test.go.txt');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {[target]: source}}));
    const run = spawnSync('go', ['test', '-json', '-overlay', overlay, '-count=1', '-run', `^${test}$`, pkg], {
      cwd: root, encoding: 'utf8', env: {...process.env, AGY_QUESTION_ACCEPTANCE_IDS: JSON.stringify(ids)},
    });
    const context = `go test ${pkg} (${test}): got ${run.error || run.signal || run.status}`;
    assert.equal(run.status, 0, `${context}, want exit 0\n${run.stdout}\n${run.stderr}`);
    const events = run.stdout.trim().split('\n').map(line => JSON.parse(line)).filter(e => e.Test === test);
    const passed = events.filter(e => e.Action === 'pass');
    assert.equal(passed.length, 1, `${context}: got ${passed.length} test passes, want one\n${run.stdout}`);
    const reports = events.filter(e => e.Action === 'output' && e.Output.startsWith(marker));
    assert.equal(reports.length, 1, `${context}: got ${reports.length} reports, want one\n${run.stdout}`);
    return {results: JSON.parse(reports[0].Output.slice(marker.length)), context};
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

function verify(observation, ids, expected) {
  const {results, context} = observation;
  const errors = [];
  if (results.length !== ids.length || expected.length !== ids.length) {
    errors.push(`got ${results.length} results and ${expected.length} expectations, want ${ids.length} of each`);
  }
  for (const [i, id] of ids.entries()) {
    for (const [j, operation] of ['save', 'resume'].entries()) {
      if (!isDeepStrictEqual(results[i]?.[j], expected[i]?.[j])) {
        errors.push(`${JSON.stringify(id)} ${operation}: got ${JSON.stringify(results[i]?.[j])}, want ${JSON.stringify(expected[i]?.[j])}`);
      }
    }
  }
  assert.equal(errors.length, 0, `${context}:\n${errors.join('\n')}`);
}

if (require.main === module) {
  const ids = ['-saved-id', 'saved-id'];
  const expected = [['protocol', 'protocol'], ['saved-id', 'saved-id']];
  const observation = observe(ids);
  verify(observation, ids, expected);
  if (process.argv[2] === 'good') {
    console.log('observer accepted real rejected and valid checkpoint outcomes');
  } else {
    assert.equal(process.argv[2], 'bad', `${observation.context}: got ${process.argv[2]}, want bad`);
    for (const [i, id] of ids.entries()) {
      for (const [j, operation] of ['save', 'resume'].entries()) {
        const results = observation.results.map(row => [...row]);
        results[i][j] = i === 0 ? 'saved-id' : 'protocol';
        assert.throws(() => verify({...observation, results}, ids, expected), {
          name: 'AssertionError', message: new RegExp(`${JSON.stringify(id)} ${operation}: got `),
        }, `${observation.context}: got no matching failure, want ${id} ${operation} mismatch`);
      }
    }
    console.log('observer rejected corrupt save and resume outcomes independently');
    process.exitCode = 1;
  }
} else {
  const {When, Then} = require('@cucumber/cucumber');
  const prefix = 'exec-antigravity-question-reject-control-chars: ';
  When(prefix + 'a bound Shape session and a bound saved checkpoint supply these JSON conversation IDs:',
    {timeout: 110000}, function (input) {
      this.ids = JSON.parse(input);
      this.observation = observe(this.ids);
    });
  Then(prefix + 'saving and resuming respectively produce these results in input order:', function (expected) {
    verify(this.observation, this.ids, JSON.parse(expected));
  });
}
