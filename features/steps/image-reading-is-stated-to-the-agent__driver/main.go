// Command driver runs the first round of every Antigravity role against a scripted agy and
// prints, per role, the brief, the prompt agy received on stdin and the size FirstPromptBytes
// reported for that brief.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/antigravity"
)

const scriptedAgy = `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "1.0.0-fake"
  exit 0
fi
/bin/cat > stdin.json
echo '{"event":"result","result":{"status":"SUCCESS","conversation_id":"one","structured_output":{"summary":"ok"}}}'
`

type observation struct {
	Role             string `json:"role"`
	Brief            string `json:"brief"`
	Prompt           string `json:"prompt"`
	FirstPromptBytes int    `json:"first_prompt_bytes"`
}

func main() {
	out, err := observe()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func observe() ([]observation, error) {
	bin, err := os.MkdirTemp("", "agy-image-text-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(bin)
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte(scriptedAgy), 0o755); err != nil {
		return nil, err
	}
	if err := os.Setenv("PATH", bin); err != nil {
		return nil, err
	}
	var out []observation
	for _, role := range []string{executor.RoleShape, executor.RoleBuild, executor.RoleReview} {
		o, err := firstRound(filepath.Join(bin, role), role)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", role, err)
		}
		out = append(out, o)
	}
	return out, nil
}

func firstRound(root, role string) (observation, error) {
	if err := os.Mkdir(root, 0o755); err != nil {
		return observation{}, err
	}
	ex := antigravity.New()
	sizer, ok := ex.(executor.PromptSizer)
	if !ok {
		return observation{}, fmt.Errorf("the executor does not implement PromptSizer")
	}
	// The brief has multi-byte characters, so that bytes and characters differ.
	brief := executor.Brief{Stable: "Stäble " + role + " brief ✓", Dynamic: "Dynämic files"}
	size := sizer.FirstPromptBytes(role, brief)
	s, err := ex.Start(context.Background(), executor.Task{Role: role, Root: root, Model: "model", Effort: "low", Schema: json.RawMessage(`{"type":"object"}`), Brief: brief}, nil)
	if err != nil {
		return observation{}, err
	}
	defer s.Close()
	if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
		return observation{}, err
	}
	raw, err := os.ReadFile(filepath.Join(root, "stdin.json"))
	if err != nil {
		return observation{}, err
	}
	var sent struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &sent); err != nil {
		return observation{}, err
	}
	return observation{Role: role, Brief: brief.Stable + "\n\n" + brief.Dynamic, Prompt: sent.Message.Content, FirstPromptBytes: size}, nil
}
