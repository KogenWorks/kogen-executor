package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
)

// The compiled driver is also the local preflight-only Claude fixture. No round
// is run and no network or sign-in is used.
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(claudecode.Version + " (Claude Code)")
		return
	}
	if len(os.Args) == 4 && os.Args[1] == "auth" && os.Args[2] == "status" && os.Args[3] == "--json" {
		fmt.Println(`{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty"}`)
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 4 || (os.Args[1] != "open" && os.Args[1] != "closed") {
		return fmt.Errorf("usage: driver open|closed ROOT AGE")
	}
	age, err := time.ParseDuration(os.Args[3] + "h")
	if err != nil {
		return err
	}
	base := os.Args[2]
	home := filepath.Join(base, "home")
	checkout := filepath.Join(base, "checkout")
	if err := os.MkdirAll(checkout, 0700); err != nil {
		return err
	}
	if err := installFake(home); err != nil {
		return err
	}
	opts := claudecode.Options{Home: home, HookCommand: []string{"/bin/true"}, Stderr: os.Stderr, Env: []string{}}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	starts := 0
	start := func(name string) (executor.Session, error) {
		task := executor.Task{Role: executor.RoleBuild, Root: checkout, Dir: filepath.Join(base, name), Home: home, Model: "claude-sonnet-5-5", Schema: json.RawMessage(`{"type":"object"}`)}
		// Deliberately use a different adapter instance for each Start.
		return claudecode.New(opts).Start(ctx, task, func(e map[string]any) {
			if e["event"] == "executor_started" {
				starts++
			}
		})
	}
	first, err := start("first")
	if err != nil {
		return fmt.Errorf("first Start: %w", err)
	}
	defer first.Close()
	id := first.Handle().SessionID
	if id == "" {
		return fmt.Errorf("first Start returned an empty session ID")
	}
	transcript := filepath.Join(claudecode.ConfigDir(home), "projects", "-w", id+".jsonl")
	if err := os.MkdirAll(filepath.Dir(transcript), 0700); err != nil {
		return err
	}
	if err := os.WriteFile(transcript, []byte("transcript\n"), 0600); err != nil {
		return err
	}
	if os.Args[1] == "closed" {
		if err := first.Close(); err != nil {
			return fmt.Errorf("first Close: %w", err)
		}
	}
	old := time.Now().Add(-age)
	if err := os.Chtimes(transcript, old, old); err != nil {
		return err
	}
	before, err := os.Stat(transcript)
	if err != nil {
		return fmt.Errorf("aged transcript before later Start: %w", err)
	}
	if time.Since(before.ModTime()) < age {
		return fmt.Errorf("transcript age precondition not reached")
	}
	second, err := start("later")
	if err != nil {
		return fmt.Errorf("later Start: %w", err)
	}
	defer second.Close()
	if starts != 2 {
		return fmt.Errorf("expected two successful public Starts, got %d start events", starts)
	}
	_, err = os.Stat(transcript)
	present := err == nil
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("transcript after later Start: %w", err)
	}
	return json.NewEncoder(os.Stdout).Encode(present)
}

func installFake(home string) error {
	if err := os.MkdirAll(claudecode.RuntimeDir(home), 0700); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	src, err := os.Open(self)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(claudecode.RuntimePath(home), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		return err
	}
	// Use the runtime's existing public size contract; sparse extension avoids a
	// download without changing runtime verification or introducing a new seam.
	size, ok := claudecode.RuntimeSize()
	if !ok {
		return fmt.Errorf("unsupported local fixture platform")
	}
	if err := dst.Truncate(size); err != nil {
		return err
	}
	return dst.Close()
}
