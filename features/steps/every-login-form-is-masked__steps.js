'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const ROOT = path.resolve(__dirname, '../..');
const PKG = './executor/claudecode';
const TEST = 'TestEveryLoginFormDriver';

// The driver is added with `go test -overlay`: nothing is written in the checkout.
const DRIVER = `package claudecode

import (
	"encoding/json"
	"os"
	"testing"
)

func TestEveryLoginFormDriver(t *testing.T) {
	data, err := os.ReadFile(os.Getenv("LOGIN_FORMS_INPUT"))
	if err != nil {
		t.Fatal(err)
	}
	var commands []string
	if err := json.Unmarshal(data, &commands); err != nil {
		t.Fatal(err)
	}
	results := make([][2]string, len(commands))
	for i, command := range commands {
		results[i] = [2]string{redactSecrets(command, nil), RedactSecrets(command, nil)}
	}
	if data, err = json.Marshal(results); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("LOGIN_FORMS_OUTPUT"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}
`;

let dir;

function run(command, args, env = {}) {
  const r = spawnSync(command, args, {cwd: ROOT, encoding: 'utf8', env: {...process.env, ...env}});
  assert.equal(r.status, 0, `${TEST} in ${PKG}: ${command} ${args.join(' ')} ended with ${r.status} ${r.error || ''}\n${r.stdout}${r.stderr}`);
}

function build() {
  if (dir) return;
  const made = fs.mkdtempSync(path.join(os.tmpdir(), 'login-forms-'));
  process.on('exit', () => fs.rmSync(made, {recursive: true, force: true}));
  fs.writeFileSync(path.join(made, 'driver_test.go'), DRIVER);
  fs.writeFileSync(path.join(made, 'overlay.json'), JSON.stringify({Replace: {
    [path.join(ROOT, 'executor/claudecode/zz_every_login_form_driver_test.go')]: path.join(made, 'driver_test.go'),
  }}));
  run('go', ['test', '-c', '-trimpath', '-overlay', path.join(made, 'overlay.json'), '-o', path.join(made, 'claudecode.test'), PKG]);
  dir = made;
}

// verify compares every row and reports all that differ, never only the first.
function verify(rows) {
  assert.ok(rows.length > 0, 'the table has no commands');
  build();
  const input = path.join(dir, 'input.json');
  const output = path.join(dir, 'output.json');
  fs.rmSync(output, {force: true});
  fs.writeFileSync(input, JSON.stringify(rows.map((row) => row.command)));
  run(path.join(dir, 'claudecode.test'), [`-test.run=^${TEST}$`], {LOGIN_FORMS_INPUT: input, LOGIN_FORMS_OUTPUT: output});
  assert.ok(fs.existsSync(output), `${TEST} in ${PKG} ran zero times: no output was written`);
  const results = JSON.parse(fs.readFileSync(output, 'utf8'));
  assert.equal(results.length, rows.length, `${TEST} in ${PKG}: got ${results.length} results, want ${rows.length}`);
  const wrong = [];
  rows.forEach((row, i) => ['redactSecrets', 'RedactSecrets'].forEach((name, j) => {
    if (results[i][j] !== row.summary) wrong.push(`${name}(${row.command})\n  got  ${results[i][j]}\n  want ${row.summary}`);
  }));
  assert.equal(wrong.length, 0, `${wrong.length} summaries differ:\n${wrong.join('\n')}`);
}

// The observer controls use only forms the unchanged code already renders.
function observer(mode) {
  const rows = [
    {command: 'curl --user=user:pass', summary: 'curl --user=user:[redacted]'},
    {command: 'curl -U "user:pa\\"ss word" tail', summary: 'curl -U "user:[redacted]" tail'},
    {command: 'curl -HUser-Agent:my\\ agent https://example.com', summary: 'curl -HUser-Agent:my\\ agent https://example.com'},
  ];
  verify(rows);
  if (mode === 'good') {
    console.log('observer accepted');
    return;
  }
  rows.forEach((row, i) => {
    const mutated = rows.map((r, j) => (i === j ? {...r, summary: `${r.summary} `} : r));
    assert.throws(() => verify(mutated), /^AssertionError.*: 2 summaries differ/);
  });
  console.log('observer rejected each wrong summary');
  process.exitCode = 1;
}

if (require.main === module) {
  observer(process.argv[2]);
} else {
  const {Then} = require('@cucumber/cucumber');
  Then('every-login-form-is-masked: the command summaries are exactly:', {timeout: 120000}, function (table) {
    verify(table.hashes());
  });
}
