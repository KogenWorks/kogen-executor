package claudecode

import "testing"

func TestRedactUnquotedAttachedHeaders(t *testing.T) {
	cases := []struct{ name, input, want string }{
		{"escaped authorization", `curl -HAuthorization:Bearer\ topsecret123456 https://example.com`, `curl -HAuthorization:[redacted] https://example.com`},
		{"authorization", `curl -HAuthorization:topsecret123456 https://example.com`, `curl -HAuthorization:[redacted] https://example.com`},
		{"token", `curl -HToken:topsecret123456 https://example.com`, `curl -HToken:[redacted] https://example.com`},
		{"secret", `curl -HSecret:topsecret123456 https://example.com`, `curl -HSecret:[redacted] https://example.com`},
		{"lowercase flag unchanged", `curl -hX-Auth:abc https://example.com`, `curl -hX-Auth:abc https://example.com`},
		{"accept", `curl -HAccept:application/json https://example.com`, `curl -HAccept:application/json https://example.com`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactSecrets(tc.input, nil); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
