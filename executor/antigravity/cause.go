package antigravity

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/KogenAI/kogen-executor/executor/claudecode"
)

const (
	// causeChars bounds agy's own message in a failure detail.
	causeChars = 300
	// stderrLineBytes bounds what is kept of one standard error line.
	stderrLineBytes = 64 << 10
	// stderrGrace is the wait for the end of standard error once agy has exited: a child it
	// left behind can hold the pipe open.
	stderrGrace = time.Second
)

// lastLine keeps the start of the last non-empty line of what is written to it.
type lastLine struct {
	mu            sync.Mutex
	current, last []byte
}

func (l *lastLine) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := len(p)
	for len(p) > 0 {
		part, rest, ended := bytes.Cut(p, []byte("\n"))
		l.current = append(l.current, part[:min(len(part), stderrLineBytes-len(l.current))]...)
		if ended {
			if hasText(l.current) {
				l.last = append(l.last[:0], l.current...)
			}
			l.current = l.current[:0]
		}
		p = rest
	}
	return n, nil
}

func (l *lastLine) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if hasText(l.current) {
		return string(l.current)
	}
	return string(l.last)
}

func hasText(line []byte) bool {
	return bytes.IndexFunc(line, func(r rune) bool { return !unicode.IsSpace(r) && !unicode.IsControl(r) }) >= 0
}

// failureCause is agy's own message as the ending of a failure detail, or "" without one: the
// error or response of an unsuccessful result, or else the last line of standard error. env is
// agy's environment, whose secrets are masked.
func failureCause(result json.RawMessage, stderr string, env []string) string {
	texts := []string{stderr}
	var r struct {
		Status   json.RawMessage `json:"status"`
		Error    json.RawMessage `json:"error"`
		Response json.RawMessage `json:"response"`
	}
	if json.Unmarshal(result, &r) == nil && jsonText(r.Status) != "SUCCESS" {
		var object struct {
			Message json.RawMessage `json:"message"`
		}
		_ = json.Unmarshal(r.Error, &object)
		texts = []string{jsonText(r.Error), jsonText(object.Message), jsonText(r.Response), stderr}
	}
	for _, text := range texts {
		// Masking comes before the cut, which could leave part of a secret.
		text = maskedLine(text, env)
		if text == "" {
			continue
		}
		if chars := []rune(text); len(chars) > causeChars {
			text = string(chars[:causeChars])
		}
		return ": " + text
	}
	return ""
}

// maskedLine is text on one line with its credentials, and the secrets of env, masked.
func maskedLine(text string, env []string) string {
	// The masking needs the line ends, but takes other control characters for text, not for
	// separators.
	return strings.TrimSpace(blankControls(claudecode.RedactSecrets(blankControls(text, "\t\r\n"), env), ""))
}

// jsonText is the string raw holds, or "" when it holds none.
func jsonText(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

// blankControls replaces line breaks and other control characters by spaces, except those in keep.
func blankControls(s, keep string) string {
	return strings.Map(func(r rune) rune {
		if (unicode.IsControl(r) || r == '\u2028' || r == '\u2029') && !strings.ContainsRune(keep, r) {
			return ' '
		}
		return r
	}, s)
}
