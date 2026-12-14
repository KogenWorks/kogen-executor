package claudecode

import (
	"strings"
	"sync"
	"testing"
)

func TestSetupTokenControlStringEmbeddedEscapes(t *testing.T) {
	stream := "Prompt\nYour \x1bPpayload\x1b\x1b\\OAuth token:\n\nsk-ant-\x1b_payload\x1b\x1b\\oat01-SECRET12345\n"
	var out strings.Builder
	var mu sync.Mutex
	var captured limitedBuffer
	screen := &tokenScreen{mu: &mu, out: &out, captured: &captured}
	for i := range len(stream) {
		screen.Write([]byte(stream[i : i+1]))
	}
	screen.flush()
	if got := out.String(); got != "Prompt\n" {
		t.Fatalf("got output %q, want %q", got, "Prompt\n")
	}
	if got := parseSetupToken(captured.String()); got != "sk-ant-oat01-SECRET12345" {
		t.Fatalf("got token %q, want %q", got, "sk-ant-oat01-SECRET12345")
	}
}
