'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const ROOT = path.resolve(__dirname, '../..');
const PREFIX = 'conformance-catch-misreported-token-counts: ';
const DRIVER = path.join(__dirname, 'conformance-catch-misreported-token-counts__driver/main.go');

const EXTRA_SCRIPTS = {
  'usage_zero_counts.json': {
    name: 'usage_zero_counts', only: '', needs: [],
    rounds: [{actions: [], end: 'finish', claim: 'done', usage: {input: 0, cached: 0, output: 0}}],
    expect: {rounds: [{ending: 'finish', usage_state: 'complete'}]},
  },
  'usage_per_round.json': {
    name: 'usage_per_round', only: '', needs: [],
    rounds: [
      {actions: [], end: 'finish', claim: 'one', usage: {input: 10, cached: 4, output: 2}},
      {actions: [], end: 'finish', claim: 'two', usage: {input: 20, cached: 8, output: 6}},
    ],
    expect: {rounds: [
      {ending: 'finish', usage_state: 'complete'},
      {ending: 'finish', usage_state: 'complete'},
    ]},
  },
};

function copyGoSources(from, to) {
  fs.mkdirSync(to, {recursive: true});
  for (const name of fs.readdirSync(from)) {
    if (name.endsWith('.go') && !name.endsWith('_test.go')) {
      fs.copyFileSync(path.join(from, name), path.join(to, name));
    }
  }
}

let built;

function buildDriver() {
  if (built) return built;
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'conformance-usage-'));
  process.on('exit', () => fs.rmSync(dir, {recursive: true, force: true}));
  for (const name of ['go.mod', 'go.sum']) fs.copyFileSync(path.join(ROOT, name), path.join(dir, name));
  copyGoSources(path.join(ROOT, 'executor'), path.join(dir, 'executor'));
  const target = path.join(dir, 'executor/conformance');
  copyGoSources(path.join(ROOT, 'executor/conformance'), target);
  fs.cpSync(path.join(ROOT, 'executor/conformance/scripts'), path.join(target, 'scripts'), {recursive: true});
  for (const [file, script] of Object.entries(EXTRA_SCRIPTS)) {
    fs.writeFileSync(path.join(target, 'scripts', file), JSON.stringify(script));
  }
  fs.mkdirSync(path.join(dir, 'driver'));
  fs.copyFileSync(DRIVER, path.join(dir, 'driver/main.go'));
  const binary = path.join(dir, 'fake-executor');
  const compiled = spawnSync('go', ['build', '-o', binary, './driver'], {cwd: dir, encoding: 'utf8'});
  assert.equal(compiled.status, 0, `go build ./driver failed: ${compiled.error || ''}\n${compiled.stdout}${compiled.stderr}`);
  built = binary;
  return built;
}

function runConformance(script, rounds) {
  const binary = buildDriver();
  const run = spawnSync(binary, ['-test.v', '-test.run', `^Conformance$/^${script}$`], {
    encoding: 'utf8',
    env: {...process.env, FAKE_EXECUTOR_USAGE: JSON.stringify({[script]: rounds})},
  });
  assert.equal(run.error, undefined, `fake executor did not run: ${run.error}`);
  return {script, status: run.status, output: `${run.stdout}${run.stderr}`};
}

const FIELDS = /\b(input|cached|cache_write|cache write|output|reasoning)\b/g;

function offences(result) {
  const pairs = [];
  const unattributed = [];
  for (const line of result.output.split('\n')) {
    const m = /^\s+\S+\.go:\d+: (.*)$/.exec(line);
    if (!m) continue;
    const round = /\bround (\d+)\b/.exec(m[1]);
    const fields = [...m[1].matchAll(FIELDS)].map((f) => f[1].replace(' ', '_'));
    if (!round || fields.length === 0) {
      unattributed.push(m[1]);
      continue;
    }
    for (const field of fields) pairs.push(`round ${round[1]} ${field}`);
  }
  return {pairs: [...new Set(pairs)].sort(), unattributed};
}

function passes(result) {
  assert.equal(result.status, 0, `conformance run of ${result.script} failed:\n${result.output}`);
  assert.ok(result.output.includes(`--- PASS: Conformance/${result.script} `),
    `conformance run did not pass ${result.script}:\n${result.output}`);
}

function failsNaming(result, table) {
  assert.notEqual(result.status, 0, `conformance run of ${result.script} passed but must fail:\n${result.output}`);
  assert.ok(result.output.includes(`--- FAIL: Conformance/${result.script} `),
    `conformance run did not fail ${result.script}:\n${result.output}`);
  const want = [...new Set(table.map((r) => `round ${r.round} ${r.field}`))].sort();
  const got = offences(result);
  assert.deepEqual(got.unattributed, [], `failure lines naming no round and field:\n${result.output}`);
  assert.deepEqual(got.pairs, want, `offending round and fields:\n${result.output}`);
}

function table(...pairs) {
  return pairs.map(([round, field]) => ({round, field}));
}

// Qualify the final observer, the compiled fake executor and the output parser
// on outcomes the unchanged runner already produces, then reject mutated results.
function observer(mode) {
  const good = runConformance('usage_unknown', [{state: 'unknown'}]);
  const bad = runConformance('usage_cache_write', [{state: 'complete', input: 1010, cached: 700, cache_write: 299, output: 5}]);
  if (mode === 'good') {
    passes(good);
    failsNaming(bad, table([1, 'cache_write']));
    console.log('observer good');
    return;
  }
  assert.equal(mode, 'bad');
  const checks = [
    () => passes({...good, status: 1}),
    () => passes({...good, output: ''}),
    () => failsNaming({...bad, status: 0}, table([1, 'cache_write'])),
    () => failsNaming({...bad, output: bad.output.replace(/--- FAIL/g, '--- PASS')}, table([1, 'cache_write'])),
    () => failsNaming(bad, table([1, 'cache_write'], [1, 'cached'])),
    () => failsNaming(bad, table([2, 'cache_write'])),
    () => failsNaming(bad, table([1, 'input'])),
    () => failsNaming({...bad, output: bad.output.replace(/round 1/g, 'it')}, table([1, 'cache_write'])),
  ];
  for (const check of checks) assert.throws(check, assert.AssertionError);
  console.log('observer rejected bad controls');
  process.exitCode = 1;
}

if (require.main === module) {
  observer(process.argv[2]);
} else {
  const {When, Then} = require('@cucumber/cucumber');
  When(PREFIX + 'the shared conformance runner checks script {string} against a fake executor reporting these rounds:', {timeout: -1}, function (script, doc) {
    this.conformanceResult = runConformance(script, JSON.parse(doc));
  });
  Then(PREFIX + 'the conformance check passes', {timeout: -1}, function () {
    passes(this.conformanceResult);
  });
  Then(PREFIX + 'the conformance check fails naming exactly these rounds and fields:', {timeout: -1}, function (rows) {
    failsNaming(this.conformanceResult, rows.hashes());
  });
}
