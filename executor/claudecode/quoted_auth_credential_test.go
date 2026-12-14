package claudecode

import "testing"

func TestQuotedAuthorizationCredential(t *testing.T) {
	cases := []struct {
		name, input, want string
	}{
		{"bearer double quoted", `Authorization: Bearer "my secret token"`, `Authorization: Bearer [redacted]`},
		{"token double quoted", `Authorization: Token "my secret token"`, `Authorization: Token [redacted]`},
		{"bearer single quoted", `Authorization: Bearer 'my secret token'`, `Authorization: Bearer [redacted]`},
		{"token single quoted", `Authorization: Token 'my secret token'`, `Authorization: Token [redacted]`},
		{"bearer double single word", `Authorization: Bearer "single-word-token"`, `Authorization: Bearer [redacted]`},
		{"token double single word", `Authorization: Token "single-word-token"`, `Authorization: Token [redacted]`},
		{"bearer single single word", `Authorization: Bearer 'single-word-token'`, `Authorization: Bearer [redacted]`},
		{"token single single word", `Authorization: Token 'single-word-token'`, `Authorization: Token [redacted]`},
		{"bearer double escaped quote", `Authorization: Bearer "my \"secret\" token" trailing`, `Authorization: Bearer [redacted] trailing`},
		{"token double escaped quote", `Authorization: Token "my \"secret\" token"`, `Authorization: Token [redacted]`},
		{"bearer single escaped quote", `Authorization: Bearer 'it\'s a secret'`, `Authorization: Bearer [redacted]`},
		{"token single escaped quote", `Authorization: Token 'it\'s a secret'; echo ok`, `Authorization: Token [redacted]; echo ok`},
		{"scheme with apostrophe", `Authorization: a'b "my secret token" trailing`, `Authorization: a'b [redacted] trailing`},
		{"other scheme double quoted", `Authorization: SCRAM-SHA-256 "my secret token" trailing`, `Authorization: SCRAM-SHA-256 [redacted] trailing`},
		{"other scheme single quoted", `Authorization: SCRAM-SHA-256 'my secret token' trailing`, `Authorization: SCRAM-SHA-256 [redacted] trailing`},
		{"other scheme unquoted", `Authorization: SCRAM-SHA-256 my-token trailing`, `Authorization: SCRAM-SHA-256 [redacted] trailing`},
		{"trailing text", `Authorization: Bearer 'a b' next: Token 'c d' end`, `Authorization: Bearer [redacted] next: Token 'c d' end`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactSecrets(tc.input, nil); got != tc.want {
				t.Errorf("got %q want %q", got, tc.want)
			}
		})
	}
}
