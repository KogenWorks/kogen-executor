'use strict';
const assert = require('node:assert/strict');
const {execFileSync} = require('node:child_process');
const path = require('node:path');
const {isDeepStrictEqual} = require('node:util');

const root = path.resolve(__dirname, '../..');
const driver = './features/steps/exec-antigravity-nonstream-neg-zero-exp__driver';

function observe(stdout) {
  return JSON.parse(execFileSync('go', ['run', driver, stdout], {
    cwd: root, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'],
  }));
}

function verify(stdout, got, want) {
  assert.ok(isDeepStrictEqual(got, want), `agy stdout ${stdout}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
}

if (require.main === module) {
  const [, , stdout, expected] = process.argv;
  const got = observe(stdout);
  try {
    verify(stdout, got, JSON.parse(expected));
  } catch (err) {
    if (!(err instanceof assert.AssertionError)) throw err;
    console.error(err.message);
    process.exitCode = 1;
  }
} else {
  const {Given, When, Then} = require('@cucumber/cucumber');
  const prefix = 'exec-antigravity-nonstream-neg-zero-exp: ';
  Given(prefix + 'agy returns {string}', function (stdout) {
    this.stdout = stdout;
  });
  When(prefix + 'a schema-free Antigravity round runs', function () {
    this.outcome = observe(this.stdout);
  });
  Then(prefix + 'the round outcome is {string}', function (expected) {
    verify(this.stdout, this.outcome, JSON.parse(expected));
  });
}
