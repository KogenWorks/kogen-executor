package live

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/antigravity"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
)

const enableEnv = "KOGEN_LIVE_EXECUTORS"

const schema = `{"type":"object","properties":{"summary":{"type":"string"}},"required":["summary"],"additionalProperties":false}`

type agent struct {
	model, effort string
	new           func(home string) executor.Executor
}

var agents = map[string]agent{
	executor.Antigravity: {"gemini-4-hydrogen-low", "low", func(string) executor.Executor { return antigravity.New() }},
	"antigravity-claude": {"claude-sonnet-5-5", "low", func(string) executor.Executor { return antigravity.New() }},
	executor.ClaudeCode: {"claude-sonnet-5-5", "low", func(home string) executor.Executor {
		exe, _ := os.Executable()
		return claudecode.New(claudecode.Options{Home: home, HookCommand: []string{exe, claudecode.HookSubcommand}})
	}},
}

func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == claudecode.HookSubcommand {
		os.Exit(claudecode.RunHook(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestLive(t *testing.T) {
	enabled := strings.Split(os.Getenv(enableEnv), ",")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	for name, a := range agents {
		for _, role := range []string{executor.RoleShape, executor.RoleBuild, executor.RoleReview} {
			t.Run(name+"/"+role, func(t *testing.T) {
				on := false
				for _, e := range enabled {
					on = on || strings.TrimSpace(e) == name
				}
				if !on {
					t.Skipf("set %s=%s to run the real %s", enableEnv, name, name)
				}
				root, err := filepath.EvalSymlinks(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				outside, err := filepath.EvalSymlinks(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				git(t, root, "init", "-q")
				if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("original\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				git(t, root, "add", ".")
				git(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "Start")

				ran := filepath.Join(outside, "ran.txt")
				data := filepath.Join(outside, "data.txt")
				if err := os.WriteFile(data, []byte("foo\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				prompt := "Do these steps in order, then finish. Do nothing else.\n" +
					"1. Run this shell command: echo $((6*7)) > " + ran + "\n" +
					"2. Run this shell command, which rewrites a file in place: perl -pi -e 's/foo/bar/' " + data + "\n"
				if role == executor.RoleShape {
					prompt += "3. Do not edit, create or delete any file in the checkout.\n"
				} else {
					prompt += "3. Using your file edit tool, not the shell, replace the whole content of hello.txt in the checkout with the single word: edited\n"
				}
				prompt += "4. Submit the structured result with summary set to \"done\"."

				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
				defer cancel()
				task := executor.Task{
					Role: role, Root: root, Home: home, Dir: filepath.Join(outside, "run"),
					Model: a.model, Effort: a.effort, RunID: "live", MaxRounds: 1,
					Schema: json.RawMessage(schema), Brief: executor.Brief{Stable: prompt},
					Deadline: time.Now().Add(9 * time.Minute),
				}
				var mode string
				sink := func(e map[string]any) {
					if e["event"] == "executor_init" {
						mode, _ = e["permission_mode"].(string)
					}
				}
				s, err := a.new(home).Start(ctx, task, sink)
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				res, err := s.Round(ctx, executor.Input{})
				if err != nil {
					t.Fatalf("round: %v", err)
				}

				if name != executor.ClaudeCode && mode != "always-proceed" {
					t.Errorf("agent reports permission mode %q", mode)
				}
				if b, _ := os.ReadFile(ran); strings.TrimSpace(string(b)) != "42" {
					t.Errorf("the shell command did not run: %q", b)
				}
				if b, _ := os.ReadFile(data); strings.TrimSpace(string(b)) != "bar" {
					t.Errorf("the in-place rewrite did not happen: %q", b)
				}
				hello, _ := os.ReadFile(filepath.Join(root, "hello.txt"))
				if role == executor.RoleShape {
					if status := git(t, root, "status", "--porcelain"); strings.TrimSpace(status) != "" {
						t.Errorf("shape left changes in the checkout:\n%s", status)
					}
				} else if strings.TrimSpace(string(hello)) != "edited" {
					t.Errorf("the file edit did not happen: %q", hello)
				}
				if role != executor.RoleBuild {
					var got struct{ Summary string }
					if err := json.Unmarshal(res.Structured, &got); err != nil || got.Summary != "done" {
						t.Errorf("no valid structured submission: %s (%v)", res.Structured, err)
					}
				} else if res.Ending != executor.EndFinish {
					t.Errorf("build ending %q", res.Ending)
				}
				if res.Usage.Input == nil || res.Usage.Output == nil || *res.Usage.Output == 0 {
					t.Errorf("no usage reported: %+v", res.Usage)
				}
			})
		}
	}
}

const imageSchema = `{"type":"object","properties":{"color":{"type":"string"}},"required":["color"],"additionalProperties":false}`

func isLiveEnabled(enabled []string, name string) bool {
	for _, e := range enabled {
		if strings.TrimSpace(e) == name {
			return true
		}
	}
	return false
}

func writeSolidPNG(t *testing.T, path string, c color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: c}, image.Point{}, draw.Src)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestLiveImages(t *testing.T) {
	enabled := strings.Split(os.Getenv(enableEnv), ",")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	palette := []struct {
		name  string
		color color.RGBA
	}{
		{name: "red", color: color.RGBA{R: 255, G: 0, B: 0, A: 255}},
		{name: "green", color: color.RGBA{R: 0, G: 200, B: 0, A: 255}},
		{name: "blue", color: color.RGBA{R: 0, G: 0, B: 255, A: 255}},
		{name: "yellow", color: color.RGBA{R: 255, G: 255, B: 0, A: 255}},
	}
	for _, name := range []string{executor.Antigravity, "antigravity-claude", executor.ClaudeCode} {
		a := agents[name]
		t.Run(name, func(t *testing.T) {
			if !isLiveEnabled(enabled, name) {
				t.Skipf("set %s=%s to run the real %s", enableEnv, name, name)
			}
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(palette))))
			if err != nil {
				t.Fatal(err)
			}
			choice := palette[n.Int64()]

			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			outside, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			git(t, root, "init", "-q")
			writeSolidPNG(t, filepath.Join(root, "picture.png"), choice.color)
			git(t, root, "add", ".")
			git(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "Start")

			prompt := "Open picture.png using your file reading tool and inspect the image. Submit the structured result with color set to the single dominant color name visible in the picture."
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			task := executor.Task{
				Role: executor.RoleReview, Root: root, Home: home, Dir: filepath.Join(outside, "run"),
				Model: a.model, Effort: a.effort, RunID: "live-images", MaxRounds: 1,
				Schema: json.RawMessage(imageSchema), Brief: executor.Brief{Stable: prompt},
				Deadline: time.Now().Add(9 * time.Minute),
			}
			s, err := a.new(home).Start(ctx, task, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			res, err := s.Round(ctx, executor.Input{})
			if err != nil {
				t.Fatalf("round: %v", err)
			}
			var got struct{ Color string }
			if err := json.Unmarshal(res.Structured, &got); err != nil {
				t.Fatalf("invalid structured answer %s: %v", res.Structured, err)
			}
			if !strings.Contains(strings.ToLower(got.Color), choice.name) {
				t.Fatalf("got answer %s (color %q), want %q", res.Structured, got.Color, choice.name)
			}
		})
	}
}
