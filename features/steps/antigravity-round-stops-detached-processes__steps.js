'use strict';
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const {When, Then, AfterAll} = require('@cucumber/cucumber');

const P = 'antigravity-round-stops-detached-processes: ';
const DRIVER = './features/steps/antigravity-round-stops-detached-processes__driver';
let dir = null;
let binary = null;

AfterAll(function () {
  if (dir) fs.rmSync(dir, {recursive: true, force: true});
});

function driver() {
  if (binary) return binary;
  dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agdrv-'));
  const out = path.join(dir, 'driver');
  const built = spawnSync('go', ['build', '-o', out, DRIVER], {encoding: 'utf8', timeout: 90000});
  assert.equal(built.status, 0, `go build ${DRIVER} failed:\n${built.stdout}${built.stderr}`);
  binary = out;
  return binary;
}

function report(world) {
  assert.ok(world.agRound, 'no round has run');
  return world.agRound;
}

function shown(r) {
  return JSON.stringify(r);
}

When(P + 'a round with a {string} child ends by {string}', {timeout: 115000}, function (state, ending) {
  const run = spawnSync(driver(), [ending, state], {encoding: 'utf8', timeout: 90000});
  assert.equal(run.status, 0, `driver ${ending} ${state} exited ${run.status}:\n${run.stdout}${run.stderr}${run.error || ''}`);
  this.agRound = JSON.parse(run.stdout);
});

Then(P + 'the round fails with reason {string} and a message containing {string}', function (reason, message) {
  const r = report(this);
  assert.equal(r.reason, reason, shown(r));
  assert.ok(r.message.includes(message), shown(r));
});

Then(P + 'the round returns a successful result', function () {
  const r = report(this);
  assert.equal(r.message, '', shown(r));
  assert.equal(r.ending, 'finish', shown(r));
});

Then(P + 'the child and every process it started are gone when the round returns', function () {
  const r = report(this);
  assert.deepEqual(r.alive, [], `still alive after the round returned: ${shown(r)}`);
});

Then(P + 'the process the round did not start is still running', function () {
  const r = report(this);
  assert.equal(r.unrelatedAlive, true, shown(r));
});

Then(P + 'an event of the round names the child\'s process id, its command and its stopped state', function () {
  const r = report(this);
  assert.equal(r.namedStopped, true, `no event names the stopped child: ${shown(r)}`);
});

Then(P + 'every live descendant of the program is recorded with its process id, parent id, process group, session and command', function () {
  const r = report(this);
  assert.deepEqual(r.unrecorded, [], `descendants without a full record: ${shown(r)}`);
});

Then(P + 'the descendants are recorded before they are ended', function () {
  const r = report(this);
  assert.equal(r.recordedBeforeEnd, true, `no record, or a record that arrived after its processes were ended: ${shown(r)}`);
});

Then(P + 'the record of a stopped descendant names its wait channel where the system gives one', function () {
  const r = report(this);
  if (r.waitChannel !== '') assert.equal(r.waitChannelRecorded, true, `wait channel missing: ${shown(r)}`);
});

Then(P + 'no event of the round holds a credential from a descendant\'s command line', function () {
  const r = report(this);
  assert.deepEqual(r.leaked, [], `credentials in events: ${shown(r)}`);
});
