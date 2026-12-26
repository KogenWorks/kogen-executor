const { Then } = require('@cucumber/cucumber')
const assert = require('node:assert')
const { spawnSync } = require('node:child_process')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')

// The probe is added to the claudecode test package with go test -overlay, so the checkout is
// not written. It calls only the helpers that writers use today.
const probe = String.raw`package claudecode

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func probeFiles(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Name() == "claude" && !d.IsDir() {
			found = append(found, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func probeFinished(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("got: the write never finished after the fork lock was released; want: it finishes")
	}
}

// probeWaits holds the fork lock for writing, as a fork in progress does, and runs write.
func probeWaits(t *testing.T, root string, write func()) {
	t.Helper()
	done := make(chan struct{})
	finished := false
	syscall.ForkLock.Lock()
	go func() { defer close(done); write() }()
	select {
	case <-done:
		finished = true
	case <-time.After(time.Second):
	}
	made := probeFiles(t, root)
	syscall.ForkLock.Unlock()
	if finished {
		t.Fatal("got: the write finished while the fork lock was held for writing; want: it waits for the release")
	}
	probeFinished(t, done)
	if len(made) != 0 {
		t.Fatalf("got: %v created while the fork lock was held for writing; want: no file before the release", made)
	}
}

func probeMode(t *testing.T, path string, mode os.FileMode) os.FileInfo {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != mode {
		t.Fatalf("%s: got mode %v, want a regular file with %v", path, info.Mode(), mode)
	}
	return info
}

func probeContent(t *testing.T, path, want string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got := make([]byte, len(want))
	if _, err := io.ReadFull(f, got); err != nil || string(got) != want {
		t.Fatalf("%s: got %q (%v), want it to start with %q", path, got, err, want)
	}
}

func TestPreflightBusyProbeScript(t *testing.T) {
	syscall.Umask(0o022)
	root, err := os.MkdirTemp("", "probe")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	t.Setenv("TMPDIR", root)
	t.Setenv("GOTMPDIR", root)
	var path string
	probeWaits(t, root, func() { path = preflightScript(t, "exit 3") })
	probeMode(t, path, 0o700)
	probeContent(t, path, "#!/bin/sh\nexit 3\n")
}

func TestPreflightBusyProbeStandIn(t *testing.T) {
	syscall.Umask(0o022)
	root := t.TempDir()
	path := filepath.Join(root, "claude")
	probeWaits(t, root, func() { writeStandIn(t, path, "#!/bin/sh\n", 0o755) })
	info := probeMode(t, path, 0o755)
	size, ok := RuntimeSize()
	if !ok {
		t.Fatal("got: no pinned size for this platform; want: one")
	}
	if info.Size() != size {
		t.Fatalf("got size %d, want the pinned size %d", info.Size(), size)
	}
	probeContent(t, path, "#!/bin/sh\nexit\n")
}

func TestPreflightBusyProbeVersion(t *testing.T) {
	syscall.Umask(0o022)
	home := t.TempDir()
	var path string
	probeWaits(t, home, func() { path = writeVersion(t, home, "2.1.319", "2.1.319") })
	probeMode(t, path, 0o755)
	probeContent(t, path, "#!/bin/sh\necho '2.1.319' ")
}

// The version writer's target is a named pipe here: opening it blocks until a reader
// arrives, and writing more than the pipe holds blocks until the reader drains it.
func TestPreflightBusyProbeHeld(t *testing.T) {
	shared := t.TempDir()
	done := make(chan struct{})
	syscall.ForkLock.RLock()
	go func() { defer close(done); writeVersion(t, shared, "2.1.319", "2.1.319") }()
	waited := false
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		waited = true
	}
	syscall.ForkLock.RUnlock()
	probeFinished(t, done)
	if waited {
		t.Fatal("got: the write waited while the fork lock was held for reading; want: the writer takes the lock for reading")
	}

	home := t.TempDir()
	path := versionPath(home, "2.1.319")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o755); err != nil {
		t.Fatal(err)
	}
	piped := make(chan struct{})
	go func() { defer close(piped); writeVersion(t, home, "2.1.319", strings.Repeat("9", 1<<20)) }()
	deadline := time.Now().Add(5 * time.Second)
	for syscall.ForkLock.TryLock() {
		syscall.ForkLock.Unlock()
		if time.Now().After(deadline) {
			t.Fatal("got: the fork lock is free while the writer opens its file; want: held for reading")
		}
		time.Sleep(10 * time.Millisecond)
	}
	r, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	time.Sleep(500 * time.Millisecond)
	if syscall.ForkLock.TryLock() {
		syscall.ForkLock.Unlock()
		t.Error("got: the fork lock is free while the writer writes its open file; want: held for reading")
	}
	n, err := io.Copy(io.Discard, r)
	if err != nil || n < 1<<20 {
		t.Fatalf("got %d bytes from the pipe (%v), want the whole script", n, err)
	}
	probeFinished(t, piped)
	if !syscall.ForkLock.TryLock() {
		t.Fatal("got: the fork lock is still held after the write; want: released")
	}
	syscall.ForkLock.Unlock()
}
`

const prefix = 'preflight-tests-text-file-busy: '
const options = { timeout: 115000 }

function goTest (args) {
  const command = ['test', ...args, './executor/claudecode']
  const run = spawnSync('go', command, { encoding: 'utf8', timeout: 110000, maxBuffer: 1 << 26 })
  const output = `${run.stdout}${run.stderr}${run.error ? run.error.message : ''}`
  return { status: run.status, output, shown: `go ${command.join(' ')}: exit ${run.status}\n${output.slice(-4000)}` }
}

function runProbe (name) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'preflight-busy-'))
  try {
    const source = path.join(dir, 'probe_test.go')
    const overlay = path.join(dir, 'overlay.json')
    const target = path.resolve('executor/claudecode/zz_preflight_busy_probe_test.go')
    fs.writeFileSync(source, probe)
    fs.writeFileSync(overlay, JSON.stringify({ Replace: { [target]: source } }))
    const run = goTest([`-overlay=${overlay}`, '-vet=off', '-count=1', '-v', '-run', `^${name}$`])
    assert.ok(run.status === 0 && run.output.includes(`--- PASS: ${name} `), `probe ${name} did not pass; ${run.shown}`)
  } finally {
    fs.rmSync(dir, { recursive: true, force: true })
  }
}

Then(prefix + 'the preflight script writer waits for a fork in progress', options, function () {
  runProbe('TestPreflightBusyProbeScript')
})

Then(prefix + 'the stand-in runtime writer waits for a fork and keeps the pinned size and mode 0755', options, function () {
  runProbe('TestPreflightBusyProbeStandIn')
})

Then(prefix + 'the version binary writer waits for a fork and leaves mode 0755', options, function () {
  runProbe('TestPreflightBusyProbeVersion')
})

Then(prefix + 'the version binary writer shares the fork lock while its file is open and being written', options, function () {
  runProbe('TestPreflightBusyProbeHeld')
})

Then(prefix + 'the tests {string} each pass {int} time(s) with no busy text file', options, function (list, count) {
  const names = list.split(' ')
  const run = goTest([`-count=${count}`, '-v', '-run', `^(${names.join('|')})$`])
  assert.ok(!run.output.includes('text file busy'), `a busy text file error among ${list}; ${run.shown}`)
  for (const name of names) {
    const passed = run.output.split('\n').filter((line) => line.startsWith(`--- PASS: ${name} `)).length
    assert.strictEqual(passed, count, `test ${name}: got ${passed} passing runs, want ${count}; ${run.shown}`)
  }
  assert.strictEqual(run.status, 0, run.shown)
})
