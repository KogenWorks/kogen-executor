package antigravity

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-loop/sys"
)

func TestStream(t *testing.T) {
	const result = `{"event":"result","result":{"status":"SUCCESS","structured_output":{"summary":"ok"}}}`
	const step = `{"event":"step_update","result":{"status":"SUCCESS","structured_output":{"summary":"ignore"}}}`
	for _, tc := range []struct{ name, stream string }{
		{"compact_null", `{"event":"result","result":null}`},
		{"padded_null", `{"event":"result","result":   null   }`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := finalResult(strings.NewReader(tc.stream), nil)
			e, ok := sys.AsError(err)
			if result != nil || !ok || e.Reason != executor.ReasonProtocol {
				t.Fatalf("got result %s, error %v; want nil result and protocol error", result, err)
			}
		})
	}
	for _, bad := range []string{"", step, result + step, result + result, "garbage", result + "!", `{"event":"result"}`} {
		if _, err := finalResult(strings.NewReader(bad), nil); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	d, err := finalResult(strings.NewReader(step+"\n"+result+"\n"), nil)
	if err != nil || strings.Contains(string(d), "ignore") || !strings.Contains(string(d), "ok") {
		t.Fatal(string(d), err)
	}
}

func TestLongPromptAndFailedUsage(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "agy"), []byte(`#!/bin/sh
case "$*" in *--disable-slash-commands*|*secret-brief*) exit 3;; esac
case "$*" in *"--input-format stream-json"*"--output-format stream-json"*"--dangerously-skip-permissions"*) ;; *) exit 2;; esac
/bin/cat > stdin.json
echo '{"event":"result","result":{"status":"SUCCESS","conversation_id":"one","denied_actions":[{"action":"command"}],"usage":{"input_tokens":138,"output_tokens":7,"cache_read_tokens":33}}}'
`), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root)
	var event map[string]any
	prompt := strings.Repeat("x", 130000) + "secret-brief"
	s := session{emit: func(e map[string]any) { event = e }, task: executor.Task{Root: root, Role: executor.RoleShape, Schema: json.RawMessage("{}"), Brief: executor.Brief{Stable: prompt}}}
	res, err := s.Round(context.Background(), executor.Input{})
	if err == nil || !strings.Contains(err.Error(), "denied") || res.Usage.Output == nil || *res.Usage.Output != 7 || event["event"] != "executor_round_failed" || event["usage"] != res.Usage || len(res.Structured) > 0 {
		t.Fatal(res, err, event)
	}
	var v struct {
		Event   string
		Message struct{ Role, Content string }
	}
	b, err := os.ReadFile(filepath.Join(root, "stdin.json"))
	if err != nil || json.Unmarshal(b, &v) != nil || v.Event != "user" || v.Message.Role != "user" || !strings.Contains(v.Message.Content, "Do not load skills") || !strings.Contains(v.Message.Content, prompt) || strings.Count(string(b), "\n") != 1 {
		t.Fatal("prompt not delivered intact")
	}
}

func TestStreamReadEvidence(t *testing.T) {
	const step = `{"event":"step_update","step_update":{"step_type":"tool","state":"DONE","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"formatter.js"},"output":"1 lines, 61 bytes"}}}`
	const result = `{"event":"result","result":{"status":"SUCCESS"}}`
	want := map[string]any{"event": "executor_tool", "executor": "antigravity", "name": "Read", "arguments": map[string]any{"file_path": "formatter.js"}, "denied": false, "result_error": false}
	for _, tc := range []struct {
		name  string
		raw   string
		emits bool
	}{
		{"omitted", step, true},
		{"null", strings.Replace(step, `"output":`, `"error":null,"output":`, 1), true},
		{"string", strings.Replace(step, `"output":`, `"error":"failure","output":`, 1), false},
		{"object", strings.Replace(step, `"output":`, `"error":{},"output":`, 1), false},
		{"false", strings.Replace(step, `"output":`, `"error":false,"output":`, 1), false},
		{"zero", strings.Replace(step, `"output":`, `"error":0,"output":`, 1), false},
		{"array", strings.Replace(step, `"output":`, `"error":[],"output":`, 1), false},
		{"empty string", strings.Replace(step, `"output":`, `"error":"","output":`, 1), false},
		{"active", strings.Replace(step, "DONE", "ACTIVE", 1), false},
		{"error state", strings.Replace(step, "DONE", "ERROR", 1), false},
		{"different tool", strings.Replace(step, "read_file", "other", 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []map[string]any
			if _, err := finalResult(strings.NewReader(tc.raw+"\n"+result), func(e map[string]any) { events = append(events, e) }); err != nil {
				t.Fatal(err)
			}
			if !tc.emits {
				if len(events) != 0 {
					t.Fatalf("got events %v, want none", events)
				}
				return
			}
			if len(events) != 1 || !reflect.DeepEqual(events[0], want) {
				t.Fatalf("got events %v, want [%v]", events, want)
			}
		})
	}
}

func TestLargeStreamPrompts(t *testing.T) {
	root := t.TempDir()
	script := `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "1.0.0-fake"
  exit 0
fi
/bin/cat > "$STDIN_OUT"
echo '{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-large","structured_output":{"check":"ok"},"usage":{"input_tokens":100,"output_tokens":10,"cache_read_tokens":5}}}'
`
	if err := os.WriteFile(filepath.Join(root, "agy"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root)

	ex := New()
	a := adapter{}
	cases := []struct {
		name       string
		size       int
		exactLimit bool
	}{
		{"200000_bytes", 200000, false},
		{"524288_review_ceiling", 524288, false},
		{"exact_prompt_limit", promptLimit, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdinPath := filepath.Join(root, "stdin-"+tc.name+".json")
			t.Setenv("STDIN_OUT", stdinPath)

			brief := executor.Brief{Stable: "check:" + tc.name}
			if tc.exactLimit {
				brief.Dynamic = strings.Repeat("a", promptLimit-a.FirstPromptBytes(executor.RoleShape, brief))
			} else {
				marker := "END-" + tc.name
				brief.Dynamic = strings.Repeat("a", tc.size-len(marker)) + marker
			}
			wantContent := a.render(executor.RoleShape, brief.Stable+"\n\n"+brief.Dynamic)
			if tc.exactLimit && len(wantContent) != 16<<20 {
				t.Fatalf("rendered prompt length got %d, want %d", len(wantContent), 16<<20)
			}

			task := executor.Task{
				Role:   executor.RoleShape,
				Root:   root,
				Model:  "test-model",
				Effort: "low",
				Schema: json.RawMessage(`{"type":"object"}`),
				Brief:  brief,
			}
			s, err := ex.Start(context.Background(), task, nil)
			if err != nil {
				t.Fatalf("start got error %v, want nil", err)
			}
			t.Cleanup(func() { _ = s.Close() })

			res, err := s.Round(context.Background(), executor.Input{})
			if err != nil {
				t.Fatalf("round got error %v, want nil", err)
			}
			if res.Ending != executor.EndFinish || string(res.Structured) != `{"check":"ok"}` || res.Usage.State != executor.UsageComplete {
				t.Fatalf("round result got %+v, want finish with structured {\"check\":\"ok\"} and complete usage", res)
			}
			raw, err := os.ReadFile(stdinPath)
			if err != nil {
				t.Fatalf("read stdin capture got %v, want nil", err)
			}
			var v struct {
				Event   string
				Message struct{ Role, Content string }
			}
			if err := json.Unmarshal(raw, &v); err != nil {
				t.Fatalf("unmarshal stdin got %v, want valid JSON", err)
			}
			if v.Event != "user" || v.Message.Role != "user" || strings.Count(string(raw), "\n") != 1 || v.Message.Content != wantContent {
				t.Fatalf("stdin got event=%q role=%q newlines=%d content_len=%d, want event=%q role=%q newlines=1 content_len=%d",
					v.Event, v.Message.Role, strings.Count(string(raw), "\n"), len(v.Message.Content), "user", "user", len(wantContent))
			}
		})
	}
}

func TestPromptStatesImageReading(t *testing.T) {
	const imageReading = "Your read_file tool shows you a PNG or JPEG file as an image. Where the task says that file reading is text-only, or that only view_image delivers pixels, it means Kogen's native tools, not yours. Open a picture with read_file before you say what it shows, and open two pictures one directly after the other before you say that they match."
	bin := t.TempDir()
	script := `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "1.0.0-fake"
  exit 0
fi
/bin/cat > stdin.json
echo '{"event":"result","result":{"status":"SUCCESS","conversation_id":"one","structured_output":{"summary":"ok"}}}'
`
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	cases := []struct {
		name string
		role string
	}{
		{"shape", executor.RoleShape},
		{"build", executor.RoleBuild},
		{"review", executor.RoleReview},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			home := t.TempDir()
			t.Setenv("HOME", home)
			brief := executor.Brief{Stable: "Stäble brief ✓", Dynamic: "Dynämic files"}
			size := adapter{}.FirstPromptBytes(tc.role, brief)
			s, err := New().Start(context.Background(), executor.Task{Role: tc.role, Root: root, Schema: json.RawMessage(`{"type":"object"}`), Brief: brief}, nil)
			if err != nil {
				t.Fatalf("start got error %v, want nil", err)
			}
			t.Cleanup(func() { _ = s.Close() })
			if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
				t.Fatalf("round got error %v, want nil", err)
			}
			raw, err := os.ReadFile(filepath.Join(root, "stdin.json"))
			if err != nil {
				t.Fatalf("read stdin capture got %v, want nil", err)
			}
			var v struct {
				Message struct{ Content string }
			}
			if err := json.Unmarshal(raw, &v); err != nil {
				t.Fatalf("unmarshal stdin got %v, want valid JSON", err)
			}
			sent := v.Message.Content
			if size != len(sent) {
				t.Fatalf("FirstPromptBytes got %d, want %d", size, len(sent))
			}
			if tc.role != executor.RoleShape {
				agent, err := os.ReadFile(filepath.Join(home, ".gemini", "config", "agents", "kogen-"+tc.role+".md"))
				if err != nil {
					t.Fatalf("read agent file got %v, want nil", err)
				}
				sent = string(agent)
			}
			if !strings.Contains(sent, imageReading) {
				t.Fatalf("prompt got %q, want it to contain %q", sent, imageReading)
			}
			at := strings.LastIndex(sent, "Submit the requested fields directly")
			if at < 0 || !strings.HasSuffix(sent[:at], imageReading+" ") {
				t.Fatalf("prompt got %q, want the image reading text and one space directly before the last submission sentence", sent)
			}
		})
	}
}

func TestPromptLimit(t *testing.T) {
	bin := t.TempDir()
	script := `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "1.0.0-fake"
  exit 0
fi
echo invoked > "$MARKER"
exit 9
`
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	cases := []struct {
		name string
		role string
	}{
		{"shape", executor.RoleShape},
		{"build", executor.RoleBuild},
		{"review", executor.RoleReview},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := adapter{}
			if got := a.FirstPromptLimit(tc.role); got != 16<<20 {
				t.Fatalf("FirstPromptLimit(%q) got %d, want %d", tc.role, got, 16<<20)
			}
			b := executor.Brief{Stable: "α", Dynamic: "β"}
			t.Setenv("HOME", t.TempDir())
			b.Dynamic += strings.Repeat("x", promptLimit-a.FirstPromptBytes(tc.role, b))
			rendered := b.Stable + "\n\n" + b.Dynamic
			if tc.role == executor.RoleShape {
				rendered = a.render(tc.role, rendered)
			}
			if a.FirstPromptBytes(tc.role, b) != len(rendered) || len(rendered) != a.FirstPromptLimit(tc.role) {
				t.Fatalf("size got FirstPromptBytes=%d rendered=%d, want %d", a.FirstPromptBytes(tc.role, b), len(rendered), a.FirstPromptLimit(tc.role))
			}
			if tc.role == executor.RoleShape && !strings.Contains(rendered, "do not edit") {
				t.Fatal("read only instruction missing")
			}

			b.Dynamic += "x"
			wantSize := promptLimit + 1
			marker := filepath.Join(t.TempDir(), "invoked")
			t.Setenv("MARKER", marker)
			task := executor.Task{Role: tc.role, Brief: b, Root: t.TempDir(), Schema: json.RawMessage("{}")}
			s, err := a.Start(context.Background(), task, nil)
			if err != nil {
				t.Fatalf("start got error %v, want nil", err)
			}
			t.Cleanup(func() { _ = s.Close() })

			res, err := s.Round(context.Background(), executor.Input{})
			e, ok := sys.AsError(err)
			if !ok || e.Class != "executor" || e.Reason != executor.ReasonProtocol {
				t.Fatalf("error got %v, want executor/protocol", err)
			}
			if !reflect.DeepEqual(res, executor.RoundResult{}) {
				t.Fatalf("result got %+v, want empty RoundResult", res)
			}
			if _, statErr := os.Stat(marker); !os.IsNotExist(statErr) {
				t.Fatalf("agy invocation marker got %v, want absent", statErr)
			}
			msg := err.Error()
			for _, want := range []string{tc.role, s.Handle().SessionID, strconv.Itoa(wantSize), strconv.Itoa(promptLimit)} {
				if !strings.Contains(msg, want) {
					t.Errorf("error %q missing %q", msg, want)
				}
			}
		})
	}
}

func TestInitPermissionMode(t *testing.T) {
	init := func(mode string) string {
		return `{"event":"init","init":{"permission_mode":"` + mode + `"}}` + "\n" + `{"event":"result","result":{"status":"SUCCESS"}}`
	}
	var got map[string]any
	if _, err := finalResult(strings.NewReader(init("always-proceed")), func(e map[string]any) { got = e }); err != nil || got["permission_mode"] != "always-proceed" {
		t.Fatal(err, got)
	}
	if _, err := finalResult(strings.NewReader(init("request-review")), nil); err == nil || !strings.Contains(err.Error(), "request-review") {
		t.Fatal("accepted a session that asks for review", err)
	}
}

type fakeSilenceClock struct {
	mu     sync.Mutex
	fired  bool
	timers []func()
	notify chan struct{}
}

func (c *fakeSilenceClock) AfterFunc(_ time.Duration, f func()) func() bool {
	c.mu.Lock()
	c.timers = append(c.timers, f)
	c.mu.Unlock()
	select {
	case c.notify <- struct{}{}:
	default:
	}
	return func() bool { return true }
}

func (c *fakeSilenceClock) fireLatest() {
	c.mu.Lock()
	var fn func()
	if len(c.timers) > 0 {
		fn = c.timers[len(c.timers)-1]
	}
	c.fired = true
	c.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func TestObserveToolAndSilentDetail(t *testing.T) {
	longUTF8 := strings.Repeat("é", 180)
	tests := []struct {
		name   string
		apply  func(sil *executor.Silence)
		want   []string
		absent []string
	}{
		{
			name: "preserves command across update without parameters",
			apply: func(sil *executor.Silence) {
				observeTool(sil, "step_update", "s1", "tool", "ACTIVE", "run_command", "", map[string]any{"CommandLine": "go test ./x"})
				observeTool(sil, "step_update", "s1", "tool", "ACTIVE", "", "run_command", nil)
			},
			want: []string{"run_command", "go test ./x"},
		},
		{
			name: "falls back to info name when tool name is empty",
			apply: func(sil *executor.Silence) {
				observeTool(sil, "step_update", "s2", "tool", "ACTIVE", "", "read_file", map[string]any{"Path": "main.go"})
			},
			want: []string{"read_file", "main.go"},
		},
		{
			name: "clears tool on DONE",
			apply: func(sil *executor.Silence) {
				observeTool(sil, "step_update", "s1", "tool", "ACTIVE", "run_command", "", map[string]any{"CommandLine": "done-cmd"})
				observeTool(sil, "step_update", "s1", "tool", "DONE", "run_command", "", nil)
			},
			want:   []string{"no tool call was open"},
			absent: []string{"done-cmd"},
		},
		{
			name: "truncates long multibyte detail on rune boundary",
			apply: func(sil *executor.Silence) {
				observeTool(sil, "step_update", "s3", "tool", "ACTIVE", "read_file", "", map[string]any{"Path": longUTF8})
			},
			want: []string{"read_file", "..."},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clk := &fakeSilenceClock{notify: make(chan struct{}, 1)}
			sil := executor.NewSilence(executor.WithClock(context.Background(), clk))
			defer sil.Stop()
			tc.apply(sil)
			e, ok := sys.AsError(sil.Err())
			if !ok || e.Class != "executor" || e.Reason != executor.ReasonSilent {
				t.Fatalf("got %v, want executor/%s", e, executor.ReasonSilent)
			}
			if !utf8.ValidString(e.Detail) {
				t.Fatalf("detail is not valid UTF-8: %q", e.Detail)
			}
			for _, w := range tc.want {
				if !strings.Contains(e.Detail, w) {
					t.Errorf("detail %q missing %q", e.Detail, w)
				}
			}
			for _, w := range tc.absent {
				if strings.Contains(e.Detail, w) {
					t.Errorf("detail %q unexpectedly contains %q", e.Detail, w)
				}
			}
		})
	}
}

func TestRoundSilentExpiry(t *testing.T) {
	bin := t.TempDir()
	script := `#!/bin/sh
if [ "$1" = "--version" ]; then echo "1.0.0-fake"; exit 0; fi
/bin/cat >/dev/null
echo '{"event":"init","init":{"permission_mode":"always-proceed"}}'
echo '{"event":"step_update","step_update":{"step_id":"s1","step_type":"tool","state":"ACTIVE","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"wait-forever"}}}}'
echo '{"event":"step_update","step_update":{"step_id":"s1","step_type":"tool","state":"ACTIVE","tool_name":"run_command"}}'
exec /bin/sleep 30
`
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	clk := &fakeSilenceClock{notify: make(chan struct{}, 4)}
	task := executor.Task{Role: executor.RoleShape, Root: t.TempDir(), Schema: json.RawMessage("{}")}
	s, err := New().Start(context.Background(), task, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	ctx, cancel := context.WithTimeout(executor.WithClock(context.Background(), clk), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := s.Round(ctx, executor.Input{})
		done <- err
	}()
	// Wait for initial arm + init + first ACTIVE + second ACTIVE.
	for i := 0; i < 4; i++ {
		select {
		case <-clk.notify:
		case <-ctx.Done():
			t.Fatal("timed out waiting for clock resets")
		}
	}
	clk.fireLatest()
	select {
	case err := <-done:
		e, ok := sys.AsError(err)
		if !ok || e.Class != "executor" || e.Reason != executor.ReasonSilent {
			t.Fatalf("got %v, want executor/%s", err, executor.ReasonSilent)
		}
		for _, want := range []string{"30 minutes", "run_command", "wait-forever"} {
			if !strings.Contains(e.Detail, want) {
				t.Errorf("detail %q missing %q", e.Detail, want)
			}
		}
	case <-ctx.Done():
		t.Fatal("round did not stop on silence expiry")
	}
}
