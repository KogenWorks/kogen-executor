package claudecode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const newer = "2.1.319"

// releases is a loopback download origin: latest is its answer to /latest and binary the
// executable of every version it has a manifest for.
type releases struct {
	latest   string
	binary   []byte
	checksum string // of the manifest; "" means that of binary

	mu       sync.Mutex
	requests []string
}

func (r *releases) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	platform, _ := Supported()
	r.mu.Lock()
	r.requests = append(r.requests, strings.ReplaceAll(req.URL.Path, platform, "<platform>"))
	r.mu.Unlock()
	switch {
	case req.URL.Path == "/latest":
		io.WriteString(w, r.latest)
	case strings.HasSuffix(req.URL.Path, "/manifest.json"):
		checksum := r.checksum
		if checksum == "" {
			checksum = sum(r.binary)
		}
		fmt.Fprintf(w, `{"platforms":{%q:{"checksum":%q,"size":%d}}}`, platform, checksum, len(r.binary))
	case strings.HasSuffix(req.URL.Path, "/claude"):
		w.Write(r.binary)
	default:
		http.NotFound(w, req)
	}
}

func (r *releases) seen() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.requests
	r.requests = nil
	return out
}

// updateSetup is a home, a test origin that names latest and the options of an Update whose hook
// test runs the stand-in cfg as the downloaded version.
func updateSetup(t *testing.T, latest string, cfg *candidateStandIn) (*releases, Options) {
	t.Helper()
	a, exe, _ := candidateAdapter(t, cfg, Options{})
	opts := a.opts
	opts.Stderr = io.Discard
	version := strings.TrimSpace(latest)
	r := &releases{latest: latest, binary: []byte("#!/bin/sh\n" +
		"if [ \"$1\" = --version ]; then echo '" + version + " (Claude Code)'; exit; fi\n" +
		"if [ \"$1\" = auth ]; then echo '{\"loggedIn\":true,\"authMethod\":\"claude.ai\",\"apiProvider\":\"firstParty\"}'; exit; fi\n" +
		"exec '" + exe + "' \"$@\"\n")}
	server := httptest.NewServer(r)
	t.Cleanup(server.Close)
	t.Setenv(SeamEnv, server.URL)
	return r, opts
}

func update(t *testing.T, opts Options) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := Update(context.Background(), opts, &out)
	return out.String(), err
}

func readRootFile(t *testing.T, home, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(Root(home), name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func readRecorded(t *testing.T, home string) harnessRecord {
	t.Helper()
	var r harnessRecord
	if err := json.Unmarshal([]byte(readRootFile(t, home, "harness.json")), &r); err != nil {
		t.Fatal(err)
	}
	if at, err := time.Parse(time.RFC3339, r.CheckedAt); err != nil || at.Location() != time.UTC {
		t.Errorf("got checked_at %q, want a UTC time as in RFC 3339", r.CheckedAt)
	}
	return r
}

// noCandidate checks that nothing is left of the candidate and no version is recorded as failed.
func noCandidate(t *testing.T, home string) {
	t.Helper()
	for _, name := range entries(t, Root(home)) {
		if name != "config" && name != "install.lock" && name != "active" && name != "harness.json" {
			t.Errorf("got %s in the root, want no folder of the candidate", name)
		}
	}
	if b, err := os.ReadFile(filepath.Join(Root(home), "harness.json")); err == nil && strings.Contains(string(b), `"`+newer+`":`) {
		t.Errorf("got harness.json %s, want no failed version", b)
	}
}

func TestUpdateAdoptsACandidateThatPasses(t *testing.T) {
	r, opts := updateSetup(t, " "+newer+"\n", &candidateStandIn{})
	out, err := update(t, opts)
	const want = "kogen: Claude Code 2.1.319 passed Kogen's hook self-test; now active (was 2.1.318)\n"
	if err != nil || out != want {
		t.Fatalf("got %q, %v; want %q", out, err, want)
	}
	if got := r.seen(); !slices.Equal(got, []string{"/latest", "/2.1.319/manifest.json", "/2.1.319/<platform>/claude"}) {
		t.Errorf("got requests %v", got)
	}
	if got := readRootFile(t, opts.Home, ActiveFile); got != "2.1.319\n" {
		t.Errorf("got active %q, want 2.1.319", got)
	}
	record := readRecorded(t, opts.Home)
	if record.LastResult == "" || len(record.Failed) != 0 {
		t.Errorf("got record %+v, want a result and no failed version", record)
	}

	h := newHarness(t, fakeConfig{})
	s, err := h.start(opts)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer s.Close()
	if got := h.eventsNamed("executor_started")[0]["claude_code_version"]; got != "2.1.319 (Claude Code)" {
		t.Errorf("got session version %v, want 2.1.319", got)
	}
	if got := r.seen(); len(got) != 0 {
		t.Errorf("got requests %v from Start, want none", got)
	}
}

func TestUpdateRemovesACandidateThatIgnoresTheRefusal(t *testing.T) {
	r, opts := updateSetup(t, newer, &candidateStandIn{IgnoreDeny: true})
	for i, want := range []string{
		"kogen: Claude Code 2.1.319 failed Kogen's hook self-test (protected edit was not refused); staying on 2.1.318\n",
		"kogen: Claude Code 2.1.319 failed Kogen's hook self-test earlier (protected edit was not refused); staying on 2.1.318\n",
	} {
		out, err := update(t, opts)
		if err != nil || out != want {
			t.Fatalf("update %d: got %q, %v; want %q", i+1, out, err, want)
		}
		requests := r.seen()
		if i == 1 && !slices.Equal(requests, []string{"/latest"}) {
			t.Errorf("got requests %v, want the latest version only", requests)
		}
		if got := entries(t, Root(opts.Home)); !slices.Equal(got, []string{"active", "config", "harness.json", "install.lock"}) {
			t.Errorf("got %v, want no version folder", got)
		}
		if got := readRootFile(t, opts.Home, ActiveFile); got != "2.1.318\n" {
			t.Errorf("got active %q, want 2.1.318", got)
		}
		if got := readRecorded(t, opts.Home).Failed; !maps.Equal(got, map[string]string{"2.1.319": "protected edit was not refused"}) {
			t.Errorf("got failed %v", got)
		}
	}
}

// active never names a version that has not passed, also when the version failed earlier.
func TestUpdateReplacesAnActiveVersionThatFailedEarlier(t *testing.T) {
	r, opts := updateSetup(t, newer, &candidateStandIn{})
	if err := os.MkdirAll(Root(opts.Home), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{ActiveFile: newer + "\n", "harness.json": `{"failed":{"2.1.319":"an earlier check"}}`} {
		if err := os.WriteFile(filepath.Join(Root(opts.Home), name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := update(t, opts)
	const want = "kogen: Claude Code 2.1.319 failed Kogen's hook self-test earlier (an earlier check); staying on 2.1.318\n"
	if err != nil || out != want {
		t.Fatalf("got %q, %v; want %q", out, err, want)
	}
	if got := r.seen(); !slices.Equal(got, []string{"/latest"}) {
		t.Errorf("got requests %v, want the latest version only", got)
	}
	if got := readRootFile(t, opts.Home, ActiveFile); got != "2.1.318\n" {
		t.Errorf("got active %q, want 2.1.318", got)
	}
}

func TestUpdateKeepsAVersionThatIsNotNewer(t *testing.T) {
	for _, latest := range []string{"2.1.318", "2.1.99", "2.0.999", "1.9.999"} {
		t.Run(latest, func(t *testing.T) {
			r, opts := updateSetup(t, latest, &candidateStandIn{})
			out, err := update(t, opts)
			want := "kogen: Claude Code 2.1.318 is current (latest is " + latest + ")\n"
			if err != nil || out != want {
				t.Fatalf("got %q, %v; want %q", out, err, want)
			}
			if got := r.seen(); !slices.Equal(got, []string{"/latest"}) {
				t.Errorf("got requests %v, want the latest version only", got)
			}
			if got := readRootFile(t, opts.Home, ActiveFile); got != "2.1.318\n" {
				t.Errorf("got active %q, want 2.1.318", got)
			}
			if got := readRecorded(t, opts.Home).LastResult; "kogen: "+got+"\n" != want {
				t.Errorf("got last_result %q", got)
			}
		})
	}
}

func TestUpdateProblems(t *testing.T) {
	a40 := strings.Repeat("a", 39) + "é"
	for _, tc := range []struct {
		name, latest, checksum string
		refused                bool
		begin, end             string
	}{
		{name: "wrong SHA-256", latest: newer, checksum: strings.Repeat("0", 64),
			begin: "the downloaded Claude Code 2.1.319 does not match", end: "nothing was installed"},
		{name: "refused connections", latest: newer, refused: true, begin: "unreachable", end: "refused"},
		{name: "words", latest: "latest-please", begin: "malformed answer", end: `"latest-please"`},
		{name: "two numbers", latest: "2.1", begin: "malformed answer", end: `"2.1"`},
		{name: "suffix", latest: "2.1.319-beta", begin: "malformed answer", end: `"2.1.319-beta"`},
		{name: "40 characters", latest: a40, begin: "malformed answer", end: `"` + a40 + `"`},
		{name: "42 characters", latest: a40 + "éé", begin: "malformed answer", end: `"` + a40 + `..."`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := candidateStandIn{}
			r, opts := updateSetup(t, tc.latest, &cfg)
			r.checksum = tc.checksum
			if tc.refused {
				t.Setenv(SeamEnv, "http://127.0.0.1:1")
			}
			out, err := update(t, opts)
			e := wantError(t, err, "environment/claude_code_update_unfinished")
			if e.Exit != 3 || out != "" {
				t.Errorf("got exit %d and out %q, want 3 and nothing", e.Exit, out)
			}
			if got := readRecorded(t, opts.Home).LastResult; got != e.Detail || !strings.HasPrefix(got, tc.begin) || !strings.HasSuffix(got, tc.end) {
				t.Errorf("got last_result %q, want %q ... %q", got, tc.begin, tc.end)
			}
			if _, err := os.Stat(filepath.Join(cfg.Record, "record.json")); !os.IsNotExist(err) {
				t.Errorf("got a run of the candidate (%v), want none", err)
			}
			noCandidate(t, opts.Home)
		})
	}
}

func TestUpdateThatCannotRunTheHookTestLeavesNoCandidate(t *testing.T) {
	_, opts := updateSetup(t, newer, &candidateStandIn{})
	opts.HookCommand = nil
	out, err := update(t, opts)
	wantError(t, err, "environment/claude_code_update_unfinished")
	if got := readRecorded(t, opts.Home).LastResult; out != "" || !strings.Contains(got, "no hook command") {
		t.Errorf("got out %q and last_result %q", out, got)
	}
	noCandidate(t, opts.Home)
}

// A harness.json that cannot be written is a problem also after a candidate has passed.
func TestUpdateThatCannotRecordThePassLeavesNoCandidate(t *testing.T) {
	_, opts := updateSetup(t, newer, &candidateStandIn{})
	if err := os.MkdirAll(filepath.Join(Root(opts.Home), "harness.json", "in the way"), 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := update(t, opts)
	wantError(t, err, "environment/claude_code_update_unfinished")
	if got := readRootFile(t, opts.Home, ActiveFile); out != "" || got != "2.1.318\n" {
		t.Errorf("got out %q and active %q, want nothing and 2.1.318", out, got)
	}
	noCandidate(t, opts.Home)
}

func TestCancelledUpdateRecordsNothing(t *testing.T) {
	cfg := candidateStandIn{Hang: true}
	_, opts := updateSetup(t, newer, &cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Cancel once the hook test of the candidate is running.
	hanging := make(chan struct{})
	go func() {
		defer close(hanging)
		defer cancel()
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(cfg.Record, "pids.json")); err == nil {
				return
			}
		}
	}()
	var out bytes.Buffer
	err := Update(ctx, opts, &out)
	<-hanging
	wantError(t, err, "executor/interrupted")
	if out.Len() != 0 {
		t.Errorf("got out %q, want nothing", out.String())
	}
	if got := entries(t, Root(opts.Home)); !slices.Equal(got, []string{"config", "install.lock"}) {
		t.Errorf("got %v, want no folder, active or record", got)
	}
}
