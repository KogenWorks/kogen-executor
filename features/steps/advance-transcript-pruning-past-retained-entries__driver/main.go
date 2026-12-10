package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
)

type observation struct {
	Count             int              `json:"count"`
	Reports           []map[string]any `json:"reports"`
	TargetPresent     []bool           `json:"target_present"`
	RetainedUnchanged bool             `json:"retained_unchanged"`
}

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
	if len(os.Args) != 3 {
		return fmt.Errorf("usage: driver ROOT COUNT")
	}
	n, err := strconv.Atoi(os.Args[2])
	if err != nil {
		return err
	}
	base := os.Args[1]
	home := filepath.Join(base, "home")
	checkout := filepath.Join(base, "checkout")
	folder := filepath.Join(claudecode.ConfigDir(home), "projects", "-work")
	for _, d := range []string{checkout, folder, claudecode.RuntimeDir(home)} {
		if err := os.MkdirAll(d, 0700); err != nil {
			return err
		}
	}
	if err := installFake(home); err != nil {
		return err
	}
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("%08x-0000-4000-8000-000000000000.jsonl", i)
		if err := os.WriteFile(filepath.Join(folder, name), []byte("retained\n"), 0600); err != nil {
			return err
		}
	}
	// Observe the actual filesystem order, not os.ReadDir's sorted order. The
	// expired file is beyond the retained prefix in the existing scan route.
	d, err := os.Open(folder)
	if err != nil {
		return err
	}
	entries, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return err
	}
	if len(entries) != n {
		return fmt.Errorf("fixture has %d entries, want %d", len(entries), n)
	}
	target := filepath.Join(folder, entries[n-1].Name())
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(target, old, old); err != nil {
		return err
	}
	// Confirm aging did not alter directory order before exercising Start.
	d, err = os.Open(folder)
	if err != nil {
		return err
	}
	again, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return err
	}
	for i := range entries {
		if again[i].Name() != entries[i].Name() {
			return fmt.Errorf("fixture directory order changed")
		}
	}
	opts := claudecode.Options{Home: home, HookCommand: []string{"/bin/true"}, Stderr: os.Stderr, Env: []string{}}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out := observation{Count: n, Reports: []map[string]any{}, TargetPresent: []bool{}, RetainedUnchanged: true}
	for pass := 0; pass < 2; pass++ {
		task := executor.Task{Role: executor.RoleBuild, Root: checkout, Dir: filepath.Join(base, fmt.Sprint("start-", pass)), Home: home, Model: "claude-sonnet-5-5", Schema: json.RawMessage(`{"type":"object"}`)}
		events := 0
		s, err := claudecode.New(opts).Start(ctx, task, func(e map[string]any) {
			if e["event"] == "executor_started" {
				events++
				r, _ := e["transcripts"].(map[string]any)
				out.Reports = append(out.Reports, r)
			}
		})
		if err != nil {
			return fmt.Errorf("Start %d: %w", pass+1, err)
		}
		if err := s.Close(); err != nil {
			return err
		}
		if events != 1 {
			return fmt.Errorf("Start %d emitted %d started events", pass+1, events)
		}
		_, err = os.Lstat(target)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		out.TargetPresent = append(out.TargetPresent, err == nil)
		for _, e := range entries[:n-1] {
			b, err := os.ReadFile(filepath.Join(folder, e.Name()))
			if err != nil || string(b) != "retained\n" {
				out.RetainedUnchanged = false
			}
		}
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}

func installFake(home string) error {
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
	size, ok := claudecode.RuntimeSize()
	if !ok {
		return fmt.Errorf("unsupported local fixture platform")
	}
	if err := dst.Truncate(size); err != nil {
		return err
	}
	return dst.Close()
}
