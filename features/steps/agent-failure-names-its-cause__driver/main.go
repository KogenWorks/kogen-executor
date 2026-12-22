// Command main runs one round of the antigravity executor against the agy on PATH and prints what
// the round returned. With a third argument it also measures the memory the program holds once
// agy has written its large output: agy creates "flooded" there and waits for "measured".
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/antigravity"
	"github.com/KogenAI/kogen-loop/sys"
)

func held() int64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc)
}

func main() {
	format, dir := os.Args[1], os.Args[2]
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	task := executor.Task{Role: executor.RoleShape, Root: dir, Model: "model", RunID: "run"}
	if format == "streamed" {
		task.Schema = json.RawMessage(`{}`)
	}
	events := []map[string]any{}
	s, err := antigravity.New().Start(ctx, task, func(e map[string]any) { events = append(events, e) })
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	report := map[string]any{}
	measured := make(chan int64, 1)
	if len(os.Args) > 3 {
		before := held()
		go func() {
			for ctx.Err() == nil {
				if _, err := os.Stat(filepath.Join(dir, "flooded")); err == nil {
					growth := held() - before
					_ = os.WriteFile(filepath.Join(dir, "measured"), nil, 0o600)
					measured <- growth
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
			measured <- -1
		}()
	}
	r, err := s.Round(ctx, executor.Input{})
	if len(os.Args) > 3 {
		report["held_bytes"] = <-measured
	}
	report["error"], report["detail"] = "", ""
	if err != nil {
		report["error"] = err.Error()
		if e, ok := sys.AsError(err); ok {
			report["error"], report["detail"] = e.Class+"/"+e.Reason, e.Detail
		}
	}
	report["usage"], report["events"] = r.Usage, events
	_ = json.NewEncoder(os.Stdout).Encode(report)
}
