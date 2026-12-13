'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const ROOT = path.resolve(__dirname, '../..');
const PREFIX = 'mask-escaped-header-and-cookie-values: ';
const MARKER = 'LOGGED:';

const DRIVER = `package claudecode

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

func TestLoggedCommandDriver(t *testing.T) {
	logged := toolArguments(map[string]any{"command": os.Getenv("LOGGED_COMMAND")}, nil).(map[string]any)["command"]
	out, err := json.Marshal(logged)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("${MARKER}%s\\n", out)
}
`;

function copyGoSources(from, to) {
  fs.cpSync(from, to, {
    recursive: true,
    filter: (src) => {
      const name = path.basename(src);
      if (fs.statSync(src).isDirectory()) return !['.git', '.kogen', 'features', 'docs'].includes(name);
      return !name.endsWith('_test.go');
    },
  });
}

let built;

function buildDriver() {
  if (built) return built;
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'mask-escaped-'));
  process.on('exit', () => fs.rmSync(dir, {recursive: true, force: true}));
  copyGoSources(ROOT, dir);
  fs.writeFileSync(path.join(dir, 'executor/claudecode/logged_command_driver_test.go'), DRIVER);
  const binary = path.join(dir, 'claudecode.test');
  const compiled = spawnSync('go', ['test', '-c', '-o', binary, './executor/claudecode'], {cwd: dir, encoding: 'utf8'});
  assert.equal(compiled.status, 0, `go test -c ./executor/claudecode failed: ${compiled.error || ''}\n${compiled.stdout}${compiled.stderr}`);
  built = binary;
  return built;
}

function logged(command) {
  const binary = buildDriver();
  const run = spawnSync(binary, ['-test.run', '^TestLoggedCommandDriver$', '-test.timeout', '0'], {
    encoding: 'utf8',
    env: {...process.env, LOGGED_COMMAND: command},
  });
  assert.equal(run.error, undefined, `logged-command driver did not run: ${run.error}`);
  const output = `${run.stdout}${run.stderr}`;
  assert.equal(run.status, 0, `logged-command driver failed for ${JSON.stringify(command)}:\n${output}`);
  const line = run.stdout.split('\n').find((l) => l.startsWith(MARKER));
  assert.ok(line, `logged-command driver printed no ${MARKER} line for ${JSON.stringify(command)}:\n${output}`);
  return JSON.parse(line.slice(MARKER.length));
}

function assertLogged(command, want) {
  assert.equal(logged(command), want, `logged form of ${JSON.stringify(command)}`);
}

// Qualify the final observer on commands the unchanged code already renders,
// then reject mutated expectations.
function observer(mode) {
  const command = 'curl --user admin:fixtureTail h';
  const want = 'curl --user admin:[redacted] h';
  if (mode === 'good') {
    assertLogged(command, want);
    assertLogged('curl --header "Content-Type: text/plain" h', 'curl --header "Content-Type: text/plain" h');
    console.log('observer good');
    return;
  }
  assert.equal(mode, 'bad');
  const checks = [
    () => assertLogged(command, 'curl --user admin:fixtureTail h'),
    () => assertLogged(command, 'curl --user [redacted] h'),
    () => assertLogged(command, 'curl --user admin:[redacted]h'),
    () => assertLogged('curl --header "Content-Type: text/plain" h', 'curl --header "Content-Type: [redacted]" h'),
  ];
  for (const check of checks) assert.throws(check, assert.AssertionError);
  console.log('observer rejected bad controls');
  process.exitCode = 1;
}

if (require.main === module) {
  observer(process.argv[2]);
} else {
  const {When, Then} = require('@cucumber/cucumber');
  When(PREFIX + 'the Claude tool command is logged:', {timeout: -1}, function (doc) {
    this.command = doc;
    this.loggedCommand = logged(doc);
  });
  Then(PREFIX + 'the logged command is exactly:', {timeout: -1}, function (doc) {
    assert.equal(this.loggedCommand, doc, `logged form of ${JSON.stringify(this.command)}`);
  });
}
