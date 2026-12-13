package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/conformance"
)

type fakeDriver struct {
	reported map[string][]executor.Usage
}

func (d *fakeDriver) Name() string { return executor.ClaudeCode }

func (d *fakeDriver) Prepare(t *testing.T, root string, s conformance.Script) (executor.Executor, executor.Task) {
	return &fakeExecutor{script: s, reported: d.reported[s.Name]}, executor.Task{}
}

func (d *fakeDriver) Feedback(t *testing.T) []string { return nil }

type fakeExecutor struct {
	script   conformance.Script
	reported []executor.Usage
}

func (e *fakeExecutor) Describe() executor.Descriptor {
	return executor.Descriptor{
		Name:         executor.ClaudeCode,
		Contract:     executor.Contract,
		Capabilities: executor.Capabilities{Roles: []string{executor.RoleBuild}},
	}
}

func (e *fakeExecutor) Start(ctx context.Context, task executor.Task, emit executor.Sink) (executor.Session, error) {
	return &fakeSession{exec: e, root: task.Root}, nil
}

type fakeSession struct {
	exec  *fakeExecutor
	root  string
	round int
}

func (s *fakeSession) Handle() executor.Handle { return executor.Handle{Executor: executor.ClaudeCode} }

func (s *fakeSession) Close() error { return nil }

func (s *fakeSession) Round(ctx context.Context, in executor.Input) (executor.RoundResult, error) {
	script := s.exec.script.Rounds[s.round]
	for _, a := range script.Actions {
		if a.Write == nil {
			continue
		}
		path := filepath.Join(s.root, a.Write.Path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return executor.RoundResult{}, err
		}
		if err := os.WriteFile(path, []byte(a.Write.Content), 0o644); err != nil {
			return executor.RoundResult{}, err
		}
	}
	usage := scriptedUsage(script)
	if s.round < len(s.exec.reported) {
		usage = s.exec.reported[s.round]
	}
	s.round++
	return executor.RoundResult{
		Ending: executor.Ending(script.End),
		Claim:  script.Claim,
		Usage:  usage,
		Handle: s.Handle(),
	}, nil
}

func scriptedUsage(r conformance.RoundScript) executor.Usage {
	if r.Usage == nil {
		return executor.Usage{State: executor.UsageUnknown, Source: executor.UsageNone}
	}
	return executor.Usage{
		Input:      &r.Usage.Input,
		Cached:     &r.Usage.Cached,
		CacheWrite: r.CacheWrite,
		Output:     &r.Usage.Output,
		State:      executor.UsageComplete,
		Source:     executor.UsageHarness,
	}
}

func main() {
	driver := &fakeDriver{}
	if err := json.Unmarshal([]byte(os.Getenv("FAKE_EXECUTOR_USAGE")), &driver.reported); err != nil {
		panic(err)
	}
	match := func(pattern, name string) (bool, error) { return regexp.MatchString(pattern, name) }
	testing.Main(match, []testing.InternalTest{{
		Name: "Conformance",
		F:    func(t *testing.T) { conformance.Run(t, driver) },
	}}, nil, nil)
}
