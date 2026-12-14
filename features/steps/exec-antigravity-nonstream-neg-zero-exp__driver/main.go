package main

import (
	"context"
	"encoding/json"
	"errors"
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

func observe(stdout string) error {
	root, err := os.MkdirTemp("", "agy-nonstream-usage-")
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
	if err := os.Setenv("AGY_OBSERVER_OUTPUT", stdout); err != nil {
		return err
	}
	ctx := context.Background()
	session, err := antigravity.New().Start(ctx, executor.Task{Role: executor.RoleBuild, Root: root}, nil)
	if err != nil {
		return err
	}
	result, roundErr := session.Round(ctx, executor.Input{})
	if err := session.Close(); err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	if roundErr != nil {
		var failure *sys.Error
		if !errors.As(roundErr, &failure) {
			return roundErr
		}
		return enc.Encode(map[string]any{"error": map[string]string{"reason": failure.Reason, "detail": failure.Detail}})
	}
	u := result.Usage
	return enc.Encode(map[string]any{"usage": map[string]any{
		"input": u.Input, "cached": u.Cached, "output": u.Output, "state": u.State, "source": u.Source,
	}})
}

func main() {
	if err := observe(os.Args[1]); err != nil {
		fmt.Fprintf(os.Stderr, "round observer got %v, want a result or typed executor error\n", err)
		os.Exit(1)
	}
}
