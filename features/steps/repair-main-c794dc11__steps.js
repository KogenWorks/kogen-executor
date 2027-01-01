const assert = require('node:assert');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { spawnSync } = require('node:child_process');
const { Given, When, Then } = require('@cucumber/cucumber');

const probeName = 'TestRepairMainC794InstallWaitsForForks';

const probe = `package clauderuntime_test

import (
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/KogenAI/kogen-executor/executor/claudecode"
	"github.com/KogenAI/kogen-executor/testkit/clauderuntime"
)

func ${probeName}(t *testing.T) {
	size, ok := claudecode.RuntimeSize()
	if !ok {
		t.Fatal("got an unsupported platform, want a pinned runtime size")
	}
	home, state := t.TempDir(), t.TempDir()
	path := claudecode.RuntimePath(home)
	done := make(chan struct{})
	syscall.ForkLock.Lock()
	go func() {
		defer close(done)
		clauderuntime.Install(t, clauderuntime.Options{Home: home, State: state})
	}()
	time.Sleep(2 * time.Second)
	_, during := os.Lstat(path)
	syscall.ForkLock.Unlock()
	<-done
	if !os.IsNotExist(during) {
		t.Errorf("runtime during a fork: got stat error %v, want the file not yet written", during)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != size || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("installed runtime: got size %d mode %v, want size %d and owner-executable", info.Size(), info.Mode(), size)
	}
}
`;

Given('repair-main-c794dc11: the shared fake Claude runtime installer', function () {
  assert.ok(fs.existsSync('testkit/clauderuntime/fixture.go'), 'got no testkit/clauderuntime/fixture.go, want it present');
});

When('repair-main-c794dc11: it installs a runtime while a process fork is in progress', { timeout: 110000 }, function () {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'repair-main-c794dc11-'));
  try {
    const source = path.join(dir, 'probe_test.go');
    fs.writeFileSync(source, probe);
    const root = fs.realpathSync(process.cwd());
    const target = path.join(root, 'testkit', 'clauderuntime', 'repair_main_c794dc11_probe_test.go');
    const overlay = path.join(dir, 'overlay.json');
    fs.writeFileSync(overlay, JSON.stringify({ Replace: { [target]: source } }));
    const run = spawnSync('go', ['test', '-count=1', '-v', '-overlay', overlay, '-run', `^${probeName}$`, './testkit/clauderuntime'], {
      cwd: root,
      encoding: 'utf8',
      env: { ...process.env, PWD: root, GOFLAGS: '-trimpath' },
      timeout: 100000,
    });
    this.repairMainRun = { status: run.status, output: `${run.stdout}${run.stderr}${run.error || ''}` };
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

Then('repair-main-c794dc11: the executable is written only after the fork finishes, at the pinned size', function () {
  const { status, output } = this.repairMainRun;
  assert.ok(
    status === 0 && output.includes(`--- PASS: ${probeName}`),
    `go test -run ${probeName} ./testkit/clauderuntime: got exit ${status}, want a pass of ${probeName}\n${output}`,
  );
});
