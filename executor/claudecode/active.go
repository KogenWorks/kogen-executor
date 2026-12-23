package claudecode

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ActiveFile is the name of the file in Root(home) that names the adopted version: a newer
// Claude Code that passed Kogen's hook test (update.go).
const ActiveFile = "active"

// The sources of the Claude Code that runs. The executor_started event has claude_code_source
// SourceUpdated for the adopted version; the calling program uses SourcePinned when the field
// is absent.
const (
	SourceUpdated = "updated"
	SourcePinned  = "pinned"
)

var versionRe = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)

// FirstField is the first whitespace-separated word of answer, or "".
func FirstField(answer string) string {
	f := strings.Fields(answer)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

// Active is the version and executable path Kogen's home names, without running anything: the
// adopted ones when that path is a regular file with an execute bit, otherwise Version and
// RuntimePath. Start and Describe check more, so they may still run the compiled version.
func Active(home string) (version, path string) {
	if v, ok := adoptedVersion(home); ok {
		p := versionPath(home, v)
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return v, p
		}
	}
	return Version, RuntimePath(home)
}

func versionPath(home, version string) string { return filepath.Join(Root(home), version, "claude") }

// adoptedVersion is the content of ActiveFile without surrounding white space; ok is false
// unless it is a version newer than Version.
func adoptedVersion(home string) (string, bool) {
	if home == "" {
		return "", false
	}
	b, err := os.ReadFile(filepath.Join(Root(home), ActiveFile))
	if err != nil {
		return "", false
	}
	v := strings.TrimSpace(string(b))
	if !versionRe.MatchString(v) || slices.Compare(versionNumbers(v), versionNumbers(Version)) <= 0 {
		return "", false
	}
	return v, true
}

// versionNumbers are the numbers of a version that matches versionRe.
func versionNumbers(version string) []int {
	var out []int
	for _, part := range strings.Split(version, ".") {
		n, _ := strconv.Atoi(part) // at most 6 digits
		out = append(out, n)
	}
	return out
}

// adoptedRuntime is the adopted executable and its --version answer. ok is false when no
// version is adopted or its executable fails a check; the compiled version then runs.
func (a *adapter) adoptedRuntime(ctx context.Context) (bin, answer string, ok bool) {
	v, ok := adoptedVersion(a.opts.Home)
	if !ok {
		return "", "", false
	}
	bin = versionPath(a.opts.Home, v)
	info, present, err := a.inspectExecutable(filepath.Dir(bin), 0)
	if err != nil || !present {
		return "", "", false
	}
	answer, err = a.versionOf(ctx, bin, identityOf(info))
	if err != nil || FirstField(answer) != v {
		return "", "", false
	}
	return bin, answer, true
}
