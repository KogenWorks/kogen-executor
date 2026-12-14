package claudecode

import (
	"strings"
	"testing"
)

func TestReproRedactMarkTailCorruptsNextWrite(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, secret, mark string
		chunks             []string
		want               string
	}{
		{"mark tail", "]x", "[redacted]", []string{"]x", "x"}, "[redacted]x"},
		{"mark contains secret", "ab", "abab", []string{"ab", "ab!"}, "abababab!"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			w := newRedactWriter(&out, tc.secret, tc.mark)
			for _, chunk := range tc.chunks {
				if n, err := w.Write([]byte(chunk)); n != len(chunk) || err != nil {
					t.Fatalf("Write(%q) = %d, %v; want %d, nil", chunk, n, err, len(chunk))
				}
			}
			if err := w.Flush(); err != nil {
				t.Fatalf("Flush got %v, want nil", err)
			}
			if got := out.String(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRedactWriterAcrossChunksByteByByte(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	w := newRedactWriter(&out, "aba", "[redacted]")
	for _, chunk := range []string{"a", "b", "a", "b", "a", "a", "b"} {
		if n, err := w.Write([]byte(chunk)); n != len(chunk) || err != nil {
			t.Fatalf("Write(%q) = %d, %v; want %d, nil", chunk, n, err, len(chunk))
		}
	}
	if err := w.Flush(); err != nil {
		t.Fatalf("Flush got %v, want nil", err)
	}
	if got := out.String(); got != "[redacted]baab" {
		t.Fatalf("got %q, want %q", got, "[redacted]baab")
	}
}
