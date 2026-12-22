'use strict';
const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {After, Given, When, Then} = require('@cucumber/cucumber');
const P = 'agent-failure-names-its-cause: ';

const SCRIPT = `#!/bin/sh
if [ "$1" = --version ]; then echo 1.2; exit 0; fi
here=$(dirname "$0")
cat >/dev/null
cat "$here/stdout"
if [ -e "$here/child" ]; then
  sleep 60 </dev/null >/dev/null &
  echo $! >"$here/child"
fi
if [ -e "$here/flood" ]; then
  cat "$here/flood" >&2
  : >"$here/flooded"
  while [ ! -e "$here/measured" ]; do sleep 0.02; done
fi
cat "$here/stderr" >&2
exit "$(cat "$here/status")"
`;

function tempDir(world) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-cause-'));
  (world.dirs ||= []).push(dir);
  return dir;
}

function build(world) {
  if (world.driver) return;
  world.driver = path.join(tempDir(world), 'driver');
  const r = spawnSync('go', ['build', '-o', world.driver, './features/steps/agent-failure-names-its-cause__driver'], {encoding: 'utf8', timeout: 100000});
  assert.equal(r.status, 0, `go build of the driver: ${r.error || r.status}\n${r.stderr}`);
}

function round(world, format, {result = '', stderr = '', status, flood = '', child = false}) {
  const dir = tempDir(world);
  fs.writeFileSync(path.join(dir, 'agy'), SCRIPT, {mode: 0o755});
  fs.writeFileSync(path.join(dir, 'stdout'), result && `{"event":"result","result":${result}}\n`);
  fs.writeFileSync(path.join(dir, 'stderr'), stderr);
  fs.writeFileSync(path.join(dir, 'status'), String(status));
  if (flood) fs.writeFileSync(path.join(dir, 'flood'), flood);
  if (child) fs.writeFileSync(path.join(dir, 'child'), '');
  const args = [format, dir];
  if (flood) args.push('measure');
  const r = spawnSync(world.driver, args, {
    encoding: 'utf8', timeout: 40000,
    env: {...process.env, PATH: `${dir}${path.delimiter}${process.env.PATH}`},
  });
  if (child) {
    const pid = Number(fs.readFileSync(path.join(dir, 'child'), 'utf8'));
    try { if (pid > 0) process.kill(pid); } catch (err) { if (err.code !== 'ESRCH') throw err; }
  }
  assert.equal(r.status, 0, `${format} round driver: ${r.error || r.status}\n${r.stderr}`);
  return JSON.parse(r.stdout);
}

function same(got, want, label) {
  assert.deepEqual(got, want, `${label}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
}

After(function () {
  for (const dir of this.dirs || []) fs.rmSync(dir, {recursive: true, force: true});
});

Given(P + 'agy writes these lines to standard error:', function (text) {
  this.agy = {...this.agy, stderr: `${text}\n`};
});

Given(P + 'agy emits this result:', function (result) {
  this.agy = {...this.agy, result: result.replaceAll('\n', ' ')};
});

Given(P + 'agy first writes {int} MB to standard error', function (mb) {
  this.agy = {...this.agy, flood: 'progress 0123456789 abcdefghijkl\n'.repeat(mb * 32768)};
});

Given(P + 'agy leaves a child running that holds standard error open', function () {
  this.agy = {...this.agy, child: true};
});

When(P + 'a {word} round runs and agy exits {int}', {timeout: 115000}, function (format, status) {
  build(this);
  this.report = round(this, format, {...this.agy, status});
});

Then(P + 'the error is {string} with the detail {string}', function (error, detail) {
  same(this.report.error, error, 'error');
  same(this.report.detail, detail, 'detail');
});

Then(P + 'the error is {string} and its detail ends with {string}', function (error, end) {
  same(this.report.error, error, 'error');
  assert.ok(this.report.detail.endsWith(end), `detail: got ${JSON.stringify(this.report.detail)}, want it to end with ${JSON.stringify(end)}`);
});

Then(P + 'the detail contains {string}', function (text) {
  assert.ok(this.report.detail.includes(text), `detail: got ${JSON.stringify(this.report.detail)}, want it to contain ${JSON.stringify(text)}`);
});

Then(P + 'the detail does not contain {string}', function (text) {
  assert.ok(!this.report.detail.includes(text), `detail: got ${JSON.stringify(this.report.detail)}, want it without ${JSON.stringify(text)}`);
});

Then(P + 'the program did not hold the whole output in memory while agy was still running', function () {
  const got = this.report.held_bytes;
  assert.notEqual(got, -1, 'held memory: agy did not finish writing its output');
  const written = this.agy.flood.length;
  assert.ok(got < written, `held memory: got ${got} bytes more than before the round, want less than the ${written} bytes agy wrote`);
});

Then(P + 'the message after {string} is one line of at most {int} characters without control characters', function (prefix, limit) {
  const {detail} = this.report;
  assert.ok(detail.startsWith(prefix), `detail: got ${JSON.stringify(detail)}, want it to start with ${JSON.stringify(prefix)}`);
  const message = detail.slice(prefix.length);
  assert.ok(!/\p{Cc}/u.test(message), `message: got ${JSON.stringify(message)}, want no control characters`);
  assert.ok([...message].length <= limit, `message: got ${[...message].length} characters, want at most ${limit}`);
});

Then(P + 'the failed round reports {int} input tokens', function (input) {
  same(this.report.usage.input, input, 'usage input');
  same(this.report.events.filter((e) => e.event === 'executor_round_failed').map((e) => e.usage.input), [input], 'executor_round_failed usage input');
});

Then(P + 'streamed rounds end like this:', {timeout: 115000}, function (table) {
  build(this);
  const rows = table.hashes();
  const got = rows.map((row) => {
    const report = round(this, 'streamed', {result: row.result, stderr: row.stderr && `${row.stderr}\n`, status: row.exit});
    assert.ok(!row.stderr || !JSON.stringify(report.events).includes(row.stderr), `events: got ${JSON.stringify(report.events)}, want no standard error output`);
    return {...row, error: report.error, detail: report.detail};
  });
  same(got, rows, 'rounds');
});
