package antigravity

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-loop/sys"
)

func TestRoundOutput(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 1.2; exit; fi\nprintf '%s' \"$OUTPUT\"\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	cases := []struct {
		output, role    string
		valid, complete bool
		ending          executor.Ending
	}{
		{` {"ending":"no_call","usage":{"input":1,"cached":2,"output":3}} `, executor.RoleReview, true, true, executor.EndNoCall},
		{`{"usage":{"input":1,"output":3}}`, executor.RoleShape, true, false, executor.EndFinish},
		{`[1,2]`, executor.RoleBuild, true, false, executor.EndFinish},
		{`null`, executor.RoleReview, true, false, executor.EndFinish},
		{`{} extra`, executor.RoleReview, false, false, ""},
		{``, executor.RoleReview, false, false, ""},
	}
	for _, c := range cases {
		t.Run(c.output, func(t *testing.T) {
			t.Setenv("OUTPUT", c.output)
			s, err := New().Start(context.Background(), executor.Task{Role: c.role, Root: t.TempDir()}, nil)
			if err != nil {
				t.Fatal(err)
			}
			r, err := s.Round(context.Background(), executor.Input{})
			if !c.valid {
				e, ok := sys.AsError(err)
				if !ok || e.Reason != executor.ReasonProtocol {
					t.Fatalf("error %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if r.Ending != c.ending || (r.Usage.State == executor.UsageComplete) != c.complete {
				t.Fatalf("result %+v", r)
			}
			if c.role == executor.RoleBuild {
				if len(r.Structured) != 0 {
					t.Fatal("build submission")
				}
			} else if !json.Valid(r.Structured) {
				t.Fatalf("structured %s", r.Structured)
			}
			if r.Handle.Version != "agy 1.2" || r.Handle.Role != c.role || r.Handle.Resume != executor.ResumeNone {
				t.Fatalf("handle %+v", r.Handle)
			}
		})
	}
}

func TestNonzeroExitRejectsValidOutput(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "agy"), []byte(`#!/bin/sh
echo '{"event":"result","result":{"status":"SUCCESS","structured_output":{},"conversation_id":"one"}}'
exit 1
`), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root)
	s := session{task: executor.Task{Root: root, Schema: json.RawMessage("{}")}}
	_, err := s.Round(context.Background(), executor.Input{})
	if e, ok := sys.AsError(err); !ok || e.Reason != executor.ReasonFailed {
		t.Fatalf("error %v", err)
	}
}
