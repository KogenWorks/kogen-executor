'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const SLUG = 'image-reading-is-stated-to-the-agent';
const PREFIX = `${SLUG}: `;
const SUBMIT = 'Submit the requested fields directly';

// observe builds the driver and returns one observation per role, in the order shape, build, review.
function observe() {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'agy-image-driver-'));
  try {
    const bin = path.join(dir, 'driver');
    const build = spawnSync('go', ['build', '-o', bin, `./features/steps/${SLUG}__driver`], {encoding: 'utf8'});
    assert.equal(build.status, 0, `go build of the driver failed: ${build.error || ''}\n${build.stdout}${build.stderr}`);
    const run = spawnSync(bin, [], {encoding: 'utf8'});
    assert.equal(run.status, 0, `the driver failed: ${run.error || ''}\n${run.stdout}${run.stderr}`);
    const prompts = JSON.parse(run.stdout);
    assert.deepEqual(prompts.map(p => p.role), ['shape', 'build', 'review']);
    return prompts;
  } finally {
    fs.rmSync(dir, {recursive: true, force: true});
  }
}

function checkContains(prompts, text) {
  const missing = prompts.filter(p => !p.prompt.includes(text)).map(p => p.role);
  assert.deepEqual(missing, [], `roles whose prompt lacks the image reading text: got ${missing.join(', ')}, want none`);
}

function checkPosition(prompts, text, sentence) {
  const want = `${text} `;
  for (const p of prompts) {
    const at = p.prompt.lastIndexOf(sentence);
    assert.notEqual(at, -1, `${p.role}: the prompt lacks ${JSON.stringify(sentence)}`);
    assert.equal(p.prompt.slice(Math.max(0, at - want.length), at), want, `${p.role}: text directly before the last ${JSON.stringify(sentence)}`);
  }
}

function checkInstructions(prompts, roles, text, want) {
  for (const p of prompts.filter(p => roles.includes(p.role))) {
    const copies = p.prompt.split(`\n\n${p.brief}\n\n`);
    assert.equal(copies.length, 2, `${p.role}: the brief does not stand once between the instructions`);
    assert.equal(copies[1], copies[0], `${p.role}: the instructions after the brief differ from those before it`);
    assert.equal(copies[0].replace(`${text} `, ''), want, `${p.role}: instructions without the image reading text`);
  }
}

function checkSize(prompts) {
  for (const p of prompts) {
    assert.equal(p.first_prompt_bytes, Buffer.byteLength(p.prompt), `${p.role}: FirstPromptBytes against the bytes sent`);
  }
}

// control runs the checks above on real driver output, once with the text in its place and once
// with one defect per check, without depending on whether the executor already sends the text.
function control(mode) {
  const feature = fs.readFileSync(`.kogen/intents/${SLUG}/acceptance.feature`, 'utf8');
  const [text, shape, others] = [...feature.matchAll(/"""\n\s*(.*)\n\s*"""/g)].map(m => m[1]);
  const change = (prompts, edit) => prompts.map(p => {
    const prompt = edit(p.prompt);
    return {...p, prompt, first_prompt_bytes: Buffer.byteLength(prompt)};
  });
  const without = change(observe(), s => s.replaceAll(`${text} `, ''));
  const good = change(without, s => s.replaceAll(SUBMIT, `${text} ${SUBMIT}`));
  const checks = {
    contains: prompts => checkContains(prompts, text),
    position: prompts => checkPosition(prompts, text, SUBMIT),
    shape: prompts => checkInstructions(prompts, ['shape'], text, shape),
    others: prompts => checkInstructions(prompts, ['build', 'review'], text, others),
    size: prompts => checkSize(prompts),
  };
  if (mode === 'good') {
    Object.values(checks).forEach(check => check(good));
    console.log('observer accepted');
    return;
  }
  const bad = {
    contains: [good[0], good[1], without[2]],
    position: change(without, s => `${s} ${text}`),
    shape: change(good, s => s.replaceAll('do not edit, create or delete any file', 'do not edit any file')),
    others: change(good, s => s.replace(`${text} `, '')),
    size: good.map(p => ({...p, first_prompt_bytes: p.prompt.length})),
  };
  for (const [name, check] of Object.entries(checks)) {
    assert.throws(() => check(bad[name]), assert.AssertionError, `the ${name} check accepted its defect`);
  }
  console.log('observer rejected');
  process.exitCode = 1;
}

if (require.main === module) {
  control(process.argv[2]);
} else {
  const {Given, When, Then} = require('@cucumber/cucumber');

  Given(PREFIX + 'the image reading text is', function (text) {
    this.imageText = text;
  });

  When(PREFIX + 'a scripted agy receives the first prompt of the roles shape, build and review', {timeout: 110000}, function () {
    this.prompts = observe();
  });

  Then(PREFIX + 'the prompt of each role contains the image reading text', function () {
    checkContains(this.prompts, this.imageText);
  });

  Then(PREFIX + 'in each prompt the image reading text and one space stand directly before the last {string}', function (sentence) {
    checkPosition(this.prompts, this.imageText, sentence);
  });

  Then(PREFIX + 'the shape brief stands between two equal copies of the instructions, which without the image reading text are', function (want) {
    checkInstructions(this.prompts, ['shape'], this.imageText, want);
  });

  Then(PREFIX + 'the build and review briefs stand between two equal copies of the instructions, which without the image reading text are', function (want) {
    checkInstructions(this.prompts, ['build', 'review'], this.imageText, want);
  });

  Then(PREFIX + 'FirstPromptBytes for each role and its brief is the byte length of the prompt that was sent', function () {
    checkSize(this.prompts);
  });
}
