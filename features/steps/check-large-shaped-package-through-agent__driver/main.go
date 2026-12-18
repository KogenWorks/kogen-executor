package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/antigravity"
	"github.com/KogenAI/kogen-loop/sys"
)

type promptLimiter interface {
	FirstPromptLimit(string) int
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: driver <large|overflow|small>")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "large":
		err = runLarge()
	case "overflow":
		err = runOverflow()
	case "small":
		err = runSmall()
	default:
		err = fmt.Errorf("unknown mode %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func writeFakeAgy(dir, script string) error {
	return os.WriteFile(filepath.Join(dir, "agy"), []byte(script), 0o755)
}

func runLarge() error {
	root, err := os.MkdirTemp("", "kogen-agy-large-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)

	script := `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "1.0.0-fake"
  exit 0
fi
/bin/cat > "$STDIN_OUT"
printf '{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-1","structured_output":%s,"usage":{"input_tokens":100,"output_tokens":10,"cache_read_tokens":0}}}\n' "$FAKE_OUT"
`
	if err := writeFakeAgy(root, script); err != nil {
		return err
	}
	os.Setenv("PATH", root+":"+os.Getenv("PATH"))

	cases := []struct {
		name     string
		size     int
		fakeOut  string
		stdinOut string
	}{
		{"decision", 200000, `{"check":"decision","verdict":"pass"}`, filepath.Join(root, "stdin-decision.json")},
		{"literal", 200000, `{"check":"literal","verdict":"pass"}`, filepath.Join(root, "stdin-literal.json")},
		{"ceiling", 524288, `{"check":"ceiling","verdict":"pass"}`, filepath.Join(root, "stdin-ceiling.json")},
	}

	results := make(map[string]json.RawMessage, len(cases))
	ex := antigravity.New()
	for _, tc := range cases {
		os.Setenv("FAKE_OUT", tc.fakeOut)
		os.Setenv("STDIN_OUT", tc.stdinOut)
		marker := "END-" + tc.name
		payload := strings.Repeat("a", tc.size-len(marker)) + marker
		task := executor.Task{
			Role:   executor.RoleShape,
			Root:   root,
			Model:  "test-model",
			Effort: "low",
			Schema: json.RawMessage(`{"type":"object"}`),
			Brief:  executor.Brief{Stable: "check:" + tc.name, Dynamic: payload},
		}
		sess, err := ex.Start(context.Background(), task, nil)
		if err != nil {
			return fmt.Errorf("%s start: %w", tc.name, err)
		}
		res, err := sess.Round(context.Background(), executor.Input{})
		_ = sess.Close()
		if err != nil {
			return fmt.Errorf("%s round: %w", tc.name, err)
		}
		raw, err := os.ReadFile(tc.stdinOut)
		if err != nil {
			return fmt.Errorf("%s read stdin capture: %w", tc.name, err)
		}
		var msg struct {
			Event   string `json:"event"`
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal(raw, &msg); err != nil {
			return fmt.Errorf("%s decode stdin capture: %w", tc.name, err)
		}
		if msg.Event != "user" || msg.Message.Role != "user" || !strings.Contains(msg.Message.Content, payload) {
			return fmt.Errorf("%s stdin prompt was not delivered intact", tc.name)
		}
		results[tc.name] = res.Structured
	}
	return json.NewEncoder(os.Stdout).Encode(results)
}

func runOverflow() error {
	root, err := os.MkdirTemp("", "kogen-agy-overflow-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)

	marker := filepath.Join(root, "invoked")
	script := `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "1.0.0-fake"
  exit 0
fi
echo invoked > "$MARKER"
exit 9
`
	if err := writeFakeAgy(root, script); err != nil {
		return err
	}
	os.Setenv("PATH", root+":"+os.Getenv("PATH"))
	os.Setenv("MARKER", marker)

	ex := antigravity.New()
	limiter, ok := ex.(promptLimiter)
	if !ok {
		return fmt.Errorf("antigravity adapter does not implement FirstPromptLimit")
	}
	sizer, ok := ex.(executor.PromptSizer)
	if !ok {
		return fmt.Errorf("antigravity adapter does not implement PromptSizer")
	}
	limit := limiter.FirstPromptLimit(executor.RoleShape)
	brief := executor.Brief{Stable: "check:overflow", Dynamic: ""}
	baseLen := sizer.FirstPromptBytes(executor.RoleShape, brief)
	if limit+1 <= baseLen {
		return fmt.Errorf("unexpected limit %d <= baseLen %d", limit, baseLen)
	}
	brief.Dynamic = strings.Repeat("x", limit+1-baseLen)
	size := sizer.FirstPromptBytes(executor.RoleShape, brief)

	task := executor.Task{
		Role:   executor.RoleShape,
		Root:   root,
		Model:  "test-model",
		Effort: "low",
		Schema: json.RawMessage(`{"type":"object"}`),
		Brief:  brief,
	}
	sess, err := ex.Start(context.Background(), task, nil)
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}
	defer sess.Close()

	res, err := sess.Round(context.Background(), executor.Input{})
	if err == nil {
		return fmt.Errorf("expected error for prompt of %d bytes (limit %d), got nil", size, limit)
	}
	e, ok := sys.AsError(err)
	if !ok {
		return fmt.Errorf("expected *sys.Error, got %T: %v", err, err)
	}
	_, statErr := os.Stat(marker)
	out := map[string]any{
		"class":              e.Class,
		"reason":             e.Reason,
		"error":              err.Error(),
		"role":               executor.RoleShape,
		"session_id":         sess.Handle().SessionID,
		"size":               size,
		"limit":              limit,
		"invoked":            statErr == nil,
		"partial_structured": len(res.Structured) > 0,
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}

func runSmall() error {
	root, err := os.MkdirTemp("", "kogen-agy-small-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)

	argsFile := filepath.Join(root, "args.txt")
	stdinFile := filepath.Join(root, "stdin.json")
	script := `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "1.0.0-fake"
  exit 0
fi
printf '%s\n' "$@" > "$ARGS_OUT"
/bin/cat > "$STDIN_OUT"
echo '{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-small","structured_output":{"verdict":"pass"},"usage":{"input_tokens":50,"output_tokens":5,"cache_read_tokens":10}}}'
`
	if err := writeFakeAgy(root, script); err != nil {
		return err
	}
	os.Setenv("PATH", root+":"+os.Getenv("PATH"))
	os.Setenv("ARGS_OUT", argsFile)
	os.Setenv("STDIN_OUT", stdinFile)

	payload := strings.Repeat("s", 4096)
	ex := antigravity.New()
	task := executor.Task{
		Role:   executor.RoleShape,
		Root:   root,
		Model:  "test-model",
		Effort: "low",
		Schema: json.RawMessage(`{"type":"object"}`),
		Brief:  executor.Brief{Stable: "check:small", Dynamic: payload},
	}
	sess, err := ex.Start(context.Background(), task, nil)
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}
	defer sess.Close()
	res, err := sess.Round(context.Background(), executor.Input{})
	if err != nil {
		return fmt.Errorf("round: %w", err)
	}
	rawStdin, err := os.ReadFile(stdinFile)
	if err != nil {
		return err
	}
	var msg struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(rawStdin, &msg); err != nil {
		return err
	}
	rawArgs, err := os.ReadFile(argsFile)
	if err != nil {
		return err
	}
	if !strings.Contains(msg.Message.Content, payload) {
		return fmt.Errorf("small payload missing from stdin (len %s)", strconv.Itoa(len(msg.Message.Content)))
	}
	out := map[string]any{
		"result":                res.Structured,
		"read_only_instruction": strings.Contains(msg.Message.Content, "Do not edit any files"),
		"skip_permissions":      strings.Contains(string(rawArgs), "--dangerously-skip-permissions\n") && !strings.Contains(string(rawArgs), "--mode\n"),
		"usage_state":           res.Usage.State,
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}
