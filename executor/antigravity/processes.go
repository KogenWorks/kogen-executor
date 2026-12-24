package antigravity

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	"github.com/KogenAI/kogen-executor/executor"
)

// recordProcesses emits the evidence of a silent round: one record for each live descendant of
// agy, taken before they are ended. env is agy's environment, whose secrets are masked.
func (s *session) recordProcesses(emit executor.Sink, pids []int, env []string) {
	if emit == nil {
		return
	}
	var records []map[string]any
	for _, pid := range pids {
		ids := strings.Fields(psValue(pid, "ppid=,pgid=,stat="))
		if len(ids) != 3 {
			continue // gone since it was listed
		}
		ppid, _ := strconv.Atoi(ids[0])
		pgid, _ := strconv.Atoi(ids[1])
		record := map[string]any{"pid": pid, "ppid": ppid, "pgid": pgid, "state": ids[2], "command": maskedLine(processValue(pid, "cmdline", "command="), env)}
		// ps does not give the session id on every system.
		if sid, _, errno := syscall.RawSyscall(syscall.SYS_GETSID, uintptr(pid), 0, 0); errno == 0 {
			record["session"] = int(sid)
		}
		if wait := processValue(pid, "wchan", "wchan="); wait != "" && wait != "-" && wait != "0" {
			record["wait_channel"] = wait
		}
		records = append(records, record)
	}
	if len(records) != 0 {
		emit(map[string]any{"event": "executor_silent_processes", "role": s.task.Role, "executor": executor.Antigravity, "session_id": s.handle.SessionID, "processes": records})
	}
}

// processValue reads one value of a process from /proc, which gives it in full, or from ps
// where there is no /proc.
func processValue(pid int, file, column string) string {
	if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/" + file); err == nil {
		return strings.TrimSpace(string(b))
	}
	return psValue(pid, column)
}

// psValue is what ps prints of one process in columns, or "" when it cannot.
func psValue(pid int, columns string) string {
	out, _ := exec.Command("ps", "-ww", "-o", columns, "-p", strconv.Itoa(pid)).Output()
	return strings.TrimSpace(string(out))
}
