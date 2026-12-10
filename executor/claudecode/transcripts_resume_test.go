package claudecode

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStartResumesRetainedTranscriptScan(t *testing.T) {
	for _, count := range []int{10050, 10100} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			h := newHarness(t, fakeConfig{})
			opts := h.f.options()
			dir := filepath.Join(ConfigDir(opts.Home), "projects", "-bulk")
			for i := 0; i < count; i++ {
				putTranscript(t, filepath.Join(dir, fmt.Sprintf("%08x-0000-4000-8000-000000000000.jsonl", i)), 10, time.Hour)
			}
			// Use filesystem order, as the scanner does, to place the expired target
			// after the retained prefix rather than assuming sorted filenames.
			d, err := os.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			entries, err := d.ReadDir(-1)
			d.Close()
			if err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(dir, entries[len(entries)-1].Name())
			old := time.Now().Add(-48 * time.Hour)
			if err := os.Chtimes(target, old, old); err != nil {
				t.Fatal(err)
			}
			for pass := 0; pass < 2; pass++ {
				h.events = nil
				h.task.Dir = filepath.Join(t.TempDir(), "start")
				// Each h.start creates a distinct adapter. The second also uses an
				// alias to prove scan state is shared by resolved config directory.
				if pass == 1 {
					alias := filepath.Join(t.TempDir(), "home-alias")
					if err := os.Symlink(opts.Home, alias); err != nil {
						t.Fatal(err)
					}
					opts.Home = alias
				}
				s, err := h.start(opts)
				if err != nil {
					t.Fatal(err)
				}
				if err := s.Close(); err != nil {
					t.Fatal(err)
				}
				rep, ok := startEventTranscripts(t, h)
				wantRemoved, wantKept, wantBound := int64(0), int64(transcriptEntryBound-1), true
				if pass == 1 {
					wantRemoved, wantKept, wantBound = 1, int64(count-transcriptEntryBound), false
				}
				if !ok || rep["removed"] != wantRemoved || rep["kept"] != wantKept || rep["bound_reached"] != wantBound || rep["remove_failed"] != int64(0) || rep["removed_bytes"] != wantRemoved*10 {
					t.Fatalf("pass %d report: %v", pass, rep)
				}
				if exists(target) != (pass == 0) {
					t.Fatalf("pass %d target present=%v", pass, exists(target))
				}
				for _, e := range entries[:len(entries)-1] {
					b, err := os.ReadFile(filepath.Join(dir, e.Name()))
					if err != nil || string(b) != "xxxxxxxxxx" {
						t.Fatalf("retained transcript %s changed: %q, %v", e.Name(), b, err)
					}
				}
			}
		})
	}
}
