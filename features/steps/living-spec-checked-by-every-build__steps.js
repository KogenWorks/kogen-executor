'use strict';

const assert = require('assert');
const { execFileSync, spawnSync } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { Given, Then } = require('@cucumber/cucumber');

function makeTempWorkspace(root, includeSpec) {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'kogen-spec-ws-'));
  for (const name of fs.readdirSync(root)) {
    if (name === '.git' || name === 'spec') continue;
    fs.symlinkSync(path.join(root, name), path.join(tmp, name));
  }
  const specSrc = path.join(root, 'spec');
  const specDst = path.join(tmp, 'spec');
  if (includeSpec && fs.existsSync(specSrc)) {
    fs.cpSync(specSrc, specDst, { recursive: true });
  } else {
    fs.mkdirSync(specDst, { recursive: true });
  }
  return tmp;
}

Given('living-spec-checked-by-every-build: the kogen-executor repository checkout', function () {
  const root = process.cwd();
  assert.ok(fs.existsSync(path.join(root, '.kogen/project.yaml')), 'expected .kogen/project.yaml in repository root');
  assert.ok(fs.existsSync(path.join(root, 'go.mod')), 'expected go.mod in repository root');
});

Then('living-spec-checked-by-every-build: the shell check succeeds:', { timeout: 110 * 1000 }, function (command) {
  const cmd = command.trim();
  try {
    execFileSync('sh', ['-c', cmd], {
      cwd: process.cwd(),
      encoding: 'utf8',
      stdio: 'pipe',
    });
  } catch (err) {
    const status = err && typeof err.status === 'number' ? err.status : 'unknown';
    const stdout = err && err.stdout ? String(err.stdout) : '';
    const stderr = err && err.stderr ? String(err.stderr) : '';
    assert.fail(`shell check failed (exit ${status}): ${cmd}\nstdout:\n${stdout}\nstderr:\n${stderr}`);
  }
});

Then('living-spec-checked-by-every-build: the three feature files contain 7, 8, and 6 scenarios', function () {
  const root = process.cwd();
  const expected = [
    ['spec/features/contract-and-shared-helpers.feature', 7],
    ['spec/features/claudecode-adapter.feature', 8],
    ['spec/features/antigravity-adapter.feature', 6],
  ];
  for (const [relPath, want] of expected) {
    const full = path.join(root, relPath);
    assert.ok(fs.existsSync(full), `missing feature file: ${relPath}`);
    const content = fs.readFileSync(full, 'utf8');
    const count = content.split(/\r?\n/).filter((line) => /^  Scenario:/.test(line)).length;
    assert.strictEqual(count, want, `${relPath}: got ${count} scenarios, want ${want}`);
  }
  const checkSh = fs.readFileSync(path.join(root, 'spec/check.sh'), 'utf8');
  assert.ok(
    checkSh.includes('GOFLAGS=-trimpath go test ./spec'),
    'spec/check.sh must run GOFLAGS=-trimpath go test ./spec'
  );
});

Then('living-spec-checked-by-every-build: spec_test.go imports all six tested packages', function () {
  const full = path.join(process.cwd(), 'spec/spec_test.go');
  assert.ok(fs.existsSync(full), 'missing spec/spec_test.go');
  const content = fs.readFileSync(full, 'utf8');
  const requiredImports = [
    '"github.com/KogenAI/kogen-executor/executor"',
    '"github.com/KogenAI/kogen-executor/executor/claudecode"',
    '"github.com/KogenAI/kogen-executor/executor/antigravity"',
    '"github.com/KogenAI/kogen-executor/agent"',
    '"github.com/KogenAI/kogen-executor/core"',
    '"github.com/KogenAI/kogen-executor/thinking"',
  ];
  for (const imp of requiredImports) {
    assert.ok(content.includes(imp), `spec/spec_test.go must import ${imp}`);
  }
});

Then(
  'living-spec-checked-by-every-build: the spec runner rejects unexpected lines, missing Then steps, unbound steps, and unused bindings',
  { timeout: 110 * 1000 },
  function () {
    const root = process.cwd();
    const hasSpec = fs.existsSync(path.join(root, 'spec/spec_test.go'));
    const mutations = [
      {
        name: 'unexpected line',
        mutate: (orig) => `${orig}\nUnexpectedGherkinLine\n`,
      },
      {
        name: 'missing Then',
        mutate: (orig) => `${orig}\n  Scenario: Missing then assertion\n    Given a step without then\n`,
      },
      {
        name: 'unbound step',
        mutate: (orig) =>
          `${orig}\n  Scenario: Unbound step check\n    Given an unbound step that does not exist\n    Then an unbound assertion that does not exist\n`,
      },
      {
        name: 'unused bindings',
        mutate: () => 'Feature: Empty feature\n',
      },
    ];

    for (const tc of mutations) {
      const tmp = makeTempWorkspace(root, hasSpec);
      try {
        const featuresDir = path.join(tmp, 'spec/features');
        if (!hasSpec) {
          fs.writeFileSync(
            path.join(tmp, 'spec/spec_test.go'),
            'package spec\n\nimport "testing"\n\nfunc TestSpec(t *testing.T) {}\n'
          );
          fs.mkdirSync(featuresDir, { recursive: true });
          fs.writeFileSync(path.join(featuresDir, 'sample.feature'), 'Feature: Sample\n');
        }
        const featureFiles = fs
          .readdirSync(featuresDir)
          .filter((f) => f.endsWith('.feature'))
          .sort();
        assert.ok(featureFiles.length > 0, `no .feature files found in ${featuresDir}`);
        const target = path.join(featuresDir, featureFiles[0]);
        const original = fs.readFileSync(target, 'utf8');
        fs.writeFileSync(target, tc.mutate(original));

        const res = spawnSync('go', ['test', '-count=1', './spec'], {
          cwd: tmp,
          encoding: 'utf8',
          env: Object.assign({}, process.env, { GOFLAGS: '-trimpath' }),
        });
        assert.notStrictEqual(
          res.status,
          0,
          `strict Gherkin parser must reject "${tc.name}", but go test ./spec exited 0:\n${res.stdout}\n${res.stderr}`
        );
      } finally {
        fs.rmSync(tmp, { recursive: true, force: true });
      }
    }
  }
);

Then(
  'living-spec-checked-by-every-build: the spec runner executes and passes offline with real runtimes blocked',
  { timeout: 110 * 1000 },
  function () {
    const root = process.cwd();
    const hasSpec = fs.existsSync(path.join(root, 'spec/spec_test.go'));
    const binDir = fs.mkdtempSync(path.join(os.tmpdir(), 'kogen-spec-bin-'));
    let tmpWs = null;
    try {
      for (const tool of ['claude', 'agy']) {
        const shim = path.join(binDir, tool);
        fs.writeFileSync(shim, '#!/bin/sh\necho "real runtime must not be invoked" >&2\nexit 99\n', { mode: 0o755 });
      }
      let runDir = root;
      if (!hasSpec) {
        tmpWs = makeTempWorkspace(root, false);
        fs.writeFileSync(path.join(tmpWs, 'spec/spec_test.go'), 'package spec\n');
        runDir = tmpWs;
      }
      const env = Object.assign({}, process.env, {
        GOFLAGS: '-trimpath',
        PATH: `${binDir}:${process.env.PATH || ''}`,
        HTTP_PROXY: 'http://127.0.0.1:1',
        HTTPS_PROXY: 'http://127.0.0.1:1',
        ALL_PROXY: 'http://127.0.0.1:1',
        NO_PROXY: '',
        ANTHROPIC_API_KEY: '',
        OPENAI_API_KEY: '',
        CLAUDE_CODE_OAUTH_TOKEN: '',
      });
      const res = spawnSync('go', ['test', '-v', '-count=1', './spec'], {
        cwd: runDir,
        encoding: 'utf8',
        env,
      });
      const combined = `${res.stdout || ''}\n${res.stderr || ''}`;
      assert.strictEqual(
        res.status,
        0,
        `offline go test ./spec failed (exit ${res.status}):\n${combined}`
      );
      assert.ok(
        combined.includes('--- PASS:') && !combined.includes('no tests to run'),
        `offline go test ./spec must execute and pass spec tests, got:\n${combined}`
      );
    } finally {
      fs.rmSync(binDir, { recursive: true, force: true });
      if (tmpWs) {
        fs.rmSync(tmpWs, { recursive: true, force: true });
      }
    }
  }
);

Then(
  'living-spec-checked-by-every-build: code files under spec contain no inline comments, docstrings, or TODOs',
  { timeout: 110 * 1000 },
  function () {
    const root = process.cwd();
    const specDir = path.join(root, 'spec');
    const goFile = path.join(specDir, 'spec_test.go');
    assert.ok(fs.existsSync(goFile), 'expected spec/spec_test.go to exist so Go comments can be audited');

    const goFiles = [];
    const walk = (dir) => {
      for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
        const full = path.join(dir, entry.name);
        if (entry.isDirectory()) {
          walk(full);
        } else if (entry.isFile() && entry.name.endsWith('.go')) {
          goFiles.push(full);
        }
      }
    };
    walk(specDir);
    assert.ok(goFiles.length > 0, 'expected at least one .go file under spec/');

    const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'kogen-spec-ast-'));
    try {
      const checkerSrc = `package main

import (
\t"fmt"
\t"go/parser"
\t"go/token"
\t"os"
)

func main() {
\tfset := token.NewFileSet()
\tbad := 0
\tfor _, p := range os.Args[1:] {
\t\tf, err := parser.ParseFile(fset, p, nil, parser.ParseComments)
\t\tif err != nil {
\t\t\tfmt.Fprintf(os.Stderr, "parse %s: %v\\n", p, err)
\t\t\tos.Exit(2)
\t\t}
\t\tfor _, cg := range f.Comments {
\t\t\tpos := fset.Position(cg.Pos())
\t\t\tfmt.Fprintf(os.Stderr, "%s:%d: unexpected comment: %s\\n", pos.Filename, pos.Line, cg.Text())
\t\t\tbad++
\t\t}
\t}
\tif bad > 0 {
\t\tos.Exit(1)
\t}
}
`;
      const mainGo = path.join(tmp, 'main.go');
      const bin = path.join(tmp, 'astcheck');
      fs.writeFileSync(mainGo, checkerSrc);
      const build = spawnSync('go', ['build', '-o', bin, mainGo], { cwd: tmp, encoding: 'utf8' });
      assert.strictEqual(build.status, 0, `failed to build Go AST checker:\n${build.stderr}`);

      const run = spawnSync(bin, goFiles, { cwd: root, encoding: 'utf8' });
      assert.strictEqual(
        run.status,
        0,
        `Go code under spec/ must contain no comments, docstrings, or TODOs:\n${run.stderr}`
      );
    } finally {
      fs.rmSync(tmp, { recursive: true, force: true });
    }

    const checkShPath = path.join(specDir, 'check.sh');
    assert.ok(fs.existsSync(checkShPath), 'expected spec/check.sh to exist');
    const lines = fs.readFileSync(checkShPath, 'utf8').split(/\r?\n/);
    for (let i = 0; i < lines.length; i++) {
      const line = lines[i];
      if (i === 0 && line.startsWith('#!')) continue;
      assert.ok(
        !/^\s*#/.test(line) && !/\s#/.test(line),
        `spec/check.sh:${i + 1} must not contain comments: ${line}`
      );
      assert.ok(
        !/\bTODO\b/i.test(line),
        `spec/check.sh:${i + 1} must not contain TODO: ${line}`
      );
    }
  }
);
