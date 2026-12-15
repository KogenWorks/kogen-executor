//go:build ignore

// Command driver replays a model-free Messages stream through a native loop.Session with a
// test clock. It prints one JSON object describing the second, failing or succeeding, round.
// It is built by the acceptance step from this file and one classify file; the ignore tags keep
// these files out of the module's ordinary package builds.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/KogenAI/kogen-executor/agent"
	"github.com/KogenAI/kogen-loop/api"
	"github.com/KogenAI/kogen-loop/loop"
	"github.com/KogenAI/kogen-loop/provider"
	"github.com/KogenAI/kogen-loop/sys"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: driver <streaming|silent|idle|transport|success>")
		os.Exit(2)
	}
	out, err := run(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	data, err := json.Marshal(out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Println(string(data))
}

const responseID = "msg_fixture"

func serve(clk *clock, mode *atomic.Value, requests *atomic.Int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		m := mode.Load().(string)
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
			send("message_start", map[string]any{"message": map[string]any{"id": responseID, "model": "claude-sonnet-5-5",
				"usage": map[string]any{"input_tokens": 1, "cache_read_input_tokens": 0, "cache_creation_input_tokens": 0}}})
		}
		pause := func() { time.Sleep(200 * time.Millisecond) }
		switch m {
		case "ok", "success":
			start()
			send("content_block_start", map[string]any{"index": 0, "content_block": map[string]any{"type": "text", "text": "done"}})
			send("content_block_stop", map[string]any{"index": 0})
			send("message_delta", map[string]any{"delta": map[string]any{"stop_reason": "end_turn"}, "usage": map[string]any{"output_tokens": 2}})
			send("message_stop", nil)
		case "transport":
			panic(http.ErrAbortHandler)
		case "silent":
			pause()
			clk.Advance(agent.BuildReviewBudget + time.Millisecond)
			panic(http.ErrAbortHandler)
		case "idle":
			start()
			pause()
			clk.Advance(181 * time.Second)
			panic(http.ErrAbortHandler)
		case "streaming":
			// Progress events (not deltas) every 75 s of test time, so the loop's idle limit never
			// fires; the last one lands after the ten minute budget.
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

func run(scenario string) (map[string]any, error) {
	clk := &clock{now: time.Now()}
	var mode atomic.Value
	mode.Store("ok")
	var requests atomic.Int64
	srv := httptest.NewServer(serve(clk, &mode, &requests))
	defer srv.Close()

	scratch, err := os.MkdirTemp("", "response-deadline-driver-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	home := filepath.Join(scratch, "home")
	creds := filepath.Join(home, ".kogen", "credentials")
	if err := os.MkdirAll(creds, 0o700); err != nil {
		return nil, err
	}
	key, _ := json.Marshal(map[string]any{"provider": "anthropic", "api_key": "sk-ant-FIXTURE-KEY"})
	if err := os.WriteFile(filepath.Join(creds, "anthropic.json"), key, 0o600); err != nil {
		return nil, err
	}
	root := filepath.Join(scratch, "checkout")
	dir := filepath.Join(scratch, "session")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	candidate := filepath.Join(root, "candidate.txt")
	if err := os.WriteFile(candidate, []byte("candidate v1\n"), 0o644); err != nil {
		return nil, err
	}

	s := sys.NewWith([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "KOGEN_PROVIDER_URL=" + srv.URL, "KOGEN_AUTH_URL=" + srv.URL}, root)
	client := agent.ApplyBuildReview(provider.NewClient("kogen dev+12345678 (test)"))
	client.Now = clk.Now
	client.Sleep = func(context.Context, time.Duration) error { return nil }

	var attempts []map[string]any
	var received string
	goal := func(context.Context) ([]string, error) {
		if received != responseID {
			return []string{fmt.Sprintf("expected response %q, got %q", responseID, received)}, nil
		}
		received = ""
		return nil, nil
	}
	cfg := loop.SessionConfig{
		Root: root, Dir: dir, Client: client, Session: s,
		Role: provider.Role{Provider: "anthropic", Model: "claude-sonnet-5-5", Effort: "high"},
		Emit: func(e api.Event) {
			if e.Type == api.EventResponse {
				received, _ = e.Fields["response_id"].(string)
			}
			if e.Type == api.EventRequestAttempt {
				if rec, ok := e.Fields["record"].(map[string]any); ok {
					attempts = append(attempts, rec)
				}
			}
		},
	}
	sess, err := loop.NewSession(cfg)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	if _, err := sess.Round(ctx, "first round", goal); err != nil {
		return nil, fmt.Errorf("first round: %w", err)
	}
	before, err := os.ReadFile(filepath.Join(dir, "session.json"))
	if err != nil {
		return nil, err
	}
	candidateBefore, err := os.ReadFile(candidate)
	if err != nil {
		return nil, err
	}

	mode.Store(scenario)
	requests.Store(0)
	attempts = nil
	_, roundErr := sess.Round(ctx, "second round", goal)
	out := map[string]any{"scenario": scenario, "requests": requests.Load(), "budget_ms": client.ResponseBudget.Milliseconds()}
	classified := classify(roundErr, client.ResponseBudget, attempts)
	mode.Store("ok")

	if scenario == "success" {
		out["round_error"] = roundErr != nil
		out["classified_nil"] = classify(nil, client.ResponseBudget, attempts) == nil
		out["resumed_round_ok"] = roundErr == nil
		return out, nil
	}
	if roundErr == nil {
		return nil, fmt.Errorf("scenario %s: the second round did not fail", scenario)
	}
	se, ok := sys.AsError(classified)
	if !ok {
		return nil, fmt.Errorf("scenario %s: classified error is not a *sys.Error: %v", scenario, classified)
	}
	out["class"], out["reason"], out["exit"], out["detail"] = se.Class, se.Reason, se.Exit, se.Detail
	out["failure"] = se.ProviderFailure

	after, err := os.ReadFile(filepath.Join(dir, "session.json"))
	if err != nil {
		return nil, err
	}
	candidateAfter, err := os.ReadFile(candidate)
	if err != nil {
		return nil, err
	}
	out["checkpoint_unchanged"] = bytes.Equal(before, after)
	out["candidate_unchanged"] = bytes.Equal(candidateBefore, candidateAfter)

	resumed, err := loop.ResumeSession(cfg)
	out["resume_ok"] = err == nil && resumed != nil && resumed.ID() == sess.ID()
	if err == nil && resumed != nil {
		_, rerr := resumed.Round(ctx, "resumed round", goal)
		out["resumed_round_ok"] = rerr == nil
	} else {
		out["resumed_round_ok"] = false
	}
	return out, nil
}
