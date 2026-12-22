'use strict';

const assert = require('node:assert/strict');
const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const SLUG = 'agent-tool-declares-image-reading';
const PREFIX = `${SLUG}: `;
const ROLES = ['shape', 'build', 'review'];

let driver;

// buildDriver builds the driver once per process and returns its path.
function buildDriver() {
  if (!driver) {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'image-reading-driver-'));
    process.on('exit', () => fs.rmSync(dir, {recursive: true, force: true}));
    const bin = path.join(dir, 'driver');
    const build = spawnSync('go', ['build', '-o', bin, `./features/steps/${SLUG}__driver`], {encoding: 'utf8'});
    assert.equal(build.status, 0, `go build of the driver failed: ${build.error || ''}\n${build.stdout}${build.stderr}`);
    driver = bin;
  }
  return driver;
}

// observe returns the JSON that one mode of the driver prints.
function observe(mode, input) {
  const bin = buildDriver();
  const args = [mode];
  if (input !== undefined) {
    args.push(path.join(path.dirname(bin), 'input.json'));
    fs.writeFileSync(args[1], JSON.stringify(input));
  }
  const run = spawnSync(bin, args, {encoding: 'utf8'});
  assert.equal(run.status, 0, `driver ${mode} failed: ${run.error || ''}\n${run.stdout}${run.stderr}`);
  return JSON.parse(run.stdout);
}

const LIVE = 'go test -v -count=1 ./executor/live';

function runLive() {
  const env = {...process.env};
  delete env.KOGEN_LIVE_EXECUTORS;
  const [command, ...args] = LIVE.split(' ');
  const run = spawnSync(command, args, {env, encoding: 'utf8'});
  return {status: run.status, output: `${run.error || ''}${run.stdout}${run.stderr}`};
}

function checkCapabilities(described) {
  assert.equal(described.images, true, `Capabilities.Images: got ${described.images}, want true`);
}

function checkRoles(described) {
  for (const role of ROLES) {
    assert.equal(described.role_images[role], true, `For(${role}).Images: got ${described.role_images[role]}, want true`);
  }
}

function checkLimitations(described, want) {
  assert.deepEqual(described.limitations, want, 'limitations of the roles');
}

function checkText(received, field, text) {
  assert.deepEqual(received.map(r => r.role), ROLES);
  const missing = received.filter(r => !r[field].includes(text)).map(r => r.role);
  assert.deepEqual(missing, [], `roles whose ${field} lacks the image reading text: got ${missing.join(', ')}, want none`);
}

// tools are the executor_tool events, one per scripted Read.
function tools(events) {
  return events.filter(e => e.event === 'executor_tool');
}

function checkImages(events, want) {
  const got = tools(events).map(e => ({
    path: e.arguments.file_path,
    result_images: Object.hasOwn(e, 'result_images') ? e.result_images : 'no such field',
    result_error: e.result_error,
  }));
  assert.deepEqual(got, want, 'path, result_images and result_error of the executor_tool events');
}

function checkNoData(events, data) {
  const leaking = events.filter(e => JSON.stringify(e).includes(data)).map(e => e.event);
  assert.deepEqual(leaking, [], `events that contain ${data}: got ${leaking.join(', ')}, want none`);
}

function checkFields(events, want) {
  for (const e of tools(events)) {
    const got = Object.keys(e).filter(k => k !== 'result_images').sort();
    assert.deepEqual(got, [...want].sort(), `fields of the event for ${e.arguments.file_path}`);
  }
}

function checkLive(run, name) {
  assert.equal(run.status, 0, `${LIVE} for ${name}: got exit ${run.status}, want 0\n${run.output}`);
  const skipped = [...run.output.matchAll(/^\s*--- SKIP: (\S+) \(/gm)].map(m => m[1]);
  assert.ok(skipped.includes(name), `${LIVE} did not list ${name} as skipped: got ${skipped.join(', ') || 'no skipped test'}\n${run.output}`);
}

// control runs the checks above on real output, brought to the requested state whether or not the
// executor already has it, and then on one defect per check.
function control(mode) {
  const image = {type: 'image', source: {type: 'base64', media_type: 'image/png', data: 'QUJD'}};
  const events = observe('reads', [{file: 'a.png', content: [image]}, {file: 'notes.txt', content: 'plain text'}]);
  assert.equal(tools(events).length, 2, 'executor_tool events of two scripted Read calls');
  const received = observe('prompts');
  const described = observe('describe');
  const live = runLive();
  const skip = '--- SKIP: TestLiveImages/control (0.00s)';
  const fields = Object.keys(tools(events)[1]);
  const wantEvents = [
    {path: 'a.png', result_images: 1, result_error: false},
    {path: 'notes.txt', result_images: 'no such field', result_error: false},
  ];
  const change = (value, edit) => {
    const copy = structuredClone(value);
    edit(copy);
    return copy;
  };
  const good = {
    described: change(described, d => { d.images = true; ROLES.forEach(r => { d.role_images[r] = true; }); }),
    received: change(received, list => list.forEach(r => { r.prompt += ' TEXT'; r.system_prompt += ' TEXT'; })),
    events: change(events, list => { tools(list)[0].result_images = 1; }),
    live: {...live, output: live.output.replace(/^PASS$/m, `    ${skip}\nPASS`)},
  };
  const checks = {
    capabilities: g => checkCapabilities(g.described),
    roles: g => checkRoles(g.described),
    limitations: g => checkLimitations(g.described, described.limitations),
    prompt: g => checkText(g.received, 'prompt', 'TEXT'),
    systemPrompt: g => checkText(g.received, 'system_prompt', 'TEXT'),
    images: g => checkImages(g.events, wantEvents),
    data: g => checkNoData(g.events, 'QUJD'),
    fields: g => checkFields(g.events, fields),
    live: g => checkLive(g.live, 'TestLiveImages/control'),
  };
  if (mode === 'good') {
    Object.values(checks).forEach(check => check(good));
    console.log('observer accepted');
    return;
  }
  const defects = {
    capabilities: g => { g.described.images = false; },
    roles: g => { g.described.role_images.review = false; },
    limitations: g => { g.described.limitations.build.pop(); },
    prompt: g => { g.received[2].prompt = received[2].prompt; },
    systemPrompt: g => { g.received[0].system_prompt = received[0].system_prompt; },
    images: g => { tools(g.events)[1].result_images = 0; },
    data: g => { tools(g.events)[0].source = image.source; },
    fields: g => { delete tools(g.events)[0].result_items; },
    live: g => { g.live.output = g.live.output.replace(skip, skip.replace('SKIP', 'PASS')); },
  };
  for (const [name, check] of Object.entries(checks)) {
    assert.throws(() => check(change(good, defects[name])), assert.AssertionError, `the ${name} check accepted its defect`);
  }
  console.log('observer rejected');
  process.exitCode = 1;
}

if (require.main === module) {
  control(process.argv[2]);
} else {
  const {When, Then} = require('@cucumber/cucumber');
  const timeout = 110000;

  When(PREFIX + 'the descriptor of the Claude Code executor is read', {timeout}, function () {
    this.described = observe('describe');
  });

  Then(PREFIX + 'Images is true in its Capabilities', function () {
    checkCapabilities(this.described);
  });

  Then(PREFIX + 'Images is true through For in each of the roles shape, build and review', function () {
    checkRoles(this.described);
  });

  Then(PREFIX + 'the limitations of the roles are exactly', function (want) {
    checkLimitations(this.described, JSON.parse(want));
  });

  When(PREFIX + 'the scripted agent tool receives the first round of the roles shape, build and review', {timeout}, function () {
    this.received = observe('prompts');
  });

  Then(PREFIX + 'for each role the prompt on its standard input contains', function (text) {
    checkText(this.received, 'prompt', text);
  });

  Then(PREFIX + 'for each role the value of --append-system-prompt contains', function (text) {
    checkText(this.received, 'system_prompt', text);
  });

  When(PREFIX + 'the scripted agent tool reports these Read calls and results', {timeout}, function (table) {
    this.events = observe('reads', table.hashes().map(r => ({file: r.path, content: JSON.parse(r.result)})));
  });

  Then(PREFIX + 'the executor_tool events state', function (table) {
    checkImages(this.events, table.hashes().map(r => ({
      path: r.path,
      result_images: r.result_images === 'no such field' ? r.result_images : Number(r.result_images),
      result_error: r.result_error === 'true',
    })));
  });

  Then(PREFIX + 'no event contains {string}', function (data) {
    checkNoData(this.events, data);
  });

  Then(PREFIX + 'apart from result_images each of these events has exactly the fields', function (fields) {
    checkFields(this.events, JSON.parse(fields));
  });

  When(PREFIX + 'the live tests run without KOGEN_LIVE_EXECUTORS', {timeout}, function () {
    this.live = runLive();
  });

  Then(PREFIX + 'they pass and list {string} as skipped', function (name) {
    checkLive(this.live, name);
  });
}
