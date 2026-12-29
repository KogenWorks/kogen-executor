package claudecode

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/KogenAI/kogen-executor/executor"
)

// descendantRefresh is how often the descendants of a running child are recorded again: once the
// child has exited, a descendant that left its group is reparented and can no longer be found.
const descendantRefresh = 500 * time.Millisecond

// descendantWait bounds the wait for killed descendants to be gone.
const descendantWait = 3 * time.Second

// processTable returns the text of `ps -A -o pid=,ppid=,pgid=,stat=,lstart=`: one process per line. Tests
// replace it.
var processTable = func() (string, error) {
	out, err := exec.Command("ps", "-A", "-o", "pid=,ppid=,pgid=,stat=,lstart=").Output()
	return string(out), err
}

const stoppedCommandPoll = 5 * time.Second

type StoppedCommand struct {
	PID     int
	PPID    int
	PGID    int
	State   string
	Command string
	Stopped time.Duration
}

// procID identifies one process: a pid alone can be reused, its start time cannot.
type procID struct {
	pid   int
	start string
}

type procRow struct {
	procID
	ppid int
	pgid int
	stat string
}

// readProcesses parses the process table; a listing error yields no rows.
func readProcesses() ([]procRow, bool) {
	text, err := processTable()
	if err != nil {
		return nil, false
	}
	var rows []procRow
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		pgid, err3 := strconv.Atoi(f[2])
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		rows = append(rows, procRow{
			procID: procID{pid, strings.Join(f[4:], " ")},
			ppid:   ppid,
			pgid:   pgid,
			stat:   f[3],
		})
	}
	return rows, true
}

// descendants records the processes below one child, found by following parent pids from the
// child's pid, and stops them when the child's round or preflight ends.
type descendants struct {
	mu        sync.Mutex
	root      int
	rootStart string
	seen      map[procID]bool
	order     []procID
}

// begin sets the child's pid.
func (d *descendants) begin(root int) {
	d.mu.Lock()
	d.root = root
	d.mu.Unlock()
}

// refresh adds the current descendants of the child to the record. A listing error adds nothing.
func (d *descendants) refresh() {
	if d == nil {
		return
	}
	d.mu.Lock()
	root := d.root
	d.mu.Unlock()
	if root <= 0 {
		return
	}
	rows, ok := readProcesses()
	if !ok {
		return
	}
	d.refreshRows(rows)
}

func (d *descendants) refreshRows(rows []procRow) *procRow {
	d.mu.Lock()
	root := d.root
	d.mu.Unlock()
	if root <= 0 {
		return nil
	}
	children := map[int][]procRow{}
	var rootRow *procRow
	for i, r := range rows {
		children[r.ppid] = append(children[r.ppid], r)
		if r.pid == root {
			rootRow = &rows[i]
		}
	}
	if rootRow == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.rootStart == "" {
		d.rootStart = rootRow.start
	} else if d.rootStart != rootRow.start {
		return nil
	}
	if d.seen == nil {
		d.seen = map[procID]bool{}
	}
	visited := map[int]bool{root: true}
	queue := []int{root}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		for _, c := range children[p] {
			if visited[c.pid] {
				continue
			}
			visited[c.pid] = true
			if !d.seen[c.procID] {
				d.seen[c.procID] = true
				d.order = append(d.order, c.procID)
			}
			queue = append(queue, c.pid)
		}
	}
	return rootRow
}

func isStoppedState(stat string) bool {
	return strings.HasPrefix(stat, "T")
}

func processCmdline(pid int) string {
	if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline"); err == nil {
		return strings.TrimSpace(string(b))
	}
	out, _ := exec.Command("ps", "-ww", "-o", "command=", "-p", strconv.Itoa(pid)).Output()
	return strings.TrimSpace(string(out))
}

func blankControlChars(s, keep string) string {
	return strings.Map(func(r rune) rune {
		if (unicode.IsControl(r) || r == '\u2028' || r == '\u2029') && !strings.ContainsRune(keep, r) {
			return ' '
		}
		return r
	}, s)
}

func redactedCommandLine(pid int, env []string) string {
	raw := processCmdline(pid)
	return strings.TrimSpace(blankControlChars(RedactSecrets(blankControlChars(raw, "\t\r\n"), env), ""))
}

func (d *descendants) inspectStopped(now time.Time, env []string, stoppedSince map[procID]time.Time, killed map[procID]bool, onStopped func(StoppedCommand)) {
	if d == nil {
		return
	}
	d.mu.Lock()
	root := d.root
	d.mu.Unlock()
	if root <= 0 {
		return
	}
	rows, ok := readProcesses()
	if !ok {
		return
	}
	rootRow := d.refreshRows(rows)
	agentPGID := root
	if rootRow != nil && rootRow.pgid > 0 {
		agentPGID = rootRow.pgid
	}
	d.mu.Lock()
	list := append([]procID(nil), d.order...)
	d.mu.Unlock()

	byID := make(map[procID]procRow, len(rows))
	for _, r := range rows {
		byID[r.procID] = r
	}
	for id := range stoppedSince {
		if _, alive := byID[id]; !alive {
			delete(stoppedSince, id)
		}
	}

	killedPGIDs := map[int]bool{}
	var events []StoppedCommand
	for _, id := range list {
		if id.pid == root || killed[id] {
			continue
		}
		r, alive := byID[id]
		if !alive || !isStoppedState(r.stat) {
			delete(stoppedSince, id)
			continue
		}
		if killedPGIDs[r.pgid] {
			killed[id] = true
			delete(stoppedSince, id)
			continue
		}
		since, seen := stoppedSince[id]
		if !seen {
			stoppedSince[id] = now
			continue
		}
		elapsed := now.Sub(since)
		if elapsed < executor.StoppedCommandLimit {
			continue
		}
		cmdLine := redactedCommandLine(r.pid, env)
		syscall.Kill(r.pid, syscall.SIGKILL)
		if r.pgid > 0 && r.pgid == r.pid && r.pgid != agentPGID {
			syscall.Kill(-r.pgid, syscall.SIGKILL)
			killedPGIDs[r.pgid] = true
		}
		killed[id] = true
		delete(stoppedSince, id)
		events = append(events, StoppedCommand{
			PID:     r.pid,
			PPID:    r.ppid,
			PGID:    r.pgid,
			State:   r.stat,
			Command: cmdLine,
			Stopped: elapsed,
		})
	}
	if onStopped != nil {
		for _, ev := range events {
			onStopped(ev)
		}
	}
}

func (d *descendants) watchStopped(ctx context.Context, env []string, onStopped func(StoppedCommand)) func() {
	clk := executor.StoppedCommandClockFromContext(ctx)
	ticks, stopTicker := clk.NewTicker(stoppedCommandPoll)
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		defer stopTicker()
		stoppedSince := map[procID]time.Time{}
		killed := map[procID]bool{}
		for {
			select {
			case <-done:
				return
			case now, ok := <-ticks:
				if !ok {
					return
				}
				d.inspectStopped(now, env, stoppedSince, killed, onStopped)
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(done)
			<-finished
		})
	}
}

// track refreshes the record every descendantRefresh until the returned function is called.
func (d *descendants) track() (end func()) {
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		t := time.NewTicker(descendantRefresh)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				d.refresh()
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(done)
			<-finished
		})
	}
}

// running reports whether the recorded process is still alive and still the same process; a
// zombie awaiting its reaper counts as gone.
func (id procID) running(rows []procRow) bool {
	for _, r := range rows {
		if r.procID != id {
			continue
		}
		if err := syscall.Kill(id.pid, 0); err != nil && err != syscall.EPERM {
			return false
		}
		out, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(id.pid)).Output()
		stat := strings.TrimSpace(string(out))
		return stat == "" || !strings.HasPrefix(stat, "Z")
	}
	return false
}

// stop sends SIGKILL to each recorded descendant that is still the same live process, then
// waits a bounded time for them to be gone. It records the current descendants first. Without a
// process listing nothing is signalled.
func (d *descendants) stop() {
	if d == nil {
		return
	}
	d.refresh()
	d.mu.Lock()
	list := append([]procID(nil), d.order...)
	d.mu.Unlock()
	if len(list) == 0 {
		return
	}
	rows, ok := readProcesses()
	if !ok {
		return
	}
	for _, id := range list {
		if id.running(rows) {
			syscall.Kill(id.pid, syscall.SIGKILL)
		}
	}
	end := time.Now().Add(descendantWait)
	for time.Now().Before(end) {
		rows, ok := readProcesses()
		if !ok {
			return
		}
		pending := false
		for _, id := range list {
			if id.running(rows) {
				pending = true
				break
			}
		}
		if !pending {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// DescendantTracker follows the processes below one child of another executor adapter.
type DescendantTracker struct {
	desc descendants
	end  func()
}

// TrackDescendants records the descendants of the running child root, again and again until
// Stop. Call it before the child is reaped, so that root still names that child.
func TrackDescendants(root int) *DescendantTracker {
	t := &DescendantTracker{}
	t.desc.begin(root)
	t.desc.refresh()
	t.end = t.desc.track()
	return t
}

// Refresh adds the current descendants to the record.
func (t *DescendantTracker) Refresh() { t.desc.refresh() }

// Live refreshes the record and returns the pids of its processes that are still running.
// Without a process listing it returns none.
func (t *DescendantTracker) Live() []int {
	t.desc.refresh()
	t.desc.mu.Lock()
	list := append([]procID(nil), t.desc.order...)
	t.desc.mu.Unlock()
	rows, ok := readProcesses()
	if !ok {
		return nil
	}
	var pids []int
	for _, id := range list {
		if id.running(rows) {
			pids = append(pids, id.pid)
		}
	}
	return pids
}

// Stop ends the tracking and kills every recorded descendant that is still the same process.
func (t *DescendantTracker) Stop() {
	t.end()
	t.desc.stop()
}

func (t *DescendantTracker) WatchStopped(ctx context.Context, env []string, onStopped func(StoppedCommand)) func() {
	return t.desc.watchStopped(ctx, env, onStopped)
}
