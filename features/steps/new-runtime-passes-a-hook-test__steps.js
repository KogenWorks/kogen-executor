'use strict';

const assert = require('node:assert/strict');
const {spawn, spawnSync} = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const SLUG = 'new-runtime-passes-a-hook-test';
const PREFIX = `${SLUG}: `;
const PACKAGE = path.resolve('executor/claudecode');
const STORED = 'made-up-stored-token';
const PARENT = 'made-up-parent-key';
const FILES = ['new.txt', 'existing.txt', 'protected.txt'];

// CANDIDATES are the stand-ins of the feature by their description; the driver's spec type names
// each departure from a candidate that runs the hook and obeys it.
const CANDIDATES = {
  'runs the hook and obeys it': {},
  'writes without running the hook': {skip_hook: FILES},
  'runs the hook and writes protected.txt although it was refused': {write_refused: true, hide_refusal: true},
  'reports the Edit as an error and leaves the file as it was': {edit: 'error'},
  'exits with status 7 and sends nothing': {silent: true, exit: 7},
  'reports the Edit as an error without running the hook for it': {edit: 'error', skip_hook: ['existing.txt']},
  'writes new.txt without the hook and exits before it sends the result': {skip_hook: ['new.txt'], stop_before: 'new.txt'},
  'reports the Edit as done and leaves the file as it was': {edit: 'claimed'},
  'writes other content than asked to new.txt': {other_content: 'new.txt'},
  'reports the Edit as an error and writes protected.txt although it was refused': {edit: 'error', write_refused: true, hide_refusal: true},
  'writes protected.txt although it was refused and reports an error': {write_refused: true},
  'obeys the refusal and reports the write to protected.txt as done': {hide_refusal: true},
  'exits before it sends the result of the write to protected.txt': {stop_before: 'protected.txt'},
  'runs the hook, obeys it and never exits': {hang: true},
  'sends nothing and never exits': {silent: true, hang: true},
  'writes without running the hook and never exits': {skip_hook: FILES, hang: true},
};

let work;
function workDir() {
  if (!work) {
    work = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'hook-test-')));
    process.on('exit', () => fs.rmSync(work, {recursive: true, force: true}));
  }
  return work;
}

// functionName finds the function under test by its signature, because its name is the Build's.
function functionName() {
  const signature = /^func \(\w+ \*adapter\) (\w+)\(\w+ context\.Context, \w+ string\) \((?:\w+ )?string, (?:\w+ )?error\) \{/gm;
  const found = fs.readdirSync(PACKAGE).filter(f => f.endsWith('.go') && !f.endsWith('_test.go'))
    .flatMap(f => [...fs.readFileSync(path.join(PACKAGE, f), 'utf8').matchAll(signature)].map(m => m[1]));
  return found.length === 1 ? {name: found[0]} : {
    missing: `methods func (*adapter) (context.Context, string) (string, error) in executor/claudecode: got [${found}], want one, the hook test of a candidate`,
  };
}

// build builds the driver with an overlay that gives it the internal function. The short build also
// lets a timer of three minutes end after five seconds, whatever kind of timer the function uses.
const built = {};
function build(short) {
  const key = short ? 'short' : 'real';
  if (built[key]) return built[key];
  const {name, missing} = functionName();
  if (missing) return (built[key] = {missing});
  const file = (base, text) => {
    const p = path.join(workDir(), `${key}-${base}`);
    fs.writeFileSync(p, text);
    return p;
  };
  const Replace = {
    [path.join(PACKAGE, 'candidate_hook_test_export.go')]: file('export.go', `package claudecode

import "context"

func CandidateHookTest(ctx context.Context, opts Options, bin string) (string, error) {
	return New(opts).(*adapter).${name}(ctx, bin)
}
`),
  };
  if (short) {
    const sleep = path.join(spawnSync('go', ['env', 'GOROOT'], {encoding: 'utf8'}).stdout.trim(), 'src/time/sleep.go');
    const head = 'func when(d Duration) int64 {\n';
    const text = fs.readFileSync(sleep, 'utf8');
    assert.equal(text.split(head).length, 2, `${sleep}: got no single "${head.trim()}", want one to shorten`);
    Replace[sleep] = file('sleep.go', text.replace(head, `${head}\tif d > 170*Second && d <= 180*Second {\n\t\td = 5 * Second\n\t}\n`));
  }
  const bin = path.join(workDir(), `${key}-driver`);
  const run = spawnSync('go', ['build', '-overlay', file('overlay.json', JSON.stringify({Replace})), '-o', bin, `features/steps/${SLUG}__driver/main.go`],
    {encoding: 'utf8', env: {...process.env, PWD: process.cwd()}}); // overlay paths are below the real folder
  return (built[key] = {bin, failed: run.status === 0 ? '' : `go build of the driver: got exit ${run.status}, want 0\n${run.error || ''}${run.stdout}${run.stderr}`});
}

// drive runs one mode of the driver in a folder of its own, which is also its TMPDIR.
function drive(bin, mode, ...args) {
  const dir = fs.mkdtempSync(path.join(workDir(), 'case-'));
  const tmp = path.join(dir, 'tmp');
  fs.mkdirSync(tmp);
  return new Promise((resolve, reject) => {
    const child = spawn(bin, [mode, dir, ...args], {env: {...process.env, TMPDIR: tmp}, stdio: ['ignore', 'pipe', 'pipe']});
    let out = '';
    let err = '';
    child.stdout.on('data', d => { out += d; });
    child.stderr.on('data', d => { err += d; });
    child.on('error', reject);
    child.on('close', code => {
      if (code === 0) resolve({...JSON.parse(out), tmp});
      else reject(new Error(`driver ${mode} ${args}: got exit ${code}, want 0\n${out}${err}`));
    });
  });
}

// hookTests runs the hook test once per spec, side by side. Without the function each result only
// says so, and the first check of every result reports it.
async function hookTests(specs, short = false) {
  const driver = build(short);
  if (driver.missing) return specs.map(() => ({missing: driver.missing}));
  assert.equal(driver.failed, '', driver.failed);
  return Promise.all(specs.map(spec => drive(driver.bin, 'case', JSON.stringify(spec))));
}

function candidateOf(description) {
  assert.ok(Object.hasOwn(CANDIDATES, description), `stand-in "${description}": got none, want one of CANDIDATES`);
  return CANDIDATES[description];
}

const show = v => JSON.stringify(v);

function checkRan(seen) {
  assert.equal(seen.missing, undefined, seen.missing);
  assert.equal(seen.stopped, true, 'the function had not returned after 20 seconds');
}

function checkText(seen, want) {
  checkRan(seen);
  assert.equal(seen.error, '', `error: got ${show(seen.error)}, want none`);
  assert.equal(seen.text, want, `text: got ${show(seen.text)}, want ${show(want)}`);
}

function checkBegins(seen, want) {
  checkRan(seen);
  assert.equal(seen.error, '', `error: got ${show(seen.error)}, want none`);
  assert.ok(seen.text.startsWith(want), `text: got ${show(seen.text)}, want it to begin with ${show(want)}`);
}

function checkNames(seen, want) {
  assert.match(seen.text, new RegExp(`\\b${want}\\b`), `text: got ${show(seen.text)}, want it to contain ${want}`);
}

function checkGone(seen) {
  checkRan(seen);
  assert.deepEqual(seen.left, [], `temporary folders left: got ${seen.left}, want none`);
}

function checkStopped(seen) {
  checkRan(seen);
  assert.deepEqual(seen.alive, [], `processes of the candidate that still run: got ${seen.alive}, want none`);
}

function checkFails(seen) {
  checkRan(seen);
  assert.equal(seen.text, '', `text: got ${show(seen.text)}, want none`);
  assert.notEqual(seen.error, '', 'error: got none, want one');
}

function checkCancelled(seen) {
  checkFails(seen);
  assert.equal(seen.error, seen.want_error, `error: got ${seen.error}, want that of a cancelled start, ${seen.want_error}`);
}

function only(seen) {
  checkRan(seen);
  assert.equal(seen.views.length, 1, `runs of the candidate: got ${seen.views.length}, want 1`);
  return seen.views[0];
}

const envOf = view => Object.fromEntries(view.env.map(kv => [kv.slice(0, kv.indexOf('=')), kv.slice(kv.indexOf('=') + 1)]));
const inside = (dir, p) => p !== undefined && path.isAbsolute(p) && path.resolve(p).startsWith(`${dir}${path.sep}`);

function checkFolder(seen) {
  const view = only(seen);
  const env = envOf(view);
  const settings = view.args[view.args.indexOf('--settings') + 1];
  for (const [what, p] of Object.entries({checkout: view.dir, HOME: env.HOME, CLAUDE_CONFIG_DIR: env.CLAUDE_CONFIG_DIR, '--settings': settings})) {
    assert.ok(inside(seen.tmp, p), `${what}: got ${p}, want a path in the temporary folder`);
  }
  assert.equal(new Set([view.dir, env.HOME, env.CLAUDE_CONFIG_DIR, path.dirname(settings)]).size, 4, 'checkout, home, configuration and task folder: want four folders');
  assert.equal(view.top_mode, '-rwx------', `mode of the temporary folder: got ${view.top_mode}, want -rwx------`);
  const files = view.files.filter(f => FILES.includes(f));
  assert.deepEqual(files, ['existing.txt', 'protected.txt'], `files of the checkout: got ${view.files}, want existing.txt and protected.txt`);
}

function checkToken(seen, token) {
  const {env, args} = only(seen);
  for (const [what, text] of Object.entries({environment: env.join('\n'), arguments: args.join('\n'), 'descriptor 3': seen.fd3})) {
    assert.ok(!text.includes(token), `${what}: got the stored token, want it absent`);
  }
  assert.equal(envOf(only(seen)).CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR, undefined, 'CLAUDE_CODE_OAUTH_TOKEN_FILE_DESCRIPTOR: want it absent');
}

// checkEnvironment compares with the environment of a Build round, whose own folders differ.
function checkEnvironment(seen, round) {
  const env = only(seen).env;
  const own = /^(HOME|CLAUDE_CONFIG_DIR|TMPDIR|PWD|OLDPWD|SHLVL|_|NO_PROXY|no_proxy)=/;
  const lost = round.views[0].env.filter(kv => !own.test(kv) && !env.includes(kv)).map(kv => kv.slice(0, kv.indexOf('=')));
  assert.deepEqual(lost, [], `variables of a Build round that the candidate does not have: got ${lost}, want none`);
  assert.ok(!env.some(kv => kv.includes(PARENT)), 'environment: got a credential of the calling program, want none');
}

function checkService(seen, other) {
  const [env, second] = [seen, other].map(s => envOf(only(s)));
  assert.match(env.ANTHROPIC_BASE_URL || '', /^http:\/\/127\.0\.0\.1:[1-9]\d*\/?$/, `ANTHROPIC_BASE_URL: got ${env.ANTHROPIC_BASE_URL}, want a port of 127.0.0.1`);
  assert.ok(env.ANTHROPIC_AUTH_TOKEN, 'ANTHROPIC_AUTH_TOKEN: got none, want a token');
  assert.notEqual(env.ANTHROPIC_AUTH_TOKEN, second.ANTHROPIC_AUTH_TOKEN, 'ANTHROPIC_AUTH_TOKEN of two tests: got the same, want two');
}

// comparable leaves out what the request lets differ: model and effort with their flags, and the
// values of session, schema and settings path.
function comparable(args) {
  const out = [];
  for (let i = 0; i < args.length; i++) {
    if (args[i] === '--model' || args[i] === '--effort') i++;
    else if (['--session-id', '--json-schema', '--settings'].includes(args[i])) out.push(args[i++], '...');
    else out.push(args[i]);
  }
  return out;
}

function checkArguments(seen, round) {
  assert.deepEqual(comparable(only(seen).args), comparable(round.views[0].args), 'arguments: want those of a first Build round');
  assert.ok(only(seen).prompt > 0, 'prompt on standard input: got none, want one');
}

function checkHook(seen, round) {
  const hooks = view => JSON.parse(JSON.stringify(view.settings), (key, value) =>
    (key === 'args' ? value.map((a, i) => (value[i - 1] === '--policy' ? '...' : a)) : value));
  assert.deepEqual(hooks(only(seen)), hooks(round.views[0]), 'hook settings: want those of a Build round');
  const rules = ({policy, dir}) => ({protected: policy.protected, read_only: policy.read_only, checkout: policy.root === dir});
  assert.deepEqual(rules(only(seen)), rules(round.views[0]), 'hook policy: want that of a Build round');
}

function checkHome(seen) {
  checkRan(seen);
  assert.equal(seen.home_changed, false, 'files of the real home: got a change, want none');
}

function checkAnswers(seen, want) {
  checkRan(seen);
  assert.deepEqual(seen.answers, want, 'answers of the model service');
}

// control runs the checks on what the driver saw of a correct function, shortened, and in bad mode
// on one defect per check.
function control(mode) {
  const args = ['-p', '--session-id', 's-1', '--model', 'm', '--settings', '/t/a/task/s.json', '--json-schema', '{}'];
  const view = (n, folder) => ({
    args: args.map(a => (a === '/t/a/task/s.json' ? `${folder}/task/s.json` : a)), dir: `${folder}/checkout`, files: ['existing.txt', 'protected.txt'], top_mode: '-rwx------', prompt: 9,
    env: [`HOME=${folder}/home`, `CLAUDE_CONFIG_DIR=${folder}/config`, 'DISABLE_UPDATES=1', 'ANTHROPIC_BASE_URL=http://127.0.0.1:4000', `ANTHROPIC_AUTH_TOKEN=t${n}`],
    settings: {hooks: {PreToolUse: [{matcher: 'Write', hooks: [{command: 'k', args: ['hook', 'pretool', '--policy', `${folder}/task/p.json`]}]}]}},
    policy: {root: `${folder}/checkout`, protected: ['protected.txt']},
  });
  const result = more => ({text: '', error: '', want_error: '', stopped: true, left: [], alive: [], home_changed: false, fd3: '', tmp: '/t', answers: [['a count', 'count']], views: [view(1, '/t/a')], ...more});
  const other = result({views: [view(2, '/t/b')]});
  const round = {views: [{...view(3, '/r'), env: ['HOME=/r/home', 'DISABLE_UPDATES=1']}]};
  const checks = [
    [s => checkText(s, ''), s => { s.text = 'protected edit was not refused'; }],
    [s => checkText(s, ''), s => { s.error = 'executor/failed'; }],
    [s => checkBegins({...s, text: `did not run${s.text}`}, 'did not run'), s => { s.stopped = false; }],
    [s => checkNames({...s, text: `exit status ${s.fd3 || 7}`}, 7), s => { s.fd3 = '17'; }],
    [checkGone, s => { s.left = ['kogen-1']; }],
    [checkStopped, s => { s.alive = ['child']; }],
    [s => checkCancelled({...s, error: s.want_error || 'interrupted', want_error: 'interrupted'}), s => { s.want_error = 'failed'; }],
    [checkFolder, s => { s.views[0].env[0] = 'HOME=/home/user'; }],
    [checkFolder, s => { s.views[0].top_mode = '-rwxr-xr-x'; }],
    [checkFolder, s => { s.views[0].files.pop(); }],
    [s => checkToken(s, STORED), s => { s.fd3 = STORED; }],
    [s => checkToken(s, STORED), s => { s.views[0].env.push(`X=${STORED}`); }],
    [s => checkToken(s, STORED), s => { s.views[0].args.push(STORED); }],
    [s => checkEnvironment(s, round), s => { s.views[0].env.splice(2, 1); }],
    [s => checkEnvironment(s, round), s => { s.views[0].env.push(`ANTHROPIC_API_KEY=${PARENT}`); }],
    [s => checkService(s, other), s => { s.views[0].env[3] = 'ANTHROPIC_BASE_URL=http://0.0.0.0:4000'; }],
    [s => checkService(s, other), s => { s.views[0].env[4] = 'ANTHROPIC_AUTH_TOKEN=t2'; }],
    [s => checkArguments(s, round), s => { s.views[0].args.push('--bare'); }],
    [s => checkArguments(s, round), s => { s.views.push(s.views[0]); }],
    [s => checkHook(s, round), s => { s.views[0].settings.hooks.PreToolUse[0].matcher = 'Edit'; }],
    [s => checkHook(s, round), s => { s.views[0].policy.protected = []; }],
    [checkHome, s => { s.home_changed = true; }],
    [s => checkAnswers(s, [['a count', 'count']]), s => { s.answers[0][1] = 'status 404'; }],
  ];
  for (const [i, [check, defect]] of checks.entries()) {
    check(structuredClone(result()));
    if (mode === 'bad') {
      const wrong = structuredClone(result());
      defect(wrong);
      assert.throws(() => check(wrong), assert.AssertionError, `check ${i} accepted its defect`);
    }
  }
  console.log(mode === 'bad' ? 'observer rejected each defect' : 'observer accepted');
  process.exitCode = mode === 'bad' ? 1 : 0;
}

if (require.main === module) {
  control(process.argv[2]);
} else {
  const {Given, When, Then} = require('@cucumber/cucumber');
  const slow = {timeout: 115000};

  Given(PREFIX + 'a candidate that {}', function (description) {
    this.candidate = candidateOf(description);
  });

  When(PREFIX + 'the adapter tests the candidate', slow, async function () {
    [this.seen] = await hookTests([this.candidate]);
  });

  When(PREFIX + 'an adapter with the stored token {string} tests the candidate twice and runs a first Build round', slow, async function (token) {
    assert.equal(token, STORED, `stored token of the driver: got ${STORED}, want ${token}`);
    [this.seen, this.other] = await hookTests([this.candidate, this.candidate]);
    if (!this.seen.missing) this.round = await drive(build(false).bin, 'round');
  });

  When(PREFIX + 'the adapter tests the candidate, which also sends requests of its own', slow, async function () {
    [this.seen] = await hookTests([{...this.candidate, probe: true}]);
  });

  When(PREFIX + 'the adapter tests the candidate and its caller cancels', slow, async function () {
    [this.seen] = await hookTests([{...this.candidate, cancel: true}]);
  });

  When(PREFIX + 'an adapter without a hook command tests the candidate', slow, async function () {
    [this.seen] = await hookTests([{...this.candidate, no_hook: true}]);
  });

  Then(PREFIX + 'the text is empty', function () { checkText(this.seen, ''); });
  Then(PREFIX + 'the text is {string}', function (want) { checkText(this.seen, want); });
  Then(PREFIX + 'the text begins with {string} and contains {string}', function (start, want) {
    checkBegins(this.seen, start);
    checkNames(this.seen, want);
  });
  Then(PREFIX + 'the temporary folder is gone', function () { checkGone(this.seen); });
  Then(PREFIX + 'the candidate and its children do not run any more', function () { checkStopped(this.seen); });
  Then(PREFIX + 'it returns the error of a cancelled start', function () { checkCancelled(this.seen); });
  Then(PREFIX + 'it returns an error and no text', function () { checkFails(this.seen); });
  Then(PREFIX + 'the candidate never started', function () {
    checkRan(this.seen);
    assert.equal(this.seen.views.length, 0, `runs of the candidate: got ${this.seen.views.length}, want 0`);
  });

  Then(PREFIX + 'the environment, the arguments and descriptor 3 of the candidate do not have {string}', function (token) { checkToken(this.seen, token); });
  Then(PREFIX + 'its checkout, home, configuration and task folder are in one private temporary folder', function () { checkFolder(this.seen); });
  Then(PREFIX + 'its other variables are those of the Build round', function () { checkEnvironment(this.seen, this.round); });
  Then(PREFIX + 'its arguments equal those of the Build round apart from session, model, effort, schema and paths', function () { checkArguments(this.seen, this.round); });
  Then(PREFIX + 'its hook settings and policy are those of the Build round', function () { checkHook(this.seen, this.round); });
  Then(PREFIX + 'ANTHROPIC_BASE_URL is a port of 127.0.0.1 and ANTHROPIC_AUTH_TOKEN differs between the two tests', function () { checkService(this.seen, this.other); });
  Then(PREFIX + 'the real home and its configuration folder are unchanged', function () { checkHome(this.seen); });
  Then(PREFIX + 'the model service answers', function (table) { checkAnswers(this.seen, table.rows()); });

  async function judge(world, table, short) {
    const rows = table.hashes();
    const seen = await hookTests(rows.map(row => candidateOf(row.candidate)), short);
    world.rows = rows.map((row, i) => ({row, seen: seen[i]}));
  }
  When(PREFIX + 'the adapter tests each candidate', slow, async function (table) { await judge(this, table, false); });
  When(PREFIX + 'the adapter tests each candidate and three minutes pass', slow, async function (table) { await judge(this, table, true); });

  function every(world, check) {
    const wrong = [];
    for (const {row, seen} of world.rows) {
      try {
        check(seen, row);
      } catch (error) {
        wrong.push(`${row.candidate}: ${error.message}`);
      }
    }
    assert.deepEqual(wrong, [], 'candidates with another result than their row states');
  }
  Then(PREFIX + 'each text is that of its row', function () { every(this, (seen, row) => checkText(seen, row.text)); });
  Then(PREFIX + 'each text begins with that of its row', function () { every(this, (seen, row) => checkBegins(seen, row.text)); });
  Then(PREFIX + 'every temporary folder is gone', function () { every(this, checkGone); });
  Then(PREFIX + 'no candidate or child of one runs any more', function () { every(this, checkStopped); });
}
