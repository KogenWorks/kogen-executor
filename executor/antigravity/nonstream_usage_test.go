package antigravity

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-loop/sys"
)

func TestNonstreamUsage(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 1.2; exit; fi\nprintf '%s' \"$OUTPUT\"\n"
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	cases := []struct {
		name, output string
		negative     bool
		unknown      bool
	}{
		{"input", `{"usage":{"input":-1,"cached":0,"output":5}}`, true, false},
		{"cached", `{"usage":{"input":1,"cached":-1,"output":5}}`, true, false},
		{"output", `{"usage":{"input":1,"cached":0,"output":-1}}`, true, false},
		{"incomplete", `{"usage":{"input":null,"output":-1}}`, true, false},
		{"overflow", `{"usage":{"input":-9223372036854775809}}`, true, false},
		{"exponent", `{"usage":{"output":-1e1000}}`, true, false},
		{"fractional negative", `{"usage":{"input":0,"cached":-0.1e2,"output":0}}`, true, false},
		{"lowercase zero exponent", `{"usage":{"input":-0e1,"cached":0,"output":0}}`, false, true},
		{"uppercase zero exponent", `{"usage":{"input":-0E1,"cached":0,"output":0}}`, false, true},
		{"fractional zero exponent", `{"usage":{"input":-0.0e5,"cached":0,"output":0}}`, false, true},
		{"complete", `{"usage":{"input":1,"cached":0,"output":5}}`, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("OUTPUT", tc.output)
			s, err := New().Start(context.Background(), executor.Task{Role: executor.RoleBuild, Root: t.TempDir()}, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = s.Close() })
			r, err := s.Round(context.Background(), executor.Input{})
			if tc.negative {
				e, ok := sys.AsError(err)
				if !ok || e.Reason != executor.ReasonProtocol || e.Detail != "negative agy usage" {
					t.Fatalf("error got %v, want protocol: negative agy usage", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.unknown {
				if r.Usage.Input != nil || r.Usage.Cached != nil || r.Usage.Output != nil || r.Usage.State != executor.UsageUnknown || r.Usage.Source != executor.UsageNone {
					t.Fatalf("usage got %+v, want no counts, unknown, none", r.Usage)
				}
				return
			}
			if r.Usage.Input == nil || *r.Usage.Input != 1 || r.Usage.Cached == nil || *r.Usage.Cached != 0 || r.Usage.Output == nil || *r.Usage.Output != 5 || r.Usage.State != executor.UsageComplete || r.Usage.Source != executor.UsageHarness {
				t.Fatalf("usage got %+v, want input 1 cached 0 output 5 complete harness", r.Usage)
			}
		})
	}
}
