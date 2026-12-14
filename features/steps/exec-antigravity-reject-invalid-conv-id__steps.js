'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const {isDeepStrictEqual} = require('node:util');

const prefix = 'exec-antigravity-reject-invalid-conv-id: ';
const root = path.resolve(__dirname, '../..');
const pkg = './executor/antigravity';
const test = 'TestConversationIDAcceptance';
const marker = 'AGY_ID_REPORT ';

function observe(input) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-conversation-id-'));
  try {
    const overlay = path.join(dir, 'overlay.json');
    const destination = path.resolve(root, pkg, 'zz_conversation_id_acceptance_test.go');
    const source = path.join(__dirname, 'exec-antigravity-reject-invalid-conv-id__driver/observer_test.go.txt');
    fs.writeFileSync(overlay, JSON.stringify({Replace: {[destination]: source}}));
    const args = ['test', '-overlay', overlay, '-count=1', '-run', `^${test}$`, '-v', pkg];
    const result = spawnSync('go', args, {
      cwd: root, encoding: 'utf8', env: {...process.env, AGY_ID_OBSERVER_INPUT: JSON.stringify(input)},
    });
    const output = (result.stdout || '') + (result.stderr || '');
    const run = `go ${args.join(' ')} (${test}): got ${result.error || result.signal || result.status}\n${output}`;
    assert.equal(result.status, 0, `${run}\nwant exit 0`);
    assert.match(output, /^--- PASS: TestConversationIDAcceptance \(/m, `${run}\nwant ${test} to run and pass`);
    const records = output.split('\n').filter(line => line.startsWith(marker));
    assert.equal(records.length, 1, `${run}\nwant one report from ${test}`);
    return {run: `${test} in ${pkg} (go test exit ${result.status})`, rounds: JSON.parse(records[0].slice(marker.length))};
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

function verify(observation, expected) {
  const want = expected.rounds.map(([id, reason, conversation, totals]) => ({id, reason, conversation, totals, usage: expected.usage}));
  const got = observation.rounds;
  const errors = [];
  if (got.length !== want.length) errors.push(`round count: got ${got.length}, want ${want.length}`);
  for (const [i, round] of want.entries()) {
    for (const [field, value] of Object.entries(round)) {
      if (!isDeepStrictEqual(got[i]?.[field], value)) {
        errors.push(`${JSON.stringify(round.id)} ${field}: got ${JSON.stringify(got[i]?.[field])}, want ${JSON.stringify(value)}`);
      }
    }
  }
  assert.equal(errors.length, 0, `${observation.run}:\n${errors.join('\n')}`);
}

function controls(mode) {
  const counts = [30, 11, 5, 1];
  const fresh = observe({IDs: ['', 'conv-id'], Counts: counts});
  const freshExpected = {
    usage: [30, 11, 5, 1, 'complete', 'harness'],
    rounds: [['', 'protocol', '', [null, null, null, null]], ['conv-id', null, 'conv-id', [30, 11, 5, 1]]],
  };
  const prior = {ID: 'conv-id', Counts: [20, 7, 3, 0]};
  const later = observe({IDs: ['-flag', 'conv-id'], Prior: prior, Counts: counts});
  const laterExpected = {
    usage: [10, 4, 2, 1, 'complete', 'harness'],
    rounds: [['-flag', 'protocol', 'conv-id', [20, 7, 3, 0]], ['conv-id', null, 'conv-id', [30, 11, 5, 1]]],
  };
  verify(fresh, freshExpected);
  verify(later, laterExpected);
  if (mode === 'good') {
    console.log('observer accepted real fresh and continued rounds');
    return;
  }
  assert.equal(mode, 'bad');
  for (const [field, value] of Object.entries({reason: null, conversation: '-flag', totals: counts, usage: counts})) {
    const corrupted = {...later, rounds: later.rounds.map((round, i) => i ? round : {...round, [field]: value})};
    assert.throws(() => verify(corrupted, laterExpected), {name: 'AssertionError', message: new RegExp(`"-flag" ${field}: got `)});
  }
  console.log('observer rejected corrupt reason, conversation, totals and usage independently');
  process.exitCode = 1;
}

if (require.main === module) {
  controls(process.argv[2]);
} else {
  const {Given, When, Then} = require('@cucumber/cucumber');
  Given(prefix + 'each session starts fresh', function () {
    this.prior = null;
  });
  Given(prefix + 'each session has accepted conversation {string} with cumulative counters {int} {int} {int} {int}', function (id, input, output, cached, thinking) {
    this.prior = {ID: id, Counts: [input, output, cached, thinking]};
  });
  When(prefix + 'agy returns each of these JSON conversation IDs with cumulative counters {int} {int} {int} {int}:',
    {timeout: 110000}, function (input, output, cached, thinking, ids) {
      this.observation = observe({IDs: JSON.parse(ids), Counts: [input, output, cached, thinking], Prior: this.prior});
    });
  Then(prefix + 'the rounds report these reasons and states:', function (expected) {
    verify(this.observation, JSON.parse(expected));
  });
}
