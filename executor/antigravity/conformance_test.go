package antigravity

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/conformance"
)

type driver struct{ state string }

func (*driver) Name() string { return executor.Antigravity }
func quote(s string) string  { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
func (d *driver) Prepare(t *testing.T, root string, script conformance.Script) (executor.Executor, executor.Task) {
	d.state = t.TempDir()
	bin := t.TempDir()
	fake := `#!/bin/sh
if [ "$1" = "--version" ]; then echo test; exit; fi
n=$(($(cat "$STATE/count" 2>/dev/null || echo 0) + 1))
echo "$n" > "$STATE/count"
printf '%s' "$1" > "$STATE/prompt-$n"
sh "$STATE/actions-$n"
cat "$STATE/output-$n"
`
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte(fake), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("STATE", d.state)
	for i, round := range script.Rounds {
		var actions strings.Builder
		for _, a := range round.Actions {
			switch {
			case a.Write != nil:
				fmt.Fprintf(&actions, "mkdir -p \"$(dirname %s)\"\nprintf %%s %s > %s\n", quote(a.Write.Path), quote(a.Write.Content), quote(a.Write.Path))
			case a.Shell != "":
				actions.WriteString(a.Shell + "\n")
			case a.SpawnOrphan:
				fmt.Fprintf(&actions, "mkdir -p .conformance\nsleep 300 &\necho $! > %s\n", conformance.ChildPIDPath)
			case a.SleepSeconds > 0:
				fmt.Fprintf(&actions, "sleep %g\n", a.SleepSeconds)
			}
		}
		n := strconv.Itoa(i + 1)
		if err := os.WriteFile(filepath.Join(d.state, "actions-"+n), []byte(actions.String()), 0644); err != nil {
			t.Fatal(err)
		}
		output := round.Structured
		if len(output) == 0 {
			output = json.RawMessage(`{}`)
		}
		envelope := map[string]any{"status": "SUCCESS", "conversation_id": "one", "ending": round.End, "structured_output": output}
		if u := round.Usage; u != nil {
			envelope["usage"] = map[string]int{"input_tokens": u.Input, "cache_read_tokens": u.Cached, "output_tokens": u.Output}
		}
		output, _ = json.Marshal(envelope)
		if err := os.WriteFile(filepath.Join(d.state, "output-"+n), output, 0644); err != nil {
			t.Fatal(err)
		}
	}
	return New(), executor.Task{Brief: executor.Brief{Stable: "stable", Dynamic: "dynamic"}, Model: "model", Effort: "high"}
}
func (d *driver) Feedback(t *testing.T) []string {
	var seen []string
	for n := 2; ; n++ {
		b, err := os.ReadFile(filepath.Join(d.state, "prompt-"+strconv.Itoa(n)))
		if err != nil {
			return seen
		}
		if strings.Contains(string(b), conformance.Feedback(n)) {
			seen = append(seen, conformance.Feedback(n))
		}
	}
}
func TestConformance(t *testing.T) { conformance.Run(t, &driver{}) }
