package claudecode

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestPreToolDualPaths(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, file, notebook, decision, path, reason string }{
		{"protected notebook", "src/a.go", "protected/contract.txt", "deny", "protected/contract.txt", "this is a protected path (protected/contract.txt)"},
		{"outside notebook", "src/a.go", "../outside/notebook.ipynb", "deny", "../outside/notebook.ipynb", "the path is outside the checkout"},
		{"git notebook", "src/a.go", ".git/notebook.ipynb", "deny", ".git/notebook.ipynb", "paths under .git are not editable"},
		{"protected file", "protected/contract.txt", "src/nb.ipynb", "deny", "protected/contract.txt", "this is a protected path (protected/contract.txt)"},
		{"both denied", "protected/contract.txt", ".git/notebook.ipynb", "deny", "protected/contract.txt", "this is a protected path (protected/contract.txt)"},
		{"both allowed", "src/a.go", "src/nb.ipynb", "allow", "src/a.go", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHookEnv(t)
			code, out, stderr := h.run("pretool", map[string]any{"cwd": h.root, "tool_name": "NotebookEdit", "tool_use_id": "id", "tool_input": map[string]any{"file_path": tc.file, "notebook_path": tc.notebook}})
			if code != 0 || stderr != "" {
				t.Fatalf("got exit %d stderr %q, want exit 0 and empty stderr", code, stderr)
			}
			if tc.decision == "allow" {
				if out != "" {
					t.Fatalf("got stdout %q, want empty", out)
				}
			} else {
				var response struct {
					Output struct {
						Event    string `json:"hookEventName"`
						Decision string `json:"permissionDecision"`
						Reason   string `json:"permissionDecisionReason"`
					} `json:"hookSpecificOutput"`
				}
				if err := json.Unmarshal([]byte(out), &response); err != nil {
					t.Fatal(err)
				}
				if response.Output.Event != "PreToolUse" || response.Output.Decision != "deny" || response.Output.Reason != "Kogen: "+tc.reason {
					t.Fatalf("got response %+v, want deny reason %q", response.Output, tc.reason)
				}
			}
			recs := h.sentinels()
			if len(recs) != 1 {
				t.Fatalf("got %d records, want 1", len(recs))
			}
			rec := recs[0]
			if rec.Decision != tc.decision || rec.Path != filepath.Join(h.root, tc.path) || rec.Reason != tc.reason || rec.Nonce != "n1" || rec.Hook != "pretool" || rec.ToolUseID != "id" || rec.ToolName != "NotebookEdit" || rec.Time == "" {
				t.Fatalf("got sentinel %+v, want decision %q path %q reason %q", rec, tc.decision, filepath.Join(h.root, tc.path), tc.reason)
			}
		})
	}
}
