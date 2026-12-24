package antigravity

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-loop/sys"
)

func TestProcessListingFailureKeepsGroupKill(t *testing.T) {
	bin := t.TempDir()
	// The child stays in agy's process group. FAKE_WAIT ends agy at once or keeps it running.
	agy := `#!/bin/sh
if [ "$1" = "--version" ]; then echo "1.0.0-fake"; exit 0; fi
/bin/cat >/dev/null
if [ "$FAKE_WAIT" = yes ]; then
  /bin/sleep 30 >/dev/null 2>&1 &
  echo $! > "$PID_FILE"
fi
echo '{"event":"init","init":{"permission_mode":"always-proceed"}}'
if [ "$FAKE_WAIT" = yes ]; then wait; fi
echo '{"event":"result","result":{"status":"SUCCESS","structured_output":{},"conversation_id":"one"}}'
`
	for name, script := range map[string]string{"agy": agy, "ps": "#!/bin/sh\nexit 1\n"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)

	for _, tc := range []struct{ name, wait, end, reason string }{
		{"success", "no", "", ""},
		{"interrupt", "yes", "interrupt", executor.ReasonInterrupted},
		{"silence", "yes", "silence", executor.ReasonSilent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pidFile := filepath.Join(t.TempDir(), "pid")
			t.Setenv("FAKE_WAIT", tc.wait)
			t.Setenv("PID_FILE", pidFile)
			clk := &fakeSilenceClock{notify: make(chan struct{}, 4)}
			ctx, cancel := context.WithTimeout(executor.WithClock(context.Background(), clk), 20*time.Second)
			defer cancel()
			started := make(chan struct{})
			var events []any
			task := executor.Task{Role: executor.RoleShape, Root: t.TempDir(), Schema: json.RawMessage("{}")}
			s, err := New().Start(ctx, task, func(event map[string]any) {
				events = append(events, event["event"])
				if event["event"] == "executor_init" {
					close(started)
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			done := make(chan error, 1)
			go func() {
				_, err := s.Round(ctx, executor.Input{})
				done <- err
			}()
			if tc.end != "" {
				select {
				case <-started:
				case <-ctx.Done():
					t.Fatal("no init event")
				}
				if tc.end == "silence" {
					clk.fireLatest()
				} else {
					cancel()
				}
			}
			err = <-done
			if tc.reason == "" {
				if err != nil {
					t.Fatalf("got %v, want a successful round", err)
				}
				return
			}
			if e, ok := sys.AsError(err); !ok || e.Reason != tc.reason {
				t.Fatalf("got %v, want executor/%s", err, tc.reason)
			}
			for _, event := range events {
				if event == "executor_silent_processes" {
					t.Fatalf("got %v, want no process record without a listing", events)
				}
			}
			b, err := os.ReadFile(pidFile)
			if err != nil {
				t.Fatal(err)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil {
				t.Fatal(err)
			}
			// The killed child may stay a zombie until it is reaped by its new parent.
			for end := time.Now().Add(5 * time.Second); syscall.Kill(pid, 0) == nil; time.Sleep(20 * time.Millisecond) {
				if stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil && strings.Contains(string(stat), ") Z ") {
					return
				}
				if time.Now().After(end) {
					syscall.Kill(pid, syscall.SIGKILL)
					t.Fatalf("got child %d alive, want it killed with agy's group", pid)
				}
			}
		})
	}
}
