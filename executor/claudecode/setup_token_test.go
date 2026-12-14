package claudecode

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/KogenAI/kogen-loop/sys"
)

// An interrupted sign-in is still the run failure, unavailable and with the retry command.
func TestSetupTokenInterruptedIsRunFailure(t *testing.T) {
	if _, ok := Supported(); !ok {
		t.Skip("unsupported platform")
	}
	home := t.TempDir()
	if err := os.MkdirAll(RuntimeDir(home), 0o700); err != nil {
		t.Fatal(err)
	}
	writeStandIn(t, RuntimePath(home), "#!/bin/sh\nexec sleep 30\n", 0o755)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	token, err := SetupToken(ctx, home, nil)
	if token != "" {
		t.Fatalf("token %q", token)
	}
	e, ok := sys.AsError(err)
	if !ok || e.Class+"/"+e.Reason != "executor/unavailable" ||
		!strings.HasPrefix(e.Detail, "Kogen's Claude Code `setup-token` failed: ") || !strings.HasSuffix(e.Detail, setupTokenRetry) {
		t.Fatalf("error is %v", err)
	}
}

func TestParseSetupToken(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"plain", "x\nYour OAuth token (valid for 1 year):\n\nsk-ant-abc_1\n\nStore this token securely.\n", "sk-ant-abc_1"},
		{"wrapped with escapes", " Your OAuth token (valid for 1 year):\r\n\n \x1b[1msk-ant-\x1b[22m\n \x1b]8;;http://x\x07TOKEN-1\x1b]8;;\x1b\\\n Store this token securely.\n", "sk-ant-TOKEN-1"},
		{"charset marker", "Sign in\nYour \x1b(BOAuth token:\n\nsk-ant-oat01-SECRET_TOKEN_VALUE\n", "sk-ant-oat01-SECRET_TOKEN_VALUE"},
		{"nf marker", "Sign in\nYour \x1b$(BOAuth token:\nsk-oat01-secret123\n", "sk-oat01-secret123"},
		{"nf token", "Sign in\nYour OAuth token:\nsk-oat01-\x1b /$~secret123\n", "sk-oat01-secret123"},
		{"wrapped with charset", "Your OAuth token:\n\n\x1b(Bsk-ant-\x1b(Boat01-\nSECRET_\x1b(BTOKEN_VALUE\x1b(B\n\nStore this token securely\n", "sk-ant-oat01-SECRET_TOKEN_VALUE"},
		{"short escapes", "Signed in.\nYour\x1b7 OAuth token\x1b8:\n\x1b7sk-ant-oat01-secret123\x1b8\nStore this token securely\n", "sk-ant-oat01-secret123"},
		{"short boundaries wrapped", "Yo\x1b[31mur\x1b0 OAuth\x1b]0;title\x07 token\x1b~:\n\x1b0sk-ant-\x1b1oat01-\nsec\x1b}ret123\x1b~\nStore this token securely\n", "sk-ant-oat01-secret123"},
		{"APC regression", "Your OAuth token (valid for 1 year):\n\nsk-ant-\x1b_apc=1\x1b\\oat01-SECRET12345\n", "sk-ant-oat01-SECRET12345"},
		{"DCS token", "Your OAuth token:\n\nsk-ant-\x1bPpayload=1\x1b\\oat01-SECRET12345\n", "sk-ant-oat01-SECRET12345"},
		{"no blank before the store line", "Your OAuth token:\ntok-1\nStore this token securely.\n", "tok-1"},
		{"no marker", "sk-ant-abc\n", ""},
		{"unparsable", "Your OAuth token:\n\nnot a token\n", ""},
		{"nothing after", "Your OAuth token:\n", ""},
	} {
		if got := parseSetupToken(c.in); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTokenScreenHoldsBackTheMarker(t *testing.T) {
	var out strings.Builder
	var mu sync.Mutex
	var captured limitedBuffer
	s := &tokenScreen{mu: &mu, out: &out, captured: &captured}
	for _, p := range []string{"prompt > Your OAuth ", "tok", "en (valid):\n\nSECRET\n"} {
		s.Write([]byte(p))
	}
	s.flush()
	if out.String() != "prompt > " {
		t.Fatalf("out is %q", out.String())
	}
	s = &tokenScreen{mu: &mu, out: &out, captured: &captured}
	out.Reset()
	s.Write([]byte("end Your OAuth"))
	s.flush()
	if out.String() != "end Your OAuth" {
		t.Fatalf("out is %q", out.String())
	}
}

func TestTokenScreenStyledMarker(t *testing.T) {
	for _, tc := range []struct{ name, prompt, suffix, wantToken string }{
		{"CSI", "Prompt\n", "\x1b[1mYour\x1b[0m OAuth token:\nsecret-1\n", "secret-1"},
		{"CSI and OSC", "Sign in:\n\x1b]8;;https://example.test\x07https://example.test\x1b]8;;\x1b\\\n", "\x1b[1mYo\x1b]8;;url\x1b\\ur OAuth\x1b]8;;\x07 to\x1b[0mken:\nsecret-1\n", "secret-1"},
		{"charset", "Sign in\n", "Your \x1b(BOAuth token:\n\nsk-ant-oat01-SECRET_TOKEN_VALUE\n\nStore this token securely\n", "sk-ant-oat01-SECRET_TOKEN_VALUE"},
		{"nf marker", "Sign in\n", "Your \x1b$(BOAuth token:\nsk-oat01-secret123\n", "sk-oat01-secret123"},
		{"short escapes", "Signed in.\n", "Your\x1b7 OAuth token\x1b8:\n\x1b7sk-ant-oat01-secret123\x1b8\nStore this token securely\n", "sk-ant-oat01-secret123"},
		{"short boundaries", "Sign in\nYour\x1b\x7f OAuth token:\n\x1b]0;Your OAuth token\x07Continue\n", "Yo\x1b[31mur\x1b0 OAuth\x1b]0;title\x07 token\x1b~:\n\x1b0sk-ant-\x1b1oat01-\nsec\x1b}ret123\x1b~\nStore this token securely\n", "sk-ant-oat01-secret123"},
		{"APC", "Sign in\n\x1b_Your OAuth token\x1b\\Continue\n", "Your \x1b_marker=1\x1b\\OAuth token:\n\nsk-ant-\x1b_token=1\x1b\\oat01-SECRET12345\n", "sk-ant-oat01-SECRET12345"},
		{"DCS", "Sign in\n\x1bPYour OAuth token\x1b\\Continue\n", "Your \x1bPmarker=1\x1b\\OAuth token:\n\nsk-ant-\x1bPtoken=1\x1b\\oat01-SECRET12345\n", "sk-ant-oat01-SECRET12345"},
		{"no marker", "Prompt\n", "\x1b]0;Your OAuth token\x07Continue: Your\x1b[1m OAuth tok", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stream := tc.prompt + tc.suffix
			for split := 0; split <= len(stream)+1; split++ {
				var out strings.Builder
				var mu sync.Mutex
				var captured limitedBuffer
				s := &tokenScreen{mu: &mu, out: &out, captured: &captured}
				if split <= len(stream) {
					s.Write([]byte(stream[:split]))
					s.Write([]byte(stream[split:]))
				} else {
					for i := range len(stream) {
						s.Write([]byte(stream[i : i+1]))
					}
				}
				if !strings.HasPrefix(out.String(), tc.prompt) {
					t.Fatalf("split %d: got output %q, want prompt %q before flush", split, out.String(), tc.prompt)
				}
				s.flush()
				if tc.wantToken == "" {
					if out.String() != stream {
						t.Fatalf("split %d: got %q, want %q", split, out.String(), stream)
					}
				} else if !strings.HasPrefix(tc.prompt+"\x1b[1m", out.String()) || !strings.HasPrefix(out.String(), tc.prompt) {
					t.Fatalf("split %d: got output %q, want prompt and at most leading style", split, out.String())
				}
				if got := captured.String(); got != stream {
					t.Fatalf("split %d: got capture %q, want %q", split, got, stream)
				}
				if got := parseSetupToken(captured.String()); got != tc.wantToken {
					t.Fatalf("split %d: got token %q, want %q", split, got, tc.wantToken)
				}
			}
		})
	}
	t.Run("unfinished nf prompt", func(t *testing.T) {
		var out strings.Builder
		var mu sync.Mutex
		var captured limitedBuffer
		s := &tokenScreen{mu: &mu, out: &out, captured: &captured}
		for _, tc := range []struct{ write, want string }{
			{"Sign in\n\x1b /", "Sign in\n"},
			{"$", "Sign in\n"},
			{"0\nYour \x1b /$0OAuth token:\nsk-oat01-secret123\n", "Sign in\n\x1b /$0\n"},
		} {
			s.Write([]byte(tc.write))
			if got := out.String(); got != tc.want {
				t.Fatalf("got output %q, want %q", got, tc.want)
			}
		}
		s.flush()
		if got := out.String(); got != "Sign in\n\x1b /$0\n" {
			t.Fatalf("got output %q, want %q", got, "Sign in\n\x1b /$0\n")
		}
		if got := parseSetupToken(captured.String()); got != "sk-oat01-secret123" {
			t.Fatalf("got token %q, want %q", got, "sk-oat01-secret123")
		}
	})
}
