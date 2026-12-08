const fs = require('fs');
const os = require('os');
const path = require('path');
const cp = require('child_process');
const assert = require('assert/strict');

// The Go capture runs in package claudecode through a go overlay, so no file of the checkout changes.
const source = String.raw`package claudecode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type dsrWriter struct {
	mu     sync.Mutex
	b      bytes.Buffer
	cancel context.CancelFunc
}

func (w *dsrWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	n, e := w.b.Write(p)
	w.mu.Unlock()
	if w.cancel != nil && bytes.Contains(p, []byte("retry after pause")) {
		w.cancel()
	}
	return n, e
}

func TestDownloadStallRetriedCapture(t *testing.T) {
	mode := os.Getenv("DSR_MODE")
	body := []byte("#!/bin/sh\necho '" + Version + "'\n")
	digest := sum(body)
	sent := body
	if mode == "corrupt" {
		sent = append([]byte(nil), body...)
		sent[len(sent)-3] ^= 0xff
	}
	var bins atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + Version + "/manifest.json":
			fmt.Fprintf(w, "{\"version\":\"%s\",\"platforms\":{\"linux-x64\":{\"binary\":\"claude\",\"checksum\":%q,\"size\":%d}}}", Version, digest, len(body))
		case "/" + Version + "/linux-x64/claude":
			n := bins.Add(1)
			w.Header().Set("Content-Length", fmt.Sprint(len(body)))
			if mode == "stall-always" || mode == "stall-cancel" || (mode == "stall-once" && n == 1) {
				w.Write(body[:len(body)/2])
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				return
			}
			w.Write(sent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv(SeamEnv, srv.URL)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := &dsrWriter{}
	delay := 20 * time.Millisecond
	if mode == "stall-cancel" {
		w.cancel = cancel
		delay = 4 * time.Second
	}
	a := New(Options{Home: t.TempDir(), Stderr: w}).(*adapter)
	a.goos, a.goarch = "linux", "amd64"
	a.setDownloadIdleTimeoutForTest(150 * time.Millisecond)
	a.setDownloadRetryDelayForTest(delay)
	started := time.Now()
	err := a.ensureRuntime(ctx)
	elapsed := time.Since(started)
	time.Sleep(300 * time.Millisecond)
	detail := ""
	if err != nil {
		detail = err.Error()
	}
	w.mu.Lock()
	retries := strings.Count(w.b.String(), "retry after pause")
	w.mu.Unlock()
	raw, e := json.Marshal(map[string]any{
		"requests":  bins.Load(),
		"success":   err == nil,
		"detail":    detail,
		"retries":   retries,
		"elapsedMs": elapsed.Milliseconds(),
		"binaryURL": srv.URL + "/" + Version + "/linux-x64/claude",
	})
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(os.Getenv("DSR_RESULT"), raw, 0o600); e != nil {
		t.Fatal(e)
	}
}
`;

const MODES = {
  'stalls mid-body on the first binary request and serves the full body on the second': 'stall-once',
  'stalls mid-body on every binary request': 'stall-always',
  'sends the full body with one flipped byte': 'corrupt',
  "stalls mid-body on the first binary request while the caller's context expires during the pause": 'stall-cancel',
};

function run(description) {
  const mode = MODES[description];
  assert.ok(mode, `download-stall-retried: unknown server description ${JSON.stringify(description)}`);
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'download-stall-retried-'));
  try {
    const target = path.resolve('executor/claudecode/download_stall_retried_capture_test.go');
    const fixture = path.join(root, 'capture_test.go');
    const result = path.join(root, 'result.json');
    const overlay = path.join(root, 'overlay.json');
    fs.writeFileSync(fixture, source);
    fs.writeFileSync(overlay, JSON.stringify({Replace: {[target]: fixture}}));
    const proc = cp.spawnSync('go', ['test', '-overlay', overlay, './executor/claudecode', '-run', '^TestDownloadStallRetriedCapture$', '-count=1', '-timeout=60s'], {
      encoding: 'utf8',
      env: {...process.env, DSR_MODE: mode, DSR_RESULT: result},
      timeout: 100000,
    });
    assert.equal(proc.status, 0, `TestDownloadStallRetriedCapture: go test ./executor/claudecode -run ^TestDownloadStallRetriedCapture$ exited ${proc.status}: ${proc.error || ''}\n${proc.stdout}${proc.stderr}`);
    assert.ok(fs.existsSync(result), 'TestDownloadStallRetriedCapture wrote no result: go test ./executor/claudecode ran it zero times or skipped it');
    return JSON.parse(fs.readFileSync(result, 'utf8'));
  } finally {
    fs.rmSync(root, {recursive: true, force: true});
  }
}

const show = (r) => JSON.stringify(r);
const checks = {
  requests: (r, n) => assert.equal(r.requests, n, `binary requests: ${show(r)}`),
  retries: (r, n) => assert.equal(r.retries, n, `retry after pause lines: ${show(r)}`),
  succeeded: (r) => assert.equal(r.success, true, `install did not succeed: ${show(r)}`),
  failed: (r) => assert.equal(r.success, false, `install did not fail: ${show(r)}`),
  contains: (r, text) => assert.ok(r.detail.includes(text), `error lacks ${JSON.stringify(text)}: ${show(r)}`),
  lacks: (r, text) => assert.ok(!r.detail.includes(text), `error contains ${JSON.stringify(text)}: ${show(r)}`),
  names: (r) => assert.ok(r.binaryURL && r.detail.includes(r.binaryURL), `error lacks the binary URL: ${show(r)}`),
  context: (r) => assert.ok(/executor\/(interrupted|deadline)/.test(r.detail), `error is not a context failure: ${show(r)}`),
  prompt: (r) => assert.ok(r.elapsedMs < 2500, `install returned after the 4 s pause began to elapse: ${show(r)}`),
};

module.exports = {run, checks};

if (require.main === module) {
  const base = {requests: 1, success: false, detail: '', retries: 0, elapsedMs: 100, binaryURL: 'http://127.0.0.1:1/2.1.318/linux-x64/claude'};
  const stallDetail = (n) => `executor/unavailable: cannot download Claude Code 2.1.318 from ${base.binaryURL}: connection stalled; ${n} attempts`;
  const cases = [
    {name: 'single stall', good: {...base, requests: 2, success: true, retries: 1}, bad: {...base, requests: 1, success: false, retries: 0, detail: stallDetail(1)},
     run: (r) => { checks.requests(r, 2); checks.retries(r, 1); checks.succeeded(r); }},
    {name: 'persistent stall', good: {...base, requests: 3, retries: 2, detail: stallDetail(3)}, bad: {...base, requests: 1, retries: 0, detail: 'connection stalled'},
     run: (r) => { checks.requests(r, 3); checks.retries(r, 2); checks.failed(r); checks.contains(r, 'connection stalled'); checks.names(r); checks.contains(r, '3 attempts'); checks.contains(r, 'executor/unavailable'); }},
    {name: 'corrupt body', good: {...base, requests: 1, detail: 'executor/unavailable: the downloaded Claude Code 2.1.318 does not match its pinned SHA-256; nothing was installed'}, bad: {...base, requests: 3, retries: 2, detail: 'does not match its pinned SHA-256; 3 attempts'},
     run: (r) => { checks.requests(r, 1); checks.retries(r, 0); checks.failed(r); checks.contains(r, 'does not match its pinned SHA-256'); }},
    {name: 'cancel in pause', good: {...base, requests: 1, retries: 1, elapsedMs: 400, detail: 'executor/interrupted: the task was interrupted'}, bad: {...base, requests: 1, retries: 1, elapsedMs: 4300, detail: 'executor/interrupted: the task was interrupted'},
     run: (r) => { checks.requests(r, 1); checks.failed(r); checks.context(r); checks.lacks(r, 'connection stalled'); checks.prompt(r); }},
  ];
  if (process.argv[2] === 'good') {
    for (const c of cases) c.run(c.good);
    console.log('good reports accepted');
  } else if (process.argv[2] === 'bad') {
    for (const c of cases) {
      let rejected = false;
      try { c.run(c.bad); } catch { rejected = true; }
      if (!rejected) { console.log('observer missed ' + c.name); process.exit(0); }
    }
    console.log('bad reports rejected');
    process.exitCode = 1;
  }
}
