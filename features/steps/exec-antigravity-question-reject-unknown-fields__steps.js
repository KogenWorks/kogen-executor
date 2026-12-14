'use strict';
const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const slug = 'exec-antigravity-question-reject-unknown-fields';
const root = path.resolve(__dirname, '../..');
const pkg = './executor/antigravity';
const test = 'TestObserveShapeQuestionCheckpointJSON';
const marker = 'CHECKPOINT_RESUME_RESULTS ';

function observe(cases) {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'question-json-'));
  try {
    const overlay = path.join(tmp, 'overlay.json');
    const filename = path.resolve(root, pkg, 'zz_observe_question_checkpoint_json_test.go');
    const driver = path.join(__dirname, `${slug}__driver/checkpoint_test.go.txt`);
    fs.writeFileSync(overlay, JSON.stringify({Replace: {[filename]: driver}}));
    const run = spawnSync('go', ['test', '-json', '-count=1', '-overlay', overlay, '-run', `^${test}$`, pkg], {
      cwd: root, encoding: 'utf8',
      env: {...process.env, CHECKPOINT_OBSERVER_CASES: JSON.stringify(cases.map(({change, data}) => ({change, data})))},
    });
    const context = `go test ${pkg} ${test}: got ${run.error || run.signal || `exit ${run.status}`}`;
    assert.equal(run.status, 0, `${context}; want exit 0\n${run.stdout}\n${run.stderr}`);
    const lines = run.stdout.trim().split('\n').map(line => JSON.parse(line)).filter(e => e.Test === test);
    assert.equal(lines.filter(e => e.Action === 'pass').length, 1, `${context}; want one named test pass\n${run.stdout}`);
    const reports = lines.filter(e => e.Action === 'output' && e.Output.startsWith(marker));
    assert.equal(reports.length, 1, `${context}; want one named test report\n${run.stdout}`);
    return {context, results: JSON.parse(reports[0].Output.slice(marker.length))};
  } finally {
    fs.rmSync(tmp, {recursive: true, force: true});
  }
}

function verify({context, results}, cases) {
  const failures = [];
  if (results.length !== cases.length) failures.push(`got ${results.length} results; want ${cases.length}`);
  cases.forEach(({change, data, session, reason, agy}, i) => {
    const want = [session, reason, agy];
    if (JSON.stringify(results[i]) !== JSON.stringify(want)) {
      failures.push(`${change} ${JSON.stringify(data)}: got ${JSON.stringify(results[i])}; want ${JSON.stringify(want)} (session, reason, agy)`);
    }
  });
  assert.equal(failures.length, 0, `${context}\n${failures.join('\n')}`);
}

if (require.main === module) {
  const cases = [
    {change: 'unchanged', data: '', session: 'original handle', reason: 'none', agy: 'yes'},
    {change: 'trailing', data: '{}', session: 'nil', reason: 'protocol', agy: 'no'},
  ];
  const observation = observe(cases);
  verify(observation, cases);
  if (process.argv[2] === 'good') {
    console.log('observer accepted real checkpoint outcomes');
  } else {
    assert.equal(process.argv[2], 'bad', 'observer mode: want good or bad');
    for (const i of [0, 1]) {
      for (const j of [0, 1, 2]) {
        const results = observation.results.map(row => [...row]);
        results[i][j] = results[1 - i][j];
        assert.throws(() => verify({...observation, results}, cases), {name: 'AssertionError', message: new RegExp(`${cases[i].change} .*: got `)});
      }
    }
    console.log('observer rejected independently corrupted checkpoint outcomes');
    process.exitCode = 1;
  }
} else {
  const {When, Then} = require('@cucumber/cucumber');
  When(`${slug}: Shape resumes checkpoints with these changes to freshly saved bytes:`, {timeout: 110000}, function (table) {
    this.cases = table.hashes();
    this.observation = observe(this.cases);
  });
  Then(`${slug}: each resume returns the listed session and error reason with the listed agy invocation status`, function () {
    verify(this.observation, this.cases);
  });
}
