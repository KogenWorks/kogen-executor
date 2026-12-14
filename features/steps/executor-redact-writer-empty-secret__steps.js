'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const ROOT = path.resolve(__dirname, '../..');
const PREFIX = 'executor-redact-writer-empty-secret: ';

const DRIVER = `package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
)

type op struct {
	Op   string
	Data string
}

type input struct {
	Secret string
	Mark   string
	Ops    []op
}

type result struct {
	Op    string
	N     int
	Err   string
	Panic string
}

func run(w *redactWriter, o op) (res result) {
	res.Op = o.Op
	defer func() {
		if p := recover(); p != nil {
			res.Panic = fmt.Sprint(p)
		}
	}()
	switch o.Op {
	case "write":
		n, err := w.Write([]byte(o.Data))
		res.N = n
		if err != nil {
			res.Err = err.Error()
		}
	case "flush":
		if err := w.Flush(); err != nil {
			res.Err = err.Error()
		}
	}
	return res
}

func main() {
	var in input
	if err := json.Unmarshal([]byte(os.Args[1]), &in); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	var out bytes.Buffer
	w := newRedactWriter(&out, in.Secret, in.Mark)
	results := []result{}
	for _, o := range in.Ops {
		results = append(results, run(w, o))
	}
	json.NewEncoder(os.Stdout).Encode(map[string]any{"Output": out.String(), "Results": results})
}
`;

let binary;

function buildDriver() {
  if (binary) return binary;
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'redact-empty-secret-'));
  process.on('exit', () => fs.rmSync(dir, {recursive: true, force: true}));
  fs.writeFileSync(path.join(dir, 'go.mod'), 'module redactdriver\n\ngo 1.27\n');
  const source = fs.readFileSync(path.join(ROOT, 'executor/claudecode/redact.go'), 'utf8');
  fs.writeFileSync(path.join(dir, 'redact.go'), source.replace(/^package claudecode$/m, 'package main'));
  fs.writeFileSync(path.join(dir, 'main.go'), DRIVER);
  const out = path.join(dir, 'driver');
  const compiled = spawnSync('go', ['build', '-o', out, '.'], {cwd: dir, encoding: 'utf8'});
  assert.equal(compiled.status, 0, `go build of the redact writer driver failed: ${compiled.error || ''}\n${compiled.stdout}${compiled.stderr}`);
  binary = out;
  return binary;
}

function observe(world) {
  if (world.redactObserved) return world.redactObserved;
  const run = spawnSync(buildDriver(), [JSON.stringify({Secret: world.redactSecret, Mark: world.redactMark, Ops: world.redactOps})], {encoding: 'utf8'});
  assert.equal(run.error, undefined, `redact writer driver did not run: ${run.error}`);
  assert.equal(run.status, 0, `redact writer driver exited ${run.status}:\n${run.stdout}${run.stderr}`);
  world.redactObserved = JSON.parse(run.stdout);
  return world.redactObserved;
}

const {Given, When, Then} = require('@cucumber/cucumber');

Given(PREFIX + 'a redact writer with secret {string} and mark {string}', {timeout: -1}, function (secret, mark) {
  this.redactSecret = secret;
  this.redactMark = mark;
  this.redactOps = [];
  this.redactObserved = undefined;
});

When(PREFIX + 'the chunk {string} is written', {timeout: -1}, function (data) {
  this.redactOps.push({Op: 'write', Data: data});
});

When(PREFIX + 'the writer is flushed', {timeout: -1}, function () {
  this.redactOps.push({Op: 'flush', Data: ''});
});

Then(PREFIX + 'every write returned its input length with no error and no panic', {timeout: -1}, function () {
  const got = observe(this);
  const writes = got.Results.map((r, i) => ({...r, Data: this.redactOps[i].Data})).filter((r) => r.Op === 'write');
  assert.ok(writes.length > 0, 'no write was performed');
  for (const w of writes) {
    assert.equal(w.Panic, '', `write of ${JSON.stringify(w.Data)} panicked: ${w.Panic}`);
    assert.equal(w.Err, '', `write of ${JSON.stringify(w.Data)} returned error: ${w.Err}`);
    assert.equal(w.N, Buffer.byteLength(w.Data), `write of ${JSON.stringify(w.Data)} returned ${w.N}, want ${Buffer.byteLength(w.Data)}`);
  }
});

Then(PREFIX + 'the flush returned no error and no panic', {timeout: -1}, function () {
  const got = observe(this);
  const flushes = got.Results.filter((r) => r.Op === 'flush');
  assert.ok(flushes.length > 0, 'no flush was performed');
  for (const f of flushes) {
    assert.equal(f.Panic, '', `flush panicked: ${f.Panic}`);
    assert.equal(f.Err, '', `flush returned error: ${f.Err}`);
  }
});

Then(PREFIX + 'the underlying writer holds exactly {string}', {timeout: -1}, function (want) {
  const got = observe(this);
  assert.equal(got.Output, want, `underlying writer holds ${JSON.stringify(got.Output)}, want ${JSON.stringify(want)}; results ${JSON.stringify(got.Results)}`);
});
