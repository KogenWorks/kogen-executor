package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/antigravity"
	"github.com/KogenAI/kogen-loop/sys"
)

const agy = `#!/bin/sh
if [ "$1" = --version ]; then
  printf '1.2\n'
  exit 0
fi
while [ "$#" -gt 1 ]; do
  if [ "$1" = --output-format ]; then
    [ "$2" = json ] || exit 2
    printf '%s' "$AGY_OBSERVER_OUTPUT"
    exit 0
  fi
  shift
done
exit 2
`

func observe(role string) error {
	root, err := os.MkdirTemp("", "agy-json-round-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	if err := os.WriteFile(filepath.Join(root, "agy"), []byte(agy), 0755); err != nil {
		return err
	}
	if err := os.Setenv("PATH", root); err != nil {
		return err
	}
	ctx := context.Background()
	session, err := antigravity.New().Start(ctx, executor.Task{Role: role, Root: root}, nil)
	if err != nil {
		return err
	}
	result, roundErr := session.Round(ctx, executor.Input{})
	if err := session.Close(); err != nil {
		return err
	}
	type refusal struct {
		Class  string `json:"class"`
		Reason string `json:"reason"`
	}
	var failure *refusal
	if roundErr != nil {
		e, ok := sys.AsError(roundErr)
		if !ok {
			return roundErr
		}
		failure = &refusal{Class: e.Class, Reason: e.Reason}
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		Error  *refusal        `json:"error"`
		Ending executor.Ending `json:"ending"`
		Usage  executor.Usage  `json:"usage"`
	}{Error: failure, Ending: result.Ending, Usage: result.Usage})
}

func main() {
	if err := observe(os.Args[1]); err != nil {
		fmt.Fprintf(os.Stderr, "round observer got %v, want a result or typed executor error\n", err)
		os.Exit(1)
	}
}
