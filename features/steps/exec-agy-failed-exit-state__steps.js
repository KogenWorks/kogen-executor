'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const {Given, When, Then} = require('@cucumber/cucumber');
const P = 'exec-agy-failed-exit-state: ';
const test = 'TestFailedExitAcceptance';

Given(P + 'the session has a successful round with this event:', function (prior) {
  this.prior = prior;
});

Given(P + 'fake agy prints this event and exits with status {int}:', function (status, result) {
  this.status = String(status);
  this.result = result;
});

When(P + 'the streamed Shape round runs', {timeout: 110000}, function () {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-failed-exit-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const source = path.resolve('features/steps/exec-agy-failed-exit-state__driver/driver_test.go.txt');
    const destination = path.resolve('executor/antigravity/zz_failed_exit_acceptance_test.go');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {[destination]: source}}));
    const command = ['test', '-overlay', overlay, '-count=1', '-run', `^${test}$`, '-v', './executor/antigravity'];
    const r = spawnSync('go', command, {
      encoding: 'utf8', timeout: 105000,
      env: {...process.env, AGY_OBS_PRIOR: this.prior || '', AGY_OBS_RESULT: this.result, AGY_OBS_EXIT: this.status},
    });
    const output = (r.stdout || '') + (r.stderr || '');
    const outcome = `go ${command.join(' ')}: got ${r.error || r.status}\n${output}`;
    assert.equal(r.status, 0, `${outcome}\nwant exit 0 for ${test}`);
    assert.match(output, /^--- PASS: TestFailedExitAcceptance \(/m, `${outcome}\nwant ${test} to run and pass`);
    const prefix = 'AGY_FAILED_EXIT_REPORT ';
    const reports = output.split('\n').filter((line) => line.startsWith(prefix));
    assert.equal(reports.length, 1, `${outcome}\nwant one report from ${test}`);
    this.report = JSON.parse(reports[0].slice(prefix.length));
    this.observerRun = `${test} in ./executor/antigravity (go test exit ${r.status})`;
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
});

function expect(run, label, got, want) {
  assert.deepEqual(got, want, `${run}: ${label}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
}

Then(P + 'the round fails without accepting a submission', function () {
  expect(this.observerRun, 'round', this.report.round, {reason: 'failed', has_submission: false, same_handle: true});
});

Then(P + 'the conversation is {string}', function (conversation) {
  expect(this.observerRun, 'conversation', this.report.conversation, conversation);
});

Then(P + 'the totals are:', function (totals) {
  expect(this.observerRun, 'totals', this.report.totals, JSON.parse(totals));
});

Then(P + 'QuestionCheckpoint fails without checkpoint data', function () {
  expect(this.observerRun, 'checkpoint', this.report.checkpoint, {reason: 'protocol', has_data: false});
});

Then(P + 'the failure reports this usage:', function (usage) {
  expect(this.observerRun, 'usage', this.report.usage, JSON.parse(usage));
});

Then(P + 'exactly one executor_round_failed event carries the reported usage', function () {
  expect(this.observerRun, 'failure events', this.report.events, [{
    event: 'executor_round_failed', role: 'shape', executor: 'antigravity',
    usage: this.report.usage, session_id: this.report.session_id,
  }]);
});
