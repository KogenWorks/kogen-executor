'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const {Then} = require('@cucumber/cucumber');
const ROOT = path.resolve(__dirname, '../..');
const PREFIX = 'executor-redact-quoted-auth-credential: ';

const STUB = `package main

const redactMark = "[redacted]"

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }

type session struct{ a *struct{ opts struct{ Env []string } } }
`;

const DRIVER = `package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	var in []string
	if err := json.Unmarshal([]byte(os.Args[1]), &in); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	out := []string{}
	for _, s := range in {
		out = append(out, redactSecrets(s, nil))
	}
	json.NewEncoder(os.Stdout).Encode(out)
}
`;

let binary;

function buildDriver() {
  if (binary) return binary;
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'redact-auth-credential-'));
  process.on('exit', () => fs.rmSync(dir, {recursive: true, force: true}));
  fs.writeFileSync(path.join(dir, 'go.mod'), 'module redactdriver\n\ngo 1.27\n');
  const source = fs.readFileSync(path.join(ROOT, 'executor/claudecode/arguments.go'), 'utf8');
  fs.writeFileSync(path.join(dir, 'arguments.go'), source.replace(/^package claudecode$/m, 'package main'));
  fs.writeFileSync(path.join(dir, 'stub.go'), STUB);
  fs.writeFileSync(path.join(dir, 'main.go'), DRIVER);
  const out = path.join(dir, 'driver');
  const compiled = spawnSync('go', ['build', '-o', out, '.'], {cwd: dir, encoding: 'utf8'});
  assert.equal(compiled.status, 0, `go build of the redactSecrets driver failed: ${compiled.error || ''}\n${compiled.stdout}${compiled.stderr}`);
  binary = out;
  return binary;
}

Then(PREFIX + 'redacting each input gives its expected output:', {timeout: -1}, function (table) {
  const rows = table.hashes();
  assert.ok(rows.length > 0, 'the table has no rows');
  const run = spawnSync(buildDriver(), [JSON.stringify(rows.map((r) => r.input))], {encoding: 'utf8'});
  assert.equal(run.error, undefined, `redactSecrets driver did not run: ${run.error}`);
  assert.equal(run.status, 0, `redactSecrets driver exited ${run.status}:\n${run.stdout}${run.stderr}`);
  const got = JSON.parse(run.stdout);
  const failures = [];
  rows.forEach((r, i) => {
    if (got[i] !== r.want) failures.push(`${JSON.stringify(r.input)}: got ${JSON.stringify(got[i])}, want ${JSON.stringify(r.want)}`);
  });
  assert.equal(failures.length, 0, `${failures.length} of ${rows.length} inputs were not redacted as expected:\n${failures.join('\n')}`);
});
