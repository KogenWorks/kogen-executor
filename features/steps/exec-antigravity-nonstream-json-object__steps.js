'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const prefix = 'exec-antigravity-nonstream-json-object: ';
const root = path.resolve(__dirname, '../..');
const driver = './features/steps/exec-antigravity-nonstream-json-object__driver';

function run(command, args, env, timeout) {
  const result = spawnSync(command, args, {cwd: root, env, timeout, encoding: 'utf8'});
  assert.equal(result.status, 0,
    `${command} ${args.join(' ')}: got ${result.error || result.signal || result.status}, want exit 0\n${result.stdout || ''}${result.stderr || ''}`);
  return result.stdout;
}

function observe(fixtures) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-json-observer-'));
  try {
    const binary = path.join(dir, 'round');
    run('go', ['build', '-o', binary, driver], process.env, 90000);
    return fixtures.map(({role, stdout}) => ({role, stdout, result: JSON.parse(run(binary, [role], {
      ...process.env, AGY_OBSERVER_OUTPUT: stdout,
    }, 3000))}));
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

function rejected(rounds, reason) {
  const got = rounds.map(({role, stdout, result}) => ({role, stdout, error: result.error}));
  const want = rounds.map(({role, stdout}) => ({role, stdout, error: {class: 'executor', reason}}));
  assert.deepEqual(got, want, `round errors: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
}

function accepted([{role, stdout, result}], expected) {
  const {input, cached, output, state, source} = result.usage;
  const got = {error: result.error, ending: result.ending, usage: {input, cached, output, state, source}};
  const want = {error: null, ...expected};
  assert.deepEqual(got, want, `${role} stdout ${stdout}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
}

function controls(mode) {
  const [malformed, empty, complete] = observe([
    {role: 'review', stdout: '{} extra'},
    {role: 'build', stdout: '{}'},
    {role: 'review', stdout: '{"ending":"no_call","usage":{"input":1,"cached":2,"output":3}}'},
  ]);
  const defaults = {ending: 'finish', usage: {input: null, cached: null, output: null, state: 'unknown', source: 'none'}};
  const parsed = {ending: 'no_call', usage: {input: 1, cached: 2, output: 3, state: 'complete', source: 'harness'}};
  if (mode === 'good') {
    rejected([malformed], 'protocol');
    accepted([empty], defaults);
    accepted([complete], parsed);
    console.log('observer accepted known-good outcomes');
    return;
  }
  assert.equal(mode, 'bad');
  assert.throws(() => rejected([empty], 'protocol'), assert.AssertionError);
  assert.throws(() => accepted([malformed], defaults), assert.AssertionError);
  assert.throws(() => accepted([complete], {...parsed, ending: 'finish'}), assert.AssertionError);
  for (const [field, value] of Object.entries(defaults.usage)) {
    assert.throws(() => accepted([complete], {...parsed, usage: {...parsed.usage, [field]: value}}), assert.AssertionError);
  }
  console.log('observer rejected known-bad outcomes');
  process.exitCode = 1;
}

if (require.main === module) {
  controls(process.argv[2]);
} else {
  const {Given, When, Then} = require('@cucumber/cucumber');
  Given(prefix + 'agy exits successfully for these independent schema-free rounds', function (table) {
    this.agyJSONFixtures = table.hashes();
  });
  Given(prefix + 'agy exits successfully for this schema-free {word} round with stdout:', function (role, stdout) {
    this.agyJSONFixtures = [{role, stdout}];
  });
  When(prefix + 'the Antigravity rounds run', {timeout: 110000}, function () {
    this.agyJSONRounds = observe(this.agyJSONFixtures);
  });
  Then(prefix + 'every round returns executor reason {string}', function (reason) {
    rejected(this.agyJSONRounds, reason);
  });
  Then(prefix + 'the round succeeds with this ending and usage:', function (expected) {
    accepted(this.agyJSONRounds, JSON.parse(expected));
  });
}
