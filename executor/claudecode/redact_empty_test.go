package claudecode

import (
	"strings"
	"testing"
)

func TestRedactWriterEmptySecret(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	w := newRedactWriter(&out, "", "[x]")
	for _, chunk := range []string{"hello ", "wörld"} {
		n, err := w.Write([]byte(chunk))
		if n != len(chunk) || err != nil {
			t.Fatalf("Write(%q) = %d, %v; want %d, nil", chunk, n, err, len(chunk))
		}
	}
	if got := out.String(); got != "hello wörld" {
		t.Fatalf("before Flush got %q, want %q", got, "hello wörld")
	}
	if err := w.Flush(); err != nil {
		t.Fatalf("Flush got %v, want nil", err)
	}
	if got := out.String(); got != "hello wörld" {
		t.Fatalf("after Flush got %q, want %q", got, "hello wörld")
	}
}
