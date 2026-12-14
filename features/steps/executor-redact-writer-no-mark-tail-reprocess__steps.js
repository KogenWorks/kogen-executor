'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {execFileSync} = require('node:child_process');
const {Given, When, Then} = require('@cucumber/cucumber');

const prefix = 'executor-redact-writer-no-mark-tail-reprocess: ';
const root = path.resolve(__dirname, '../..');

Given(prefix + 'a writer with secret {string} and mark {string}', function (secret, mark) {
  this.secret = secret;
  this.mark = mark;
});

When(prefix + 'the chunks are written in order', function (table) {
  this.chunks = table.raw().map(([chunk]) => chunk);
});

Then(prefix + 'flushing leaves exactly {string}', {timeout: 120000}, function (want) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), prefix.split(':')[0] + '-'));
  try {
    const source = fs.readFileSync(path.join(root, 'executor/claudecode/redact.go'), 'utf8');
    const writer = path.join(dir, 'redact.go');
    fs.writeFileSync(writer, source.replace(/^package claudecode$/m, 'package main'));
    const driver = path.join(dir, 'main.go');
    fs.copyFileSync(path.join(__dirname, 'executor-redact-writer-no-mark-tail-reprocess__driver/main.go'), driver);
    const bin = path.join(dir, 'observe');
    execFileSync('go', ['build', '-o', bin, writer, driver], {cwd: root, encoding: 'utf8'});
    const got = execFileSync(bin, [this.secret, this.mark, ...this.chunks], {encoding: 'utf8'});
    assert.equal(got, want, `got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
});
