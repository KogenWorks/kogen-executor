package claudecode

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveRealDanglingDirectorySymlink(t *testing.T) {
	h := newHookEnv(t, "deep/protected")
	if err := os.MkdirAll(filepath.Join(h.root, "deep/sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	h.symlink("deep/sub", "link")
	h.symlink("../protected/new.txt", "deep/sub/escape")
	h.symlink(filepath.Join(h.root, "deep/protected/new.txt"), "absolute")
	h.symlink("loop", "loop")

	cases := []struct {
		name, path, want string
	}{
		{"dangling through directory alias", "link/escape", "deep/protected/new.txt"},
		{"relative dangling", "deep/sub/escape", "deep/protected/new.txt"},
		{"absolute dangling", "absolute", "deep/protected/new.txt"},
		{"missing suffix", "link/missing/new.txt", "deep/sub/missing/new.txt"},
		{"loop", "loop", "loop"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveReal(filepath.Join(h.root, tc.path))
			want := filepath.Join(h.root, tc.want)
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}

	allow, reason, resolved := decide(policy{Root: h.root, Protected: []string{"deep/protected"}}, h.root, "link/escape")
	want := filepath.Join(h.root, "deep/protected/new.txt")
	if allow || reason != "this is a protected path (deep/protected)" || resolved != want {
		t.Errorf("got (%t, %q, %q), want (false, %q, %q)", allow, reason, resolved, "this is a protected path (deep/protected)", want)
	}
}
