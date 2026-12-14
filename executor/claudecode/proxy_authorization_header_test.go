package claudecode

import "testing"

func TestProxyAuthorizationHeaderRedaction(t *testing.T) {
	cases := []struct{ name, input, want string }{
		{"bearer", "Proxy-Authorization: Bearer secret123", "Proxy-Authorization: Bearer [redacted]"},
		{"basic", "Proxy-Authorization: Basic secret123", "Proxy-Authorization: Basic [redacted]"},
		{"token", "Proxy-Authorization: Token secret123", "Proxy-Authorization: Token [redacted]"},
		{"mixed case", "pRoXy-aUtHoRiZaTiOn: Bearer secret123", "pRoXy-aUtHoRiZaTiOn: Bearer [redacted]"},
		{"no scheme", "Proxy-Authorization: secret123", "Proxy-Authorization: [redacted]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactSecrets(tc.input, nil); got != tc.want {
				t.Errorf("got %q want %q", got, tc.want)
			}
		})
	}
}
