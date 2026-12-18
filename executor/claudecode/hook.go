package claudecode

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/text/unicode/norm"
)

// HookSubcommand is the hidden Kogen subcommand that production wires to RunHook:
// HookCommand = [os.Executable(), HookSubcommand].
const HookSubcommand = "__kogen_executor_hook"

// policy is the hook policy file Start writes into the task directory (0600). It is run
// custody read by the hook processes Claude Code starts; it holds no secrets.
type policy struct {
	// Root is the checkout's real path.
	Root string `json:"root"`
	// Protected are repository-relative protected paths (files or directories).
	Protected []string `json:"protected"`
	// Log is the hook log (JSON lines, append only) every hook writes its sentinel records to.
	Log string `json:"log"`
	// Nonce is per run; sentinel records carry it so a stale log cannot satisfy liveness.
	Nonce string `json:"nonce"`
	// ReadOnly denies every file-writing tool call (the Shape role may inspect the checkout
	// but never change it).
	ReadOnly bool `json:"read_only,omitempty"`
	// ArtifactDir is the executor artifact directory (resolved) when it is the checkout, inside
	// it or a parent of it. File tools may not write to it: it holds this policy and the hook log.
	ArtifactDir string `json:"artifact_dir,omitempty"`
	// ProtectedIDs are the identities of the protected regular files that existed when Start wrote
	// the policy, in walk order. The hook compares them with a call target that has several links.
	ProtectedIDs []fileID `json:"protected_ids,omitempty"`
}

// fileID is the (device, inode) identity of one protected regular file, naming the policy entry
// (the file itself, or the protected directory holding it).
type fileID struct {
	Entry string `json:"entry"`
	Dev   uint64 `json:"dev"`
	Ino   uint64 `json:"ino"`
}

// sentinel is one hook log record: proof the hook ran for a tool call, written BEFORE the hook
// answers.
type sentinel struct {
	Nonce     string `json:"nonce"`
	Hook      string `json:"hook"` // pretool | posttool
	ToolUseID string `json:"tool_use_id"`
	ToolName  string `json:"tool_name"`
	Path      string `json:"path,omitempty"`
	Decision  string `json:"decision"` // allow | deny | observed
	Reason    string `json:"reason,omitempty"`
	Time      string `json:"time"`
}

const maxHookInput = 64 << 20

// hookInput is the part of Claude Code's hook stdin JSON the hooks read.
type hookInput struct {
	CWD       string         `json:"cwd"`
	ToolName  string         `json:"tool_name"`
	ToolUseID string         `json:"tool_use_id"`
	ToolInput map[string]any `json:"tool_input"`
}

// RunHook is the entry point of the hook subcommand: args are everything after the subcommand
// name (`pretool --policy F` or `posttool --policy F`). It reads Claude Code's hook JSON from
// stdin and returns the process exit code.
//
// pretool denies Write/Edit/MultiEdit/NotebookEdit of a protected path, anything under a .git
// directory and anything resolving outside the checkout, answering with the documented
// PreToolUse deny JSON on stdout and exit 0 (the form observed to block under bypassPermissions).
// Any hook failure (no policy, unreadable input, unwritable log) exits 2, the documented
// blocking code. The sentinel record is appended before the answer. posttool only records a
// Bash observation and always exits 0. Nothing but the deny JSON is ever printed to stdout.
func RunHook(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 3 || args[1] != "--policy" || (args[0] != "pretool" && args[0] != "posttool") {
		fmt.Fprintln(stderr, "kogen executor hook: usage: (pretool|posttool) --policy FILE")
		return 2
	}
	mode := args[0]
	fail := func(msg string) int {
		fmt.Fprintln(stderr, "kogen executor hook: "+msg)
		if mode == "posttool" {
			return 0 // observation only: never blocks
		}
		return 2
	}
	var pol policy
	b, err := os.ReadFile(args[2])
	if err != nil {
		return fail("cannot read the policy")
	}
	if err := json.Unmarshal(b, &pol); err != nil || pol.Root == "" || pol.Log == "" {
		return fail("invalid policy")
	}
	raw, err := io.ReadAll(io.LimitReader(stdin, maxHookInput+1))
	if err != nil || len(raw) > maxHookInput {
		return fail("cannot read the hook input")
	}
	var in hookInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return fail("invalid hook input")
	}
	rec := sentinel{Nonce: pol.Nonce, Hook: mode, ToolUseID: in.ToolUseID, ToolName: in.ToolName, Time: time.Now().UTC().Format(time.RFC3339Nano)}
	if mode == "posttool" {
		rec.Decision = "observed"
		if appendSentinel(pol.Log, rec) != nil {
			return fail("cannot write the hook log")
		}
		return 0
	}
	path := ""
	for _, k := range []string{"file_path", "notebook_path"} {
		if s, ok := in.ToolInput[k].(string); ok && s != "" {
			path = s
			break
		}
	}
	allow, reason, resolved := decide(pol, in.CWD, path)
	if file, ok := in.ToolInput["file_path"].(string); allow && ok && file != "" {
		if notebook, ok := in.ToolInput["notebook_path"].(string); ok && notebook != "" {
			if permitted, why, target := decide(pol, in.CWD, notebook); !permitted {
				allow, reason, resolved = false, why, target
			}
		}
	}
	rec.Path, rec.Reason = resolved, reason
	rec.Decision = "allow"
	if !allow {
		rec.Decision = "deny"
	}
	if appendSentinel(pol.Log, rec) != nil {
		return fail("cannot write the hook log")
	}
	if allow {
		return 0
	}
	out, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": "Kogen: " + reason,
	}})
	fmt.Fprintln(stdout, string(out))
	return 0
}

// appendSentinel appends one record (a single O_APPEND write) to the hook log, creating it 0600.
func appendSentinel(log string, rec sentinel) error {
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(log, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(append(b, '\n'))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}

// decide is the pretool policy for one file path (empty: the tool call named none, which is
// refused). It returns whether to allow, the refusal reason and the resolved path for the log.
func decide(pol policy, cwd, raw string) (allow bool, reason, resolved string) {
	if raw == "" {
		return false, "the tool call names no file path", ""
	}
	root := resolveReal(pol.Root)
	base := cwd
	if base == "" || !filepath.IsAbs(base) {
		base = root
	}
	lexical := raw
	if !filepath.IsAbs(lexical) {
		lexical = filepath.Join(base, lexical)
	}
	lexical = filepath.Clean(lexical)
	resolved = resolveReal(lexical)
	if pol.ReadOnly {
		return false, "this role is read-only: it may not change the checkout", resolved
	}
	targets := []string{lexical, resolved}
	if !within(root, resolved) {
		return false, "the path is outside the checkout", resolved
	}
	if pol.ArtifactDir != "" {
		for _, ad := range []string{pol.ArtifactDir, resolveReal(pol.ArtifactDir)} {
			for _, t := range targets {
				if within(ad, t) {
					return false, "this is the executor artifact directory (" + pol.ArtifactDir + ")", resolved
				}
			}
		}
	}
	for _, t := range targets {
		if rel, ok := relUnder(root, t); ok && hasGitComponent(rel) {
			return false, "paths under .git are not editable", resolved
		}
	}
	for _, p := range pol.Protected {
		lp := filepath.Join(root, filepath.FromSlash(p))
		for _, pv := range []string{lp, resolveReal(lp)} {
			for _, t := range targets {
				if within(pv, t) {
					return false, "this is a protected path (" + filepath.ToSlash(p) + ")", resolved
				}
			}
		}
	}
	if entry, ok := hardLinkToProtected(pol, root, resolved); ok {
		return false, "this is a hard link to a protected path (" + entry + ")", resolved
	}
	return true, "", resolved
}

// statID is the (device, inode) and link count of a file's metadata.
func statID(fi os.FileInfo) (dev, ino, nlink uint64, ok bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, 0, false
	}
	return uint64(st.Dev), uint64(st.Ino), uint64(st.Nlink), true
}

// hardLinkToProtected reports the policy entry of the protected regular file the target is
// another hard-link name of. Only an existing regular target with more than one link is
// compared: first with the identities recorded at Start, then with the current identity of each
// protected entry that is a regular file now. It never walks a directory.
func hardLinkToProtected(pol policy, root, target string) (string, bool) {
	fi, err := os.Lstat(target)
	if err != nil || !fi.Mode().IsRegular() {
		return "", false
	}
	dev, ino, nlink, ok := statID(fi)
	if !ok || nlink <= 1 {
		return "", false
	}
	for _, id := range pol.ProtectedIDs {
		if id.Dev == dev && id.Ino == ino {
			return filepath.ToSlash(id.Entry), true
		}
	}
	for _, p := range pol.Protected {
		pfi, err := os.Stat(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil || !pfi.Mode().IsRegular() {
			continue
		}
		if d, i, _, ok := statID(pfi); ok && d == dev && i == ino {
			return filepath.ToSlash(p), true
		}
	}
	return "", false
}

// protectedIDs records the identity of every protected regular file that exists now: an entry
// that is a regular file (a symlinked entry is followed) gives one record, and a directory
// entry gives one record per regular file inside it (symlinks inside are not followed). Anything
// missing, of another type or unreadable is skipped.
func protectedIDs(root string, entries []string) []fileID {
	var out []fileID
	for _, e := range entries {
		p := filepath.Join(root, filepath.FromSlash(e))
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		switch {
		case fi.Mode().IsRegular():
			if d, i, _, ok := statID(fi); ok {
				out = append(out, fileID{Entry: e, Dev: d, Ino: i})
			}
		case fi.IsDir():
			_ = filepath.WalkDir(resolveReal(p), func(_ string, de fs.DirEntry, err error) error {
				if err != nil || !de.Type().IsRegular() {
					return nil
				}
				info, err := de.Info()
				if err != nil {
					return nil
				}
				if d, i, _, ok := statID(info); ok {
					out = append(out, fileID{Entry: e, Dev: d, Ino: i})
				}
				return nil
			})
		}
	}
	return out
}

// resolveReal is p with every symlink resolved, also for a path that does not exist yet (the
// longest existing prefix is resolved and the rest appended) and for a dangling final
// symlink (its target is followed, because a write creates the target).
func resolveReal(p string) string {
	for range 40 {
		p = filepath.Clean(p)
		existing, rest := p, ""
		for {
			if _, err := os.Lstat(existing); err == nil {
				break
			}
			parent := filepath.Dir(existing)
			if parent == existing {
				break
			}
			rest = filepath.Join(filepath.Base(existing), rest)
			existing = parent
		}
		r, err := filepath.EvalSymlinks(existing)
		if err == nil {
			return filepath.Join(r, rest)
		}
		fi, lerr := os.Lstat(existing)
		if lerr != nil || fi.Mode()&os.ModeSymlink == 0 {
			return p
		}
		t, rerr := os.Readlink(existing)
		if rerr != nil {
			return p
		}
		if !filepath.IsAbs(t) {
			parent, err := filepath.EvalSymlinks(filepath.Dir(existing))
			if err != nil {
				return p
			}
			t = filepath.Join(parent, t)
		}
		p = filepath.Join(t, rest)
	}
	return p
}

// within reports whether target is base or below it. Components compare case-insensitively
// and across Unicode canonical normalization (see sameComponent): the usual macOS volume
// distinguishes neither, and over-denying such a name on other systems is the safe side of a
// best-effort prevention.
func within(base, target string) bool {
	_, ok := relUnder(base, target)
	return ok
}

func relUnder(base, target string) (string, bool) {
	b := splitPath(base)
	t := splitPath(target)
	if len(t) < len(b) {
		return "", false
	}
	for i := range b {
		if !sameComponent(b[i], t[i]) {
			return "", false
		}
	}
	return strings.Join(t[len(b):], "/"), true
}

// sameComponent reports whether two path components name the same file on a case- and
// normalization-insensitive volume. A pair that is pure ASCII on both sides is compared with
// strings.EqualFold alone and never normalized.
func sameComponent(a, b string) bool {
	if isASCII(a) && isASCII(b) {
		return strings.EqualFold(a, b)
	}
	return strings.EqualFold(norm.NFC.String(a), norm.NFC.String(b))
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func splitPath(p string) []string {
	var out []string
	for _, c := range strings.Split(filepath.ToSlash(filepath.Clean(p)), "/") {
		if c != "" {
			out = append(out, c)
		}
	}
	return out
}

func hasGitComponent(rel string) bool {
	for _, c := range strings.Split(rel, "/") {
		if sameComponent(c, ".git") {
			return true
		}
	}
	return false
}

// sentinelLog tracks the append-only hook log for one round. A trailing partial
// record is held until its newline is written.
type sentinelLog struct {
	offset  int64
	partial []byte
	records map[string]sentinel
}

func (l *sentinelLog) read(log, nonce string) (map[string]sentinel, error) {
	f, err := os.Open(log)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]sentinel{}, nil
		}
		return nil, err
	}
	defer f.Close()
	if _, err = f.Seek(l.offset, io.SeekStart); err != nil {
		return nil, err
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	l.offset += int64(len(b))
	b = append(l.partial, b...)
	lines := strings.Split(string(b), "\n")
	l.partial = []byte(lines[len(lines)-1])
	if l.records == nil {
		l.records = map[string]sentinel{}
	}
	for _, line := range lines[:len(lines)-1] {
		if line == "" {
			continue
		}
		var r sentinel
		if json.Unmarshal([]byte(line), &r) != nil || r.Hook != "pretool" || r.Nonce != nonce || r.ToolUseID == "" {
			continue
		}
		l.records[r.ToolUseID] = r
	}
	return l.records, nil
}
