const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { Given, When, Then } = require('@cucumber/cucumber');

function sampleOutput(index) {
  return `output-${index}-` + 'x'.repeat(120);
}

function makePairs(count) {
  const items = [];
  for (let i = 1; i <= count; i++) {
    const id = `call_${i}`;
    items.push({
      type: 'message',
      role: 'assistant',
      content: `use-${i}`,
      anthropic_message: {
        role: 'assistant',
        content: [
          { type: 'tool_use', id, name: 'read_file', input: { path: `file_${i}.go` } },
        ],
      },
    });
    items.push({
      type: 'message',
      role: 'user',
      content: `res-${i}`,
      anthropic_message: {
        role: 'user',
        content: [
          { type: 'tool_result', tool_use_id: id, content: sampleOutput(i), is_error: false },
        ],
      },
    });
  }
  return items;
}

const mixedOldOutput = 'old-output-' + 'y'.repeat(120);
const mixedNewOutput = 'new-output-' + 'z'.repeat(120);

function makeMixed() {
  return [
    { role: 'user', content: 'plain-user-item' },
    {
      type: 'message',
      role: 'assistant',
      content: 'a1',
      anthropic_message: {
        role: 'assistant',
        content: [
          { type: 'text', text: 'first-note' },
          { type: 'tool_use', id: 'm1', name: 'read_file', input: { path: 'one.go' } },
        ],
      },
    },
    {
      type: 'message',
      role: 'user',
      content: 'u1',
      anthropic_message: {
        role: 'user',
        content: [
          { type: 'tool_result', tool_use_id: 'm1', content: mixedOldOutput },
          { type: 'text', text: 'follow-up-note' },
        ],
      },
    },
    {
      type: 'message',
      role: 'assistant',
      content: 'a2',
      anthropic_message: {
        role: 'assistant',
        content: [
          { type: 'tool_use', id: 'm2', name: 'read_file', input: { path: 'two.go' } },
        ],
      },
    },
    {
      type: 'message',
      role: 'user',
      content: 'u2',
      anthropic_message: {
        role: 'user',
        content: [
          { type: 'tool_result', tool_use_id: 'm2', content: mixedNewOutput },
        ],
      },
    },
  ];
}

function runClearToolUses(roles, items, keep) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'kogen-clear-tool-uses-'));
  const srcPath = path.join(dir, 'main.go');
  const binPath = path.join(dir, 'probe');
  const inputPath = path.join(dir, 'input.json');
  const goSrc = `package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"github.com/KogenAI/kogen-executor/thinking"
)

func main() {
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	var items []any
	if err := json.Unmarshal(raw, &items); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	keep, err := strconv.Atoi(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	role := os.Args[3]
	before, _ := json.Marshal(items)
	got := thinking.ClearToolUses(role, items, keep)
	after, _ := json.Marshal(items)
	out, err := json.Marshal(map[string]any{
		"got":     got,
		"mutated": string(before) != string(after),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Stdout.Write(out)
}
`;
  try {
    fs.writeFileSync(srcPath, goSrc);
    fs.writeFileSync(inputPath, JSON.stringify(items));
    const build = spawnSync('go', ['build', '-o', binPath, srcPath], {
      cwd: process.cwd(),
      encoding: 'utf8',
    });
    if (build.status !== 0) {
      return {
        buildError: `${build.stdout || ''}${build.stderr || ''}`.trim() || `go build exited ${build.status}`,
        results: {},
      };
    }
    const results = {};
    for (const role of roles) {
      const run = spawnSync(binPath, [inputPath, String(keep), role], {
        cwd: process.cwd(),
        encoding: 'utf8',
      });
      if (run.status !== 0) {
        return {
          runError: `${run.stdout || ''}${run.stderr || ''}`.trim() || `probe exited ${run.status}`,
          results,
        };
      }
      results[role] = JSON.parse(run.stdout);
    }
    return { results };
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

function extractBlocks(items, type) {
  const found = [];
  for (const it of items) {
    const am = it && it.anthropic_message;
    if (!am || !Array.isArray(am.content)) continue;
    for (const bl of am.content) {
      if (bl && bl.type === type) found.push(bl);
    }
  }
  return found;
}

function requireRun(outcome, role) {
  assert.equal(outcome.buildError, undefined, `build failed: ${outcome.buildError}`);
  assert.equal(outcome.runError, undefined, `run failed: ${outcome.runError}`);
  assert.ok(outcome.results[role], `missing result for role ${role}`);
  return outcome.results[role];
}

function assertCleared(block, original, label) {
  assert.equal(typeof block.content, 'string', `${label} content should be a string`);
  assert.ok(block.content.length > 0, `${label} placeholder should be non-empty`);
  assert.notEqual(block.content, original, `${label} should be replaced`);
  assert.ok(block.content.length < original.length, `${label} should be shorter than original output`);
}

Given('clear-tool-uses-late: a build session conversation with {int} paired tool uses and tool results', function (count) {
  this.items = makePairs(count);
  this.expectedIDs = Array.from({ length: count }, (_, i) => `call_${i + 1}`);
});

Given('clear-tool-uses-late: a non-build session conversation with {int} paired tool uses and tool results', function (count) {
  this.items = makePairs(count);
  this.expectedIDs = Array.from({ length: count }, (_, i) => `call_${i + 1}`);
});

Given('clear-tool-uses-late: a build session conversation with text blocks, tool_use blocks, tool_result blocks, and a plain non-anthropic item', function () {
  this.items = makeMixed();
});

When('clear-tool-uses-late: clear_tool_uses prunes the conversation keeping the most recent {int} tool results', function (keep) {
  this.keep = keep;
  this.outcome = runClearToolUses(['build'], this.items, keep);
});

When('clear-tool-uses-late: clear_tool_uses prunes the conversation keeping the most recent {int} tool result', function (keep) {
  this.keep = keep;
  this.outcome = runClearToolUses(['build'], this.items, keep);
});

When('clear-tool-uses-late: clear_tool_uses runs for role {string} and role {string} keeping the most recent {int} tool results', function (roleA, roleB, keep) {
  this.roles = [roleA, roleB];
  this.keep = keep;
  this.outcome = runClearToolUses([roleA, roleB], this.items, keep);
});

Then('clear-tool-uses-late: the {int} oldest tool results are cleared to the cleared placeholder', function (clearedCount) {
  const res = requireRun(this.outcome, 'build');
  const results = extractBlocks(res.got, 'tool_result');
  assert.equal(results.length, this.expectedIDs.length);
  for (let i = 0; i < clearedCount; i++) {
    assertCleared(results[i], sampleOutput(i + 1), `tool_result ${i}`);
  }
});

Then('clear-tool-uses-late: the {int} most recent tool results retain their original content', function (keptCount) {
  const res = requireRun(this.outcome, 'build');
  const results = extractBlocks(res.got, 'tool_result');
  const start = this.expectedIDs.length - keptCount;
  for (let i = start; i < this.expectedIDs.length; i++) {
    assert.equal(results[i].content, sampleOutput(i + 1), `tool_result ${i} should be kept`);
  }
});

Then('clear-tool-uses-late: all {int} tool results retain their original content', function (count) {
  const res = requireRun(this.outcome, 'build');
  const results = extractBlocks(res.got, 'tool_result');
  assert.equal(results.length, count);
  for (let i = 0; i < count; i++) {
    assert.equal(results[i].content, sampleOutput(i + 1), `tool_result ${i} should be intact`);
  }
});

Then('clear-tool-uses-late: every tool_use block and tool_result block remains paired with its original tool_use_id', function () {
  const res = requireRun(this.outcome, 'build');
  const uses = extractBlocks(res.got, 'tool_use');
  const results = extractBlocks(res.got, 'tool_result');
  assert.deepEqual(uses.map((u) => u.id), this.expectedIDs);
  assert.deepEqual(results.map((r) => r.tool_use_id), this.expectedIDs);
});

Then('clear-tool-uses-late: the original input conversation is not mutated', function () {
  const res = requireRun(this.outcome, 'build');
  assert.equal(res.mutated, false, 'input slice or nested maps must not be mutated');
});

Then('clear-tool-uses-late: all {int} tool results retain their original content for both roles', function (count) {
  for (const role of this.roles) {
    const res = requireRun(this.outcome, role);
    const results = extractBlocks(res.got, 'tool_result');
    assert.equal(results.length, count, `role ${role} tool_result count`);
    for (let i = 0; i < count; i++) {
      assert.equal(results[i].content, sampleOutput(i + 1), `role ${role} tool_result ${i} should be intact`);
    }
  }
});

Then('clear-tool-uses-late: the plain item and text blocks remain unchanged while only the oldest tool_result content is cleared', function () {
  const res = requireRun(this.outcome, 'build');
  assert.deepEqual(res.got[0], { role: 'user', content: 'plain-user-item' });
  const textBlocks = extractBlocks(res.got, 'text');
  assert.deepEqual(textBlocks.map((t) => t.text), ['first-note', 'follow-up-note']);
  const results = extractBlocks(res.got, 'tool_result');
  assert.equal(results.length, 2);
  assert.equal(results[0].tool_use_id, 'm1');
  assertCleared(results[0], mixedOldOutput, 'tool_result m1');
  assert.equal(results[1].tool_use_id, 'm2');
  assert.equal(results[1].content, mixedNewOutput);
});
