'use strict';
const fs = require('node:fs');
const path = require('node:path');
const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const {Given, When, Then, After} = require('@cucumber/cucumber');

const subject = 'TestRoundTokenTransport/short/never';

function rewrite(file, from, to) {
  const source = fs.readFileSync(file, 'utf8');
  assert.ok(source.includes(from), `cannot inject delay: ${file} has no ${from}`);
  fs.writeFileSync(file, source.replace(from, to));
}

function scratchPackage(world) {
  world.timingGuards = fs.mkdtempSync(path.join(process.cwd(), 'executor', '.timing-guards-'));
  fs.cpSync('executor/claudecode', world.timingGuards, {recursive: true});
  return world.timingGuards;
}

Given('the token transport child takes {int} seconds to start', function (seconds) {
  const dir = scratchPackage(this);
  rewrite(path.join(dir, 'fake_test.go'), 'func writeExecutable(', 'func writeExecutableUndelayed(');
  fs.writeFileSync(path.join(dir, 'delayed_start_test.go'), `package claudecode

import (
\t"os"
\t"strings"
\t"testing"
)

func writeExecutable(t testing.TB, path string, content []byte, mode os.FileMode) {
\tt.Helper()
\tdelayed := strings.Replace(string(content), "\\n", "\\nsleep ${seconds}\\n", 1)
\twriteExecutableUndelayed(t, path, []byte(delayed), mode)
}
`);
});

Given('the token transport round returns {int} seconds late', function (seconds) {
  const dir = scratchPackage(this);
  rewrite(path.join(dir, 'session.go'), 'func (s *session) Round(', 'func (s *session) roundUndelayed(');
  fs.writeFileSync(path.join(dir, 'delayed_round.go'), `package claudecode

import (
\t"context"
\t"time"

\t"github.com/KogenAI/kogen-executor/executor"
)

func (s *session) Round(ctx context.Context, in executor.Input) (executor.RoundResult, error) {
\tresult, err := s.roundUndelayed(ctx, in)
\ttime.Sleep(${seconds} * time.Second)
\treturn result, err
}
`);
});

When('the token transport check for a child that never reads is run', {timeout: 240000}, function () {
  const pattern = subject.split('/').map(part => `^${part}$`).join('/');
  const run = spawnSync('go', ['test', '-count=1', '-v', '-timeout=120s', '-run', pattern, './executor/' + path.basename(this.timingGuards)], {
    encoding: 'utf8',
    timeout: 220000,
    env: {...process.env, GOFLAGS: '-trimpath'},
  });
  this.timingGuardsRun = {status: run.status, output: `${run.error || ''}${run.stdout || ''}${run.stderr || ''}`};
  assert.ok(this.timingGuardsRun.output.includes(`=== RUN   ${subject}`), `check did not run\n${this.timingGuardsRun.output}`);
});

Then('the check passes', function () {
  const {status, output} = this.timingGuardsRun;
  assert.equal(status, 0, output);
  assert.ok(output.includes(`--- PASS: ${subject} (`), output);
});

Then('the check fails reporting {string}', function (reason) {
  const {status, output} = this.timingGuardsRun;
  assert.notEqual(status, 0, output);
  assert.ok(output.includes(`--- FAIL: ${subject} (`), output);
  assert.ok(output.includes(reason), output);
});

After(function () {
  if (this.timingGuards) fs.rmSync(this.timingGuards, {recursive: true, force: true});
});
