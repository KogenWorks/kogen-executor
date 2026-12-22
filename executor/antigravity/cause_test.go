package antigravity

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFailureCauseIsOneBoundedMaskedLine(t *testing.T) {
	env := []string{"DB_PASSWORD=env-held-FAKE-value-5678", "KEY_SECRET=one-FAKE\n\ttwo-FAKE"}
	long := strings.Repeat("é", 299)
	for _, tc := range []struct {
		name, result, stderr, want string
	}{
		{"line breaks and controls", `{"status":"ERROR","error":"one\r\ntwo\tthree\u0007\u2028four\n"}`, "", ": one  two three  four"},
		{"300 characters", "", long + "y", ": " + long + "y"},
		{"301 characters", "", long + "yz", ": " + long + "y"},
		{"secret environment value", "", "login env-held-FAKE-value-5678 refused", ": login [redacted] refused"},
		{"secret across the cut", "", strings.Repeat("x ", 140) + "env-held-FAKE-value-5678", ": " + strings.Repeat("x ", 140) + "[redacted]"},
		{"cookie ends at its line", `{"status":"ERROR","error":"Cookie: a=b\nrefused"}`, "", ": Cookie: [redacted] refused"},
		{"control character before a credential", "", "Authorization:\aBearer abc123def456", ": Authorization: Bearer [redacted]"},
		{"control character after an option", "", "agy --token\x00abc123def456", ": agy --token [redacted]"},
		{"secret environment value with line breaks", `{"status":"ERROR","error":"got one-FAKE\n\ttwo-FAKE end"}`, "", ": got [redacted] end"},
		{"result not an object", `"ERROR"`, "network lost", ": network lost"},
		{"no text", `{"status":"ERROR","error":"\n","response":"\u0007"}`, " \t", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := failureCause(json.RawMessage(tc.result), tc.stderr, env); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLastLine(t *testing.T) {
	full := strings.Repeat("a", stderrLineBytes)
	for _, tc := range []struct {
		name   string
		writes []string
		want   string
	}{
		{"nothing", nil, ""},
		{"last non-empty", []string{"first\nsecond\n \t\r\n\n"}, "second"},
		{"no line break", []string{"first\nsecond"}, "second"},
		{"pieces", []string{"fir", "st\nsec", "", "ond", "\n"}, "second"},
		{"blank unfinished line", []string{"first\n", "  "}, "first"},
		{"long line", []string{full + "b\n"}, full},
		{"long line in pieces", []string{full[1:], "bc", "d"}, full[1:] + "b"},
		{"after a long line", []string{full + "b", "c\nnext"}, "next"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var l lastLine
			for _, w := range tc.writes {
				if n, err := l.Write([]byte(w)); n != len(w) || err != nil {
					t.Fatalf("write got %d, %v; want %d, nil", n, err, len(w))
				}
			}
			if got := l.String(); got != tc.want {
				t.Fatalf("got %d bytes %.80q, want %d bytes %.80q", len(got), got, len(tc.want), tc.want)
			}
		})
	}
}
