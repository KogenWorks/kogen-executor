package claudecode

import (
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

// transcriptEntryBound caps the directory entries one Start reads while pruning transcripts.
const transcriptEntryBound = 10000

// transcriptBatch is the most entries one ReadDir call asks for.
const transcriptBatch = 256

var transcriptName = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.jsonl$`)

// Transcript ownership spans idle intervals as well as running rounds. Serialize registration,
// pruning and release so a concurrent Start cannot prune a newly registered session.
var openTranscripts = struct {
	sync.Mutex
	dirs map[string]map[*session]struct{}
}{dirs: make(map[string]map[*session]struct{})}

func protectTranscripts(configDir string, s *session, retention time.Duration) transcriptReport {
	// ensureRuntime has already prepared the directory. Resolve aliases before sharing ownership.
	abs, _ := filepath.Abs(configDir)
	s.configDir = resolveReal(abs)
	openTranscripts.Lock()
	defer openTranscripts.Unlock()
	if openTranscripts.dirs[s.configDir] == nil {
		openTranscripts.dirs[s.configDir] = make(map[*session]struct{})
	}
	openTranscripts.dirs[s.configDir][s] = struct{}{}
	if retention <= 0 {
		return transcriptReport{}
	}
	names := make(map[string]bool)
	for session := range openTranscripts.dirs[s.configDir] {
		names[session.sessionID+".jsonl"] = true
	}
	return pruneTranscripts(configDir, time.Now(), retention, names)
}

func releaseTranscript(s *session) {
	openTranscripts.Lock()
	defer openTranscripts.Unlock()
	delete(openTranscripts.dirs[s.configDir], s)
	if len(openTranscripts.dirs[s.configDir]) == 0 {
		delete(openTranscripts.dirs, s.configDir)
	}
}

// transcriptReport is what one pruning pass did.
type transcriptReport struct {
	removed, removedBytes, kept, removeFailed int64
	boundReached                              bool
}

// event is the start event's transcripts object, or nil when there is nothing to report.
func (r transcriptReport) event() map[string]any {
	if r.removed == 0 && r.kept == 0 && r.removeFailed == 0 && !r.boundReached {
		return nil
	}
	return map[string]any{
		"removed":       r.removed,
		"removed_bytes": r.removedBytes,
		"kept":          r.kept,
		"remove_failed": r.removeFailed,
		"bound_reached": r.boundReached,
	}
}

// Keep directory streams, rather than replaying entries to find a saved position. A scan
// belongs to the resolved configuration directory, not to an adapter or open session.
var transcriptScans = struct {
	sync.Mutex
	dirs map[string]*transcriptScan
}{dirs: make(map[string]*transcriptScan)}

type transcriptScan struct {
	area   *os.Root
	dir    *os.File
	folder *os.Root
	files  *os.File
	name   string
}

func (s *transcriptScan) closeFolder() {
	if s.files != nil {
		s.files.Close()
		s.folder.Close()
		s.files, s.folder = nil, nil
	}
}

func (s *transcriptScan) close() {
	s.closeFolder()
	s.dir.Close()
	s.area.Close()
}

// sameTranscriptDir also rejects a directory that has been replaced by a symlink.
func sameTranscriptDir(dir *os.File, fi os.FileInfo) bool {
	opened, err := dir.Stat()
	return err == nil && fi.IsDir() && os.SameFile(opened, fi)
}

// pruneTranscripts removes the session transcripts under <config>/projects that were last
// modified more than retention before now, except the protected names. Only regular
// <uuid>.jsonl files directly inside real working-directory folders are candidates; symlinks are
// never followed and every removal goes through an os.Root of the transcript area. At most
// transcriptEntryBound directory entries are read. Interrupted scans continue on the next call.
func pruneTranscripts(configDir string, now time.Time, retention time.Duration, protected map[string]bool) transcriptReport {
	transcriptScans.Lock()
	defer transcriptScans.Unlock()
	var rep transcriptReport
	abs, _ := filepath.Abs(configDir)
	key := resolveReal(abs)
	area := filepath.Join(key, "projects")
	fi, err := os.Lstat(area)
	s := transcriptScans.dirs[key]
	if s != nil && (err != nil || !sameTranscriptDir(s.dir, fi)) {
		s.close()
		delete(transcriptScans.dirs, key)
		s = nil
	}
	if err != nil || !fi.IsDir() {
		return rep
	}
	if s == nil {
		root, err := os.OpenRoot(area)
		if err != nil {
			return rep
		}
		dir, err := root.Open(".")
		if err != nil {
			root.Close()
			return rep
		}
		s = &transcriptScan{area: root, dir: dir}
		transcriptScans.dirs[key] = s
	}
	if s.files != nil {
		fi, err := s.area.Lstat(s.name)
		if err != nil || !sameTranscriptDir(s.files, fi) {
			s.closeFolder()
		}
	}

	read := 0
	for read < transcriptEntryBound {
		if s.files == nil {
			// Read one project at a time so no already-charged projects are lost when
			// a folder consumes the remaining budget.
			entries, err := s.dir.ReadDir(1)
			read += len(entries)
			if len(entries) != 0 && entries[0].Type().IsDir() {
				s.name = entries[0].Name()
				folder, openErr := s.area.OpenRoot(s.name)
				if openErr == nil {
					files, openErr := folder.Open(".")
					if openErr != nil {
						folder.Close()
					} else {
						s.folder, s.files = folder, files
					}
				}
			}
			if err != nil {
				s.close()
				delete(transcriptScans.dirs, key)
				break
			}
			continue
		}
		entries, err := s.files.ReadDir(min(transcriptBatch, transcriptEntryBound-read))
		read += len(entries)
		for _, e := range entries {
			n := e.Name()
			if protected[n] || !transcriptName.MatchString(n) {
				continue
			}
			fi, err := s.folder.Lstat(n)
			if err != nil || !fi.Mode().IsRegular() {
				continue
			}
			if now.Sub(fi.ModTime()) <= retention {
				rep.kept++
				continue
			}
			if err := s.folder.Remove(n); err != nil {
				rep.removeFailed++
				continue
			}
			rep.removed++
			rep.removedBytes += fi.Size()
		}
		if err != nil {
			s.closeFolder()
		}
	}
	rep.boundReached = read >= transcriptEntryBound
	return rep
}
