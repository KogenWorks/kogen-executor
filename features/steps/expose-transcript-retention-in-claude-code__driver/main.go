package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
)

// This executable also supplies the local preflight-only Claude fixture.
// It never runs a model round, uses credentials, or downloads a runtime.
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

func transcript(base string) string {
	return filepath.Join(claudecode.ConfigDir(filepath.Join(base, "home")), "projects", "-w", "11111111-1111-4111-8111-111111111111.jsonl")
}

func run() error {
	if len(os.Args) != 4 {
		return fmt.Errorf("usage: driver prepare BASE AGE_HOURS | start BASE default|RETENTION_HOURS")
	}
	base := os.Args[2]
	home := filepath.Join(base, "home")
	if os.Args[1] == "prepare" {
		age, err := strconv.Atoi(os.Args[3])
		if err != nil {
			return err
		}
		if err := installFake(home); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(base, "checkout"), 0700); err != nil {
			return err
		}
		p := transcript(base)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte("transcript\n"), 0600); err != nil {
			return err
		}
		old := time.Now().Add(-time.Duration(age) * time.Hour)
		if err := os.Chtimes(p, old, old); err != nil {
			return err
		}
		fi, err := os.Stat(p)
		if err != nil {
			return err
		}
		if time.Since(fi.ModTime()) < time.Duration(age)*time.Hour {
			return fmt.Errorf("transcript age precondition not reached")
		}
		return nil
	}
	if os.Args[1] != "start" {
		return fmt.Errorf("unknown driver operation %q", os.Args[1])
	}
	out := struct {
		OptionError string `json:"option_error"`
		Error       string `json:"error"`
		Started     int    `json:"started"`
		Present     bool   `json:"present"`
		Report      bool   `json:"report"`
	}{}
	opts := claudecode.Options{Home: home, HookCommand: []string{"/bin/true"}, Stderr: os.Stderr, Env: []string{}}
	if os.Args[3] != "default" {
		hours, err := strconv.Atoi(os.Args[3])
		if err != nil {
			return err
		}
		d := time.Duration(hours) * time.Hour
		f := reflect.ValueOf(&opts).Elem().FieldByName("TranscriptRetention")
		if !f.IsValid() || f.Type() != reflect.TypeOf(&d) {
			out.OptionError = "claudecode.Options has no TranscriptRetention *time.Duration field"
			return json.NewEncoder(os.Stdout).Encode(out)
		}
		f.Set(reflect.ValueOf(&d))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	task := executor.Task{Role: executor.RoleBuild, Root: filepath.Join(base, "checkout"), Dir: filepath.Join(base, "artifacts"), Home: home, Model: "claude-sonnet-5-5", Schema: json.RawMessage(`{"type":"object"}`)}
	s, err := claudecode.New(opts).Start(ctx, task, func(e map[string]any) {
		if e["event"] == "executor_started" {
			out.Started++
			_, out.Report = e["transcripts"]
		}
	})
	if err != nil {
		out.Error = err.Error()
	}
	if s != nil {
		if err := s.Close(); err != nil && out.Error == "" {
			out.Error = "Close: " + err.Error()
		}
	}
	_, err = os.Stat(transcript(base))
	out.Present = err == nil
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(out)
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
	size, ok := claudecode.RuntimeSize()
	if !ok {
		return fmt.Errorf("unsupported local fixture platform")
	}
	if err := dst.Truncate(size); err != nil {
		return err
	}
	return dst.Close()
}
