package antigravity

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
)

func TestRoundEnv(t *testing.T) {
	cases := []struct {
		name string
		base []string
		want []string
	}{
		{
			name: "unset adds default",
			base: []string{"PATH=/usr/bin", "HOME=/home/user"},
			want: []string{"PATH=/usr/bin", "HOME=/home/user", forceFileTokenStorageEnv + "=1"},
		},
		{
			name: "empty base adds default",
			base: nil,
			want: []string{forceFileTokenStorageEnv + "=1"},
		},
		{
			name: "preserves zero",
			base: []string{"PATH=/usr/bin", forceFileTokenStorageEnv + "=0"},
			want: []string{"PATH=/usr/bin", forceFileTokenStorageEnv + "=0"},
		},
		{
			name: "preserves empty string",
			base: []string{"PATH=/usr/bin", forceFileTokenStorageEnv + "="},
			want: []string{"PATH=/usr/bin", forceFileTokenStorageEnv + "="},
		},
		{
			name: "preserves existing one",
			base: []string{forceFileTokenStorageEnv + "=1", "PATH=/usr/bin"},
			want: []string{forceFileTokenStorageEnv + "=1", "PATH=/usr/bin"},
		},
		{
			name: "preserves custom value",
			base: []string{forceFileTokenStorageEnv + "=false"},
			want: []string{forceFileTokenStorageEnv + "=false"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			orig := append([]string(nil), tc.base...)
			got := roundEnv(tc.base)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("roundEnv(%v) got %v, want %v", tc.base, got, tc.want)
			}
			if !reflect.DeepEqual(tc.base, orig) {
				t.Fatalf("roundEnv mutated input: got %v, want %v", tc.base, orig)
			}
		})
	}
}

type fakeAgyCapture struct {
	Args []string `json:"args"`
	Env  []string `json:"env"`
}

func buildFakeAgy(t *testing.T) string {
	t.Helper()
	binDir := t.TempDir()
	srcDir := t.TempDir()
	src := `package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

func main() {
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println("1.6.0-fake")
		return
	}
	_, _ = io.ReadAll(os.Stdin)
	capturePath := os.Getenv("FAKE_AGY_CAPTURE")
	if capturePath == "" {
		fmt.Fprintln(os.Stderr, "missing FAKE_AGY_CAPTURE")
		os.Exit(2)
	}
	data, err := json.Marshal(struct {
		Args []string ` + "`json:\"args\"`" + `
		Env  []string ` + "`json:\"env\"`" + `
	}{Args: args, Env: os.Environ()})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := os.WriteFile(capturePath, data, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Println(` + "`" + `{"event":"result","result":{"status":"SUCCESS","conversation_id":"conv-1","structured_output":{},"usage":{"input_tokens":10,"output_tokens":5,"cache_read_tokens":2}}}` + "`" + `)
}
`
	srcFile := filepath.Join(srcDir, "main.go")
	if err := os.WriteFile(srcFile, []byte(src), 0o600); err != nil {
		t.Fatalf("write fake agy source: %v", err)
	}
	outBin := filepath.Join(binDir, "agy")
	cmd := exec.Command("go", "build", "-o", outBin, srcFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake agy: %v\n%s", err, out)
	}
	return binDir
}

func TestRoundChildEnvironmentAndArgs(t *testing.T) {
	binDir := buildFakeAgy(t)
	baselineArgs := []string{
		"--model", "test-model",
		"--effort", "low",
		"--input-format", "stream-json",
		"--output-format", "stream-json",
		"-p=",
		"--dangerously-skip-permissions",
		"--settings", `{"agentMode":""}`,
		"--json-schema", `{"type":"object"}`,
	}

	cases := []struct {
		name      string
		role      string
		preset    bool
		presetVal string
		wantEntry string
	}{
		{
			name:      "unset shape",
			role:      executor.RoleShape,
			wantEntry: forceFileTokenStorageEnv + "=1",
		},
		{
			name:      "unset build",
			role:      executor.RoleBuild,
			wantEntry: forceFileTokenStorageEnv + "=1",
		},
		{
			name:      "unset review",
			role:      executor.RoleReview,
			wantEntry: forceFileTokenStorageEnv + "=1",
		},
		{
			name:      "preset zero",
			role:      executor.RoleShape,
			preset:    true,
			presetVal: "0",
			wantEntry: forceFileTokenStorageEnv + "=0",
		},
		{
			name:      "preset empty",
			role:      executor.RoleShape,
			preset:    true,
			presetVal: "",
			wantEntry: forceFileTokenStorageEnv + "=",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workDir := t.TempDir()
			capturePath := filepath.Join(t.TempDir(), "capture.json")
			t.Setenv("PATH", binDir)
			t.Setenv("FAKE_AGY_CAPTURE", capturePath)
			t.Setenv("KOGEN_TEST_SENTINEL", "keep-me")
			if tc.preset {
				t.Setenv(forceFileTokenStorageEnv, tc.presetVal)
			} else {
				// Register cleanup via t.Setenv, then unset for this subtest.
				t.Setenv(forceFileTokenStorageEnv, "")
				if err := os.Unsetenv(forceFileTokenStorageEnv); err != nil {
					t.Fatalf("unset %s: %v", forceFileTokenStorageEnv, err)
				}
			}

			t.Setenv("HOME", t.TempDir())
			wantArgs := baselineArgs
			if tc.role != executor.RoleShape {
				wantArgs = slices.Insert(slices.Clone(baselineArgs), slices.Index(baselineArgs, "-p=")+1, "--disable-slash-commands", "--agent", "kogen-"+tc.role)
			}
			parentEnv := os.Environ()
			task := executor.Task{
				Role:   tc.role,
				Root:   workDir,
				Model:  "test-model",
				Effort: "low",
				Schema: json.RawMessage(`{"type":"object"}`),
				Brief:  executor.Brief{Stable: "stable", Dynamic: "dynamic"},
			}
			sess, err := New().Start(context.Background(), task, nil)
			if err != nil {
				t.Fatalf("Start(%s) got err %v, want nil", tc.role, err)
			}
			defer sess.Close()
			if _, err := sess.Round(context.Background(), executor.Input{}); err != nil {
				t.Fatalf("Round(%s) got err %v, want nil", tc.role, err)
			}

			raw, err := os.ReadFile(capturePath)
			if err != nil {
				t.Fatalf("read capture: %v", err)
			}
			var cap fakeAgyCapture
			if err := json.Unmarshal(raw, &cap); err != nil {
				t.Fatalf("unmarshal capture: %v", err)
			}

			if !reflect.DeepEqual(cap.Args, wantArgs) {
				t.Fatalf("args got %v, want %v", cap.Args, wantArgs)
			}

			wantEnv := append([]string(nil), parentEnv...)
			if !tc.preset {
				wantEnv = append(wantEnv, tc.wantEntry)
			}
			gotEnv := append([]string(nil), cap.Env...)
			slices.Sort(wantEnv)
			slices.Sort(gotEnv)
			if !reflect.DeepEqual(gotEnv, wantEnv) {
				t.Fatalf("env got %v, want %v", gotEnv, wantEnv)
			}
			if !slices.Contains(gotEnv, tc.wantEntry) {
				t.Fatalf("env missing %q: got %v", tc.wantEntry, gotEnv)
			}
		})
	}
}
