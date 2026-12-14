package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/KogenAI/kogen-loop/provider"
	"github.com/KogenAI/kogen-loop/sys"
)

// TestBudgetRoleConstants holds the response budget of each role: Build and Review get the
// fixed ten minutes; a client nothing configured keeps zero and so the loop's thirty minutes.
// The run record names the effective budget.
func TestBudgetRoleConstants(t *testing.T) {
	if BuildReviewBudget != 10*time.Minute {
		t.Fatalf("Build/Review budget %s", BuildReviewBudget)
	}
	if got := ApplyBuildReview(provider.NewClient("")).ResponseBudget; got != 10*time.Minute {
		t.Fatalf("Build/Review client %s", got)
	}
	if ApplyBuildReview(nil) != nil {
		t.Fatal("nil client became a client")
	}
	if provider.NewClient("").ResponseBudget != 0 {
		t.Fatal("a new client has a budget")
	}
	for _, c := range []struct {
		client *provider.Client
		ms     int64
		text   string
	}{
		{nil, 1800000, "30 minutes"},
		{provider.NewClient(""), 1800000, "30 minutes"},
		{ApplyBuildReview(provider.NewClient("")), 600000, "10 minutes"},
	} {
		if e := BudgetEvent(c.client); e["event"] != "response_budget" || e["budget"] != c.text || e["budget_ms"] != c.ms || len(e) != 3 {
			t.Errorf("event %v, want %d %s", e, c.ms, c.text)
		}
	}
}

// TestNameBudgetExpiryNamesTheTenMinuteExpiry holds that only the ten-minute expiry is renamed:
// other durations, classes and reasons pass unchanged.
func TestNameBudgetExpiryNamesTheTenMinuteExpiry(t *testing.T) {
	got := NameBudgetExpiry(sys.Fail("provider", "unavailable", "SuperGrok response wait exceeded 10m0s", 4), 10*time.Minute).(*sys.Error)
	if got.Class != "provider" || got.Reason != "unavailable" || got.Exit != 4 || got.Detail != "SuperGrok response wait exceeded 10 minutes" {
		t.Fatalf("%+v", got)
	}
	for _, c := range []struct {
		budget time.Duration
		err    *sys.Error
	}{
		{10 * time.Minute, sys.Fail("provider", "unavailable", "ChatGPT response wait exceeded 2s", 4)},
		{10 * time.Minute, sys.Fail("provider", "unavailable", "ChatGPT response wait exceeded 30 minutes", 4)},
		{10 * time.Minute, sys.Fail("provider", "refused", "ChatGPT response wait exceeded 10m0s", 4)},
		{10 * time.Minute, sys.Fail("provider", "unavailable", "the response wait exceeded 10m0s of patience", 4)},
		{time.Second, sys.Fail("provider", "unavailable", "ChatGPT response wait exceeded 1s", 4)},
		{5 * time.Minute, sys.Fail("provider", "unavailable", "ChatGPT response wait exceeded 5m0s", 4)},
	} {
		if err := NameBudgetExpiry(c.err, c.budget); err != error(c.err) {
			t.Errorf("%q was changed: %v", c.err.Detail, err)
		}
	}
	if NameBudgetExpiry(nil, 10*time.Minute) != nil {
		t.Error("nil became an error")
	}
}

// TestNameBudgetExpiryEndsUnavailableNamingTenMinutes runs a real client whose clock passes ten
// minutes while the provider stalls.
func TestNameBudgetExpiryEndsUnavailableNamingTenMinutes(t *testing.T) {
	var mu sync.Mutex
	now := time.Now()
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		mu.Lock()
		now = now.Add(10*time.Minute + time.Second)
		mu.Unlock()
		panic(http.ErrAbortHandler)
	}))
	defer srv.Close()
	home := t.TempDir()
	dir := filepath.Join(home, ".kogen", "credentials")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	key, _ := json.Marshal(map[string]any{"provider": "anthropic", "api_key": "sk-ant-FIXTURE-KEY"})
	if err := os.WriteFile(filepath.Join(dir, "anthropic.json"), key, 0o600); err != nil {
		t.Fatal(err)
	}
	s := sys.NewWith([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "KOGEN_PROVIDER_URL=" + srv.URL, "KOGEN_AUTH_URL=" + srv.URL}, t.TempDir())
	c := ApplyBuildReview(provider.NewClient("kogen dev+12345678 (test)"))
	c.Sleep = func(context.Context, time.Duration) error { return nil }
	c.Now = clock
	req := provider.Request{
		Role: provider.Role{Provider: "anthropic", Model: "claude-sonnet-5-5", Effort: "high"}, Instructions: "policy", CacheID: "budget-test",
		Input: []any{map[string]any{"role": "user", "content": strings.Repeat("a", 10)}},
	}
	_, err := c.Respond(context.Background(), s, req, nil)
	err = NameBudgetExpiry(err, c.ResponseBudget)
	e, ok := sys.AsError(err)
	if !ok || e.Class != "provider" || e.Reason != "unavailable" || e.Exit != 4 || !strings.HasSuffix(e.Detail, "response wait exceeded 10 minutes") {
		t.Fatalf("err %v", err)
	}
}

// responseClock is the fixture's simulated clock: the client's Now seam reads it and the
// local provider advances it to spend the budget or pass a silence limit without real waits.
type responseClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *responseClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *responseClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

// attemptSink collects the provider attempt records a Respond call emits, in order.
type attemptSink struct {
	mu   sync.Mutex
	recs []map[string]any
}

func (a *attemptSink) Attempt(rec map[string]any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.recs = append(a.recs, rec)
}

func (a *attemptSink) records() []map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]map[string]any(nil), a.recs...)
}

// serveResponse is a model-free local Messages stream: one progress event is not a parsed
// delta, so ttft_ms stays null. The modes spend the absolute budget while streaming or silent,
// pass the stream-idle limit, or drop the connection after the headers.
func serveResponse(clk *responseClock, mode string, requests *int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(requests, 1)
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fl := w.(http.Flusher)
		fl.Flush()
		send := func(typ string, extra map[string]any) {
			ev := map[string]any{"type": typ}
			for k, v := range extra {
				ev[k] = v
			}
			b, _ := json.Marshal(ev)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", typ, b)
			fl.Flush()
		}
		start := func() {
			send("message_start", map[string]any{"message": map[string]any{"id": "msg_fixture", "model": "claude-sonnet-5-5",
				"usage": map[string]any{"input_tokens": 1, "cache_read_input_tokens": 0, "cache_creation_input_tokens": 0}}})
		}
		pause := func() { time.Sleep(200 * time.Millisecond) }
		switch mode {
		case "ok":
			start()
			send("content_block_start", map[string]any{"index": 0, "content_block": map[string]any{"type": "text", "text": "done"}})
			send("content_block_stop", map[string]any{"index": 0})
			send("message_delta", map[string]any{"delta": map[string]any{"stop_reason": "end_turn"}, "usage": map[string]any{"output_tokens": 2}})
			send("message_stop", nil)
		case "transport":
			panic(http.ErrAbortHandler)
		case "silent":
			pause()
			clk.Advance(BuildReviewBudget + time.Millisecond)
			panic(http.ErrAbortHandler)
		case "idle":
			start()
			pause()
			clk.Advance(181 * time.Second)
			panic(http.ErrAbortHandler)
		case "streaming":
			start()
			for i := 0; i < 8; i++ {
				pause()
				clk.Advance(75 * time.Second)
				send("content_block_start", map[string]any{"index": i, "content_block": map[string]any{"type": "text", "text": ""}})
			}
			pause()
			clk.Advance(2 * time.Second)
			send("content_block_start", map[string]any{"index": 8, "content_block": map[string]any{"type": "text", "text": ""}})
			select {
			case <-r.Context().Done():
			case <-time.After(10 * time.Second):
			}
		}
	}
}

// runResponseFixture drives one real Respond call against the local Messages stream with the
// test clock and returns the error, the attempt records the call emitted and the request count.
func runResponseFixture(t *testing.T, mode string) (error, []map[string]any, int64) {
	t.Helper()
	clk := &responseClock{now: time.Now()}
	var requests int64
	srv := httptest.NewServer(serveResponse(clk, mode, &requests))
	defer srv.Close()
	home := t.TempDir()
	dir := filepath.Join(home, ".kogen", "credentials")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	key, _ := json.Marshal(map[string]any{"provider": "anthropic", "api_key": "sk-ant-FIXTURE-KEY"})
	if err := os.WriteFile(filepath.Join(dir, "anthropic.json"), key, 0o600); err != nil {
		t.Fatal(err)
	}
	s := sys.NewWith([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "KOGEN_PROVIDER_URL=" + srv.URL, "KOGEN_AUTH_URL=" + srv.URL}, t.TempDir())
	c := ApplyBuildReview(provider.NewClient("kogen dev+12345678 (test)"))
	c.Sleep = func(context.Context, time.Duration) error { return nil }
	c.Now = clk.Now
	req := provider.Request{
		Role: provider.Role{Provider: "anthropic", Model: "claude-sonnet-5-5", Effort: "high"}, Instructions: "policy", CacheID: "classify-test",
		Input: []any{map[string]any{"role": "user", "content": strings.Repeat("a", 10)}},
	}
	sink := &attemptSink{}
	_, err := c.Respond(context.Background(), s, req, sink)
	return err, sink.records(), atomic.LoadInt64(&requests)
}

// TestClassifyResponseFailureOutcomes is the regression over the provider fixture and test
// clock: the absolute budget expiry while streaming and while silent share one cause and differ
// in stream bytes, idle and transport have their own causes, and only the budget expiry's message
// names the absolute deadline. A successful call is untouched.
func TestClassifyResponseFailureOutcomes(t *testing.T) {
	for _, c := range []struct {
		mode     string
		cause    string
		requests int64
		end      string
		positive bool
		absolute string
	}{
		{"streaming", "response_budget_expired", 1, "budget", true, " (absolute response deadline reached while still receiving stream bytes)"},
		{"silent", "response_budget_expired", 1, "budget", false, " (absolute response deadline reached with no stream bytes received)"},
		{"idle", "stream_idle_expired", 3, "idle", true, ""},
		{"transport", "transport_failure", 3, "transport", false, ""},
	} {
		t.Run(c.mode, func(t *testing.T) {
			err, attempts, requests := runResponseFixture(t, c.mode)
			if requests != c.requests {
				t.Fatalf("%s: %d requests, want %d", c.mode, requests, c.requests)
			}
			orig, ok := err.(*sys.Error)
			if !ok {
				t.Fatalf("%s: round error %v is not a *sys.Error", c.mode, err)
			}
			got := ClassifyResponseFailure(err, BuildReviewBudget, attempts)
			e, ok := got.(*sys.Error)
			if !ok {
				t.Fatalf("%s: classified %v is not a *sys.Error", c.mode, got)
			}
			if e.Class != "provider" || e.Reason != "unavailable" || e.Exit != 4 {
				t.Fatalf("%s: family %s/%s exit %d", c.mode, e.Class, e.Reason, e.Exit)
			}
			if e.ProviderFailure["response_cause"] != c.cause {
				t.Fatalf("%s: cause %v, want %s", c.mode, e.ProviderFailure["response_cause"], c.cause)
			}
			if e.ProviderFailure["end_reason"] != c.end {
				t.Fatalf("%s: end_reason %v, want %s", c.mode, e.ProviderFailure["end_reason"], c.end)
			}
			if e.ProviderFailure["ttft_ms"] != nil {
				t.Fatalf("%s: ttft_ms %v, want null (no parsed delta)", c.mode, e.ProviderFailure["ttft_ms"])
			}
			for _, k := range responseObservations {
				if _, present := e.ProviderFailure[k]; !present {
					t.Fatalf("%s: failure lacks %s", c.mode, k)
				}
			}
			bytes, _ := e.ProviderFailure["stream_bytes"].(int64)
			if c.positive && bytes <= 0 {
				t.Fatalf("%s: stream_bytes %d, want positive", c.mode, bytes)
			}
			if !c.positive && bytes != 0 {
				t.Fatalf("%s: stream_bytes %d, want zero", c.mode, bytes)
			}
			if c.absolute == "" {
				if strings.Contains(e.Detail, "absolute") {
					t.Fatalf("%s: message names the absolute deadline: %s", c.mode, e.Detail)
				}
				if e.Detail != orig.Detail {
					t.Fatalf("%s: message changed: %q -> %q", c.mode, orig.Detail, e.Detail)
				}
			} else {
				if !strings.HasSuffix(e.Detail, c.absolute) {
					t.Fatalf("%s: message %q lacks suffix %q", c.mode, e.Detail, c.absolute)
				}
				if !strings.Contains(e.Detail, "response wait exceeded 10 minutes") {
					t.Fatalf("%s: message does not name 10 minutes: %s", c.mode, e.Detail)
				}
			}
			if c.mode == "streaming" {
				last, _ := e.ProviderFailure["last_byte_ms"].(int64)
				prog, _ := e.ProviderFailure["last_progress_ms"].(int64)
				if last < 300000 || prog <= 0 {
					t.Fatalf("%s: late timing last_byte_ms %d last_progress_ms %d", c.mode, last, prog)
				}
			}
			// The classification is a copy: the round's own error keeps its diagnostic map.
			if orig.ProviderFailure != nil {
				t.Fatalf("%s: the round error's ProviderFailure was mutated: %v", c.mode, orig.ProviderFailure)
			}
		})
	}

	t.Run("success", func(t *testing.T) {
		err, attempts, requests := runResponseFixture(t, "ok")
		if err != nil || requests != 1 {
			t.Fatalf("success: err %v requests %d", err, requests)
		}
		if ClassifyResponseFailure(nil, BuildReviewBudget, attempts) != nil {
			t.Fatal("classifying a nil error returned an error")
		}
	})
}

// TestClassifyResponseFailureUnchanged holds the guards and the plain-deadline boundary: a nil
// error, a non-provider error, another budget and an error that fits no cause pass unchanged; a
// budget expiry whose last attempt did not end on the budget gets the plain deadline suffix; an
// existing diagnostic entry and the detail lines are kept.
func TestClassifyResponseFailureUnchanged(t *testing.T) {
	if ClassifyResponseFailure(nil, BuildReviewBudget, nil) != nil {
		t.Fatal("nil became an error")
	}
	complete := []map[string]any{{"end_reason": "complete", "stream_bytes": int64(5)}}
	for _, c := range []struct {
		name   string
		err    error
		budget time.Duration
	}{
		{"non-provider", sys.Fail("executor", "refused", "no", 1), BuildReviewBudget},
		{"another reason", sys.Fail("provider", "refused", "ChatGPT response wait exceeded 10m0s", 4), BuildReviewBudget},
		{"another budget", sys.Fail("provider", "unavailable", "ChatGPT response wait exceeded 5m0s", 4), 5 * time.Minute},
		{"no cause", sys.Fail("provider", "unavailable", "ChatGPT did not answer after 3 attempts: network error", 4), BuildReviewBudget},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := ClassifyResponseFailure(c.err, c.budget, complete); got != c.err {
				t.Fatalf("%s: changed %v -> %v", c.name, c.err, got)
			}
		})
	}

	// The budget cause wins even when the last attempt ended idle: the plain deadline suffix.
	expired := sys.Fail("provider", "unavailable", "ChatGPT response wait exceeded 10m0s", 4)
	expired.Lines = []string{"provider failure: {}"}
	expired.ProviderFailure = map[string]any{"http_status": int64(503)}
	got := ClassifyResponseFailure(expired, BuildReviewBudget, []map[string]any{{"end_reason": "idle", "stream_bytes": int64(0)}}).(*sys.Error)
	if got.Detail != "ChatGPT response wait exceeded 10 minutes (absolute response deadline reached)" {
		t.Fatalf("plain deadline detail %q", got.Detail)
	}
	if got.ProviderFailure["response_cause"] != "response_budget_expired" || got.ProviderFailure["http_status"] != int64(503) {
		t.Fatalf("diagnostic map %v", got.ProviderFailure)
	}
	if got.ProviderFailure["end_reason"] != "idle" {
		t.Fatalf("end_reason %v", got.ProviderFailure["end_reason"])
	}
	if len(got.Lines) != 1 || got.Lines[0] != "provider failure: {}" {
		t.Fatalf("lines %v", got.Lines)
	}
	if expired.Detail != "ChatGPT response wait exceeded 10m0s" || len(expired.ProviderFailure) != 1 {
		t.Fatalf("the original error was mutated: %+v", expired)
	}
}

func TestClassifyResponseFailureObservations(t *testing.T) {
	original := sys.Fail("provider", "unavailable", "network failure", 4)
	original.Lines = []string{"context"}
	original.ProviderFailure = map[string]any{"existing": "kept"}
	attempts := []map[string]any{
		{"end_reason": "transport", "stream_bytes": int64(9)},
		{"end_reason": "idle", "headers_ms": int64(0), "first_byte_ms": int64(1), "last_byte_ms": int64(2), "last_progress_ms": int64(3), "ttft_ms": int64(4), "stream_bytes": int64(5), "secret": "not copied"},
	}
	got := ClassifyResponseFailure(original, BuildReviewBudget, attempts).(*sys.Error)
	want := map[string]any{"existing": "kept", "response_cause": "stream_idle_expired", "headers_ms": int64(0), "first_byte_ms": int64(1), "last_byte_ms": int64(2), "last_progress_ms": int64(3), "ttft_ms": int64(4), "stream_bytes": int64(5), "end_reason": "idle"}
	if !reflect.DeepEqual(got.ProviderFailure, want) || got == original || got.Class != original.Class || got.Reason != original.Reason || got.Exit != original.Exit || !reflect.DeepEqual(got.Lines, original.Lines) || got.Detail != original.Detail {
		t.Fatalf("classified error: %+v, diagnostics %v", got, got.ProviderFailure)
	}
	if !reflect.DeepEqual(original.ProviderFailure, map[string]any{"existing": "kept"}) {
		t.Fatal("original diagnostics changed")
	}
	expired := sys.Fail("provider", "unavailable", "ChatGPT response wait exceeded 10m0s", 4)
	empty := ClassifyResponseFailure(expired, BuildReviewBudget, nil).(*sys.Error)
	if empty.Detail != "ChatGPT response wait exceeded 10 minutes (absolute response deadline reached)" {
		t.Fatalf("empty attempts: %q", empty.Detail)
	}
	for _, key := range responseObservations {
		if v, ok := empty.ProviderFailure[key]; !ok || v != nil {
			t.Fatalf("empty attempts %s: %v, present %v", key, v, ok)
		}
	}
	if ClassifyResponseFailure(original, BuildReviewBudget, nil) != original {
		t.Fatal("empty attempts changed unrelated error")
	}
}

func TestClassifyResponseFailureJSONStreamBytes(t *testing.T) {
	for _, tc := range []struct {
		name      string
		value     string
		useNumber bool
		receiving bool
	}{
		{"unmarshal positive", "21358", false, true},
		{"use number positive", "21358", true, true},
		{"unmarshal fractional", "0.5", false, true},
		{"use number fractional", "0.5", true, true},
		{"use number overflow", "1e400", true, true},
		{"use number underflow", "1e-400", true, true},
		{"use number zero exponent", "0e400", true, false},
		{"use number negative underflow", "-1e-400", true, false},
		{"unmarshal zero", "0", false, false},
		{"use number zero", "0", true, false},
		{"unmarshal negative", "-1", false, false},
		{"use number negative", "-1", true, false},
		{"null", "null", false, false},
		{"string", `"21358"`, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var record map[string]any
			decoder := json.NewDecoder(strings.NewReader(`{"end_reason":"budget","stream_bytes":` + tc.value + `}`))
			if tc.useNumber {
				decoder.UseNumber()
			}
			if err := decoder.Decode(&record); err != nil {
				t.Fatal(err)
			}
			original := sys.Fail("provider", "unavailable", "ChatGPT response wait exceeded 10m0s", 4)
			original.ProviderFailure = map[string]any{"existing": "kept"}
			got := ClassifyResponseFailure(original, BuildReviewBudget, []map[string]any{record}).(*sys.Error)
			want := "ChatGPT response wait exceeded 10 minutes (absolute response deadline reached with no stream bytes received)"
			if tc.receiving {
				want = "ChatGPT response wait exceeded 10 minutes (absolute response deadline reached while still receiving stream bytes)"
			}
			if got.Detail != want {
				t.Errorf("detail got %q, want %q", got.Detail, want)
			}
			if !reflect.DeepEqual(got.ProviderFailure["stream_bytes"], record["stream_bytes"]) {
				t.Errorf("stream_bytes got %#v, want %#v", got.ProviderFailure["stream_bytes"], record["stream_bytes"])
			}
		})
	}
}
