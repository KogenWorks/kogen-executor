package claudecode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/KogenAI/kogen-loop/sys"
)

// The update check: it looks for a newer Claude Code and adopts it only when it passes the hook
// test (candidate.go). Update runs it on demand, Start once a day with Options.DailyUpdate.

// harnessFile is the name of the file in Root(home) that records the last check.
const harnessFile = "harness.json"

// latestTimeout is the only time limit of the lookup of the latest version, its body included.
const latestTimeout = 60 * time.Second

// checkInterval is the age of the last check after which Start makes another one.
const checkInterval = 24 * time.Hour

// answerShown is how many characters of a malformed answer are quoted.
const answerShown = 40

// harnessRecord is the content of harnessFile.
type harnessRecord struct {
	CheckedAt  string            `json:"checked_at"`
	LastResult string            `json:"last_result"`
	Failed     map[string]string `json:"failed"` // version -> failing check
}

// checkResult is what a check that found out about the latest version did.
type checkResult struct {
	line    string // for out and last_result
	latest  string // the latest version
	failed  string // the failing check of latest, when this check tested it
	adopted bool   // this check wrote latest into ActiveFile
}

// Update waits for the install lock and runs one check for a newer Claude Code, whatever the age
// of the last one. It writes one line to out that says what the check did. A problem is returned
// as environment/claude_code_update_unfinished with exit 3; a cancelled caller and an unsupported
// platform or missing home get the errors of Start.
func Update(ctx context.Context, opts Options, out io.Writer) error {
	a := New(opts).(*adapter)
	if ctx.Err() != nil {
		return classify(ctx)
	}
	if err := a.supported(); err != nil {
		return err
	}
	if err := a.ensureDirs(); err != nil {
		return unfinished(err)
	}
	root := Root(opts.Home)
	lock, err := lockInstall(ctx, filepath.Join(root, "install.lock"), a.stderr())
	if err != nil {
		if ctx.Err() != nil {
			return err
		}
		return unfinished(err)
	}
	defer lock.Close()

	result, err := a.checkAndRecord(ctx, a.stderr())
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "kogen: %s\n", result.line); err != nil {
		return unfinished(err)
	}
	return nil
}

// checkWhenDue is the check of Start. It runs when one is due and no other process holds the
// install lock, without waiting for it, and writes a line only about a hook test it ran. It
// reports no problem: the version in use stays. The caller sees its own cancellation in ctx.
func (a *adapter) checkWhenDue(ctx context.Context) {
	root := Root(a.opts.Home)
	record := filepath.Join(root, harnessFile)
	if !checkDue(record) {
		return
	}
	lock, ok := tryLockInstall(filepath.Join(root, "install.lock"))
	if !ok {
		return
	}
	defer lock.Close()
	// Another process may have ended its check since the record was read.
	if !checkDue(record) {
		return
	}
	// The progress of the installation comes before the result is known, so it is not written.
	result, err := a.checkAndRecord(ctx, io.Discard)
	if err == nil && (result.adopted || result.failed != "") {
		fmt.Fprintf(a.stderr(), "kogen: %s\n", result.line)
	}
}

// checkDue reports whether the record at path has no time of a last check, or one that is more
// than checkInterval old or in the future.
func checkDue(path string) bool {
	at, err := time.Parse(time.RFC3339, readHarness(path).CheckedAt)
	if err != nil {
		return true
	}
	age := time.Since(at)
	return age < 0 || age > checkInterval
}

// checkAndRecord runs one check and records it in harnessFile. The progress of an installation
// goes to progress. Its error is that of Update. The caller holds the install lock.
func (a *adapter) checkAndRecord(ctx context.Context, progress io.Writer) (checkResult, error) {
	var none checkResult
	root := Root(a.opts.Home)
	// The version in use is the one Start would run.
	inUse := Version
	if _, answer, adopted := a.adoptedRuntime(ctx); adopted {
		inUse = FirstField(answer)
	}
	if ctx.Err() != nil {
		return none, classify(ctx)
	}
	record := readHarness(filepath.Join(root, harnessFile))
	result, err := a.checkForUpdate(ctx, inUse, record.Failed, progress)
	if err != nil && ctx.Err() != nil {
		return none, classify(ctx) // the check did not end, so there is no result to record
	}

	if _, serr := os.Lstat(filepath.Join(root, ActiveFile)); errors.Is(serr, fs.ErrNotExist) {
		if werr := a.replaceFile(ActiveFile, []byte(inUse+"\n")); err == nil {
			err = werr
		}
	}
	record.CheckedAt = time.Now().UTC().Format(time.RFC3339)
	if err != nil {
		record.LastResult = errorDetail(err)
	} else {
		record.LastResult = result.line
		if result.failed != "" {
			record.Failed[result.latest] = result.failed
		}
	}
	if werr := a.replaceFile(harnessFile, mustJSON(record)); werr != nil {
		if err != nil {
			return none, unfinished(errors.New(errorDetail(err) + "; " + errorDetail(werr)))
		}
		if result.adopted {
			// A problem leaves no folder of the candidate, so active must not name it either.
			undo := a.replaceFile(ActiveFile, []byte(inUse+"\n"))
			if undo == nil {
				undo = os.RemoveAll(filepath.Dir(versionPath(a.opts.Home, result.latest)))
			}
			if undo != nil {
				werr = errors.New(errorDetail(werr) + "; " + errorDetail(undo))
			}
		}
		return none, unfinished(werr)
	}
	if err != nil {
		return none, unfinished(err)
	}
	return result, nil
}

// checkForUpdate asks for the latest version and, when it is newer than inUse and not in failed,
// installs and tests it. It adopts a version that passes and removes one that does not. After an
// error no folder of the candidate is left. The progress of the installation goes to progress.
// The caller holds the install lock.
func (a *adapter) checkForUpdate(ctx context.Context, inUse string, failed map[string]string, progress io.Writer) (checkResult, error) {
	var none checkResult
	base, seam, err := seamOrigin()
	if err != nil {
		return none, err
	}
	if !seam {
		base = downloadBase
	}
	latest, err := latestVersion(ctx, base)
	if err != nil {
		return none, err
	}
	if slices.Compare(versionNumbers(latest), versionNumbers(inUse)) <= 0 {
		return checkResult{latest: latest, line: "Claude Code " + inUse + " is current (latest is " + latest + ")"}, nil
	}
	// active may already name the candidate, whose folder is then missing or unusable. It must
	// not name a version that has not passed.
	if b, err := os.ReadFile(filepath.Join(Root(a.opts.Home), ActiveFile)); err == nil && strings.TrimSpace(string(b)) == latest {
		if err := a.replaceFile(ActiveFile, []byte(inUse+"\n")); err != nil {
			return none, err
		}
	}
	if check, ok := failed[latest]; ok {
		return checkResult{latest: latest, line: "Claude Code " + latest + " failed Kogen's hook self-test earlier (" + oneLine(check) + "); staying on " + inUse}, nil
	}

	if err := a.removeLeftovers(); err != nil {
		return none, err
	}
	bin := versionPath(a.opts.Home, latest)
	dir := filepath.Dir(bin)
	// An interrupted check may have left the candidate's folder.
	if err := os.RemoveAll(dir); err != nil {
		return none, unavailable("cannot remove " + dir + ": " + err.Error())
	}
	platform, _ := pinFor(a.goos, a.goarch)
	if err := a.installRelease(ctx, base, latest, platform, true, progress); err != nil {
		return none, err
	}
	check, err := a.testCandidate(ctx, bin)
	if err == nil && check == "" {
		if err = a.replaceFile(ActiveFile, []byte(latest+"\n")); err == nil {
			return checkResult{latest: latest, adopted: true,
				line: "Claude Code " + latest + " passed Kogen's hook self-test; now active (was " + inUse + ")"}, nil
		}
	}
	if rerr := os.RemoveAll(dir); rerr != nil {
		detail := "cannot remove " + dir + ": " + rerr.Error()
		if err != nil {
			detail = errorDetail(err) + "; " + detail
		}
		return none, unavailable(detail)
	}
	if err != nil {
		return none, err
	}
	check = oneLine(check)
	return checkResult{latest: latest, failed: check,
		line: "Claude Code " + latest + " failed Kogen's hook self-test (" + check + "); staying on " + inUse}, nil
}

// latestVersion is the answer of base/latest without surrounding white space. The detail of its
// error begins with "unreachable", "malformed answer" or "timeout".
func latestVersion(ctx context.Context, base string) (string, error) {
	limited, cancel := context.WithTimeout(ctx, latestTimeout)
	defer cancel()
	source := base + "/latest"
	fail := func(err error) (string, error) {
		if errors.Is(limited.Err(), context.DeadlineExceeded) {
			return "", unavailable("timeout: no complete answer from " + source + " within " + latestTimeout.String())
		}
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", unavailable("unreachable: " + source + ": " + err.Error())
	}
	req, err := http.NewRequestWithContext(limited, http.MethodGet, source, nil)
	if err != nil {
		return fail(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fail(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fail(errors.New("HTTP " + resp.Status))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fail(err)
	}
	answer := strings.TrimSpace(string(body))
	if !versionRe.MatchString(answer) {
		if r := []rune(answer); len(r) > answerShown {
			answer = string(r[:answerShown]) + "..."
		}
		return "", unavailable("malformed answer from " + source + ": " + strconv.Quote(answer))
	}
	return answer, nil
}

// readHarness is the record at path; a missing or unreadable one is empty.
func readHarness(path string) harnessRecord {
	var r harnessRecord
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &r) != nil {
		r = harnessRecord{}
	}
	if r.Failed == nil {
		r.Failed = map[string]string{}
	}
	return r
}

// replaceFile replaces the file name in Root whole: a reader sees the old file or the new one.
// The caller holds the install lock.
func (a *adapter) replaceFile(name string, content []byte) error {
	root := Root(a.opts.Home)
	path := filepath.Join(root, name)
	fail := func(err error) error { return unavailable("cannot write " + path + ": " + cause(err)) }
	f, err := os.CreateTemp(root, ".partial-")
	if err != nil {
		return fail(err)
	}
	defer os.Remove(f.Name()) // nothing is there after the rename
	_, err = f.Write(content)
	if err == nil {
		err = a.syncFile(f)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		return fail(err)
	}
	return nil
}

// oneLine joins the lines of s with spaces.
func oneLine(s string) string {
	return strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
}

// errorDetail is what err says without its class and reason.
func errorDetail(err error) string {
	if e, ok := sys.AsError(err); ok {
		return e.Detail
	}
	return err.Error()
}

// unfinished is the error of a check that ran into a problem.
func unfinished(err error) error {
	return sys.Fail("environment", "claude_code_update_unfinished", errorDetail(err), 3)
}
