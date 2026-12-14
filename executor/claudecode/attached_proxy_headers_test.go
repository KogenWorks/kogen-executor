package claudecode

import "testing"

func TestRedactAttachedAndProxyHeaders(t *testing.T) {
	cases := []struct{ name, input, want string }{
		{"attached double sensitive", `curl -H"X-Custom-Auth: secret val"`, `curl -H"X-Custom-Auth: [redacted]"`},
		{"attached double public", `curl -H"Accept: application/json"`, `curl -H"Accept: application/json"`},
		{"attached single sensitive", `curl -H'X-Custom-Auth: secret val' https://example.com`, `curl -H'X-Custom-Auth: [redacted]' https://example.com`},
		{"attached single public", `curl -H'Accept: application/json'`, `curl -H'Accept: application/json'`},
		{"proxy space double sensitive", `curl --proxy-header "X-Custom-Auth: secret val"`, `curl --proxy-header "X-Custom-Auth: [redacted]"`},
		{"proxy space single sensitive", `curl --proxy-header 'X-Custom-Auth: secret val'`, `curl --proxy-header 'X-Custom-Auth: [redacted]'`},
		{"proxy space double public", `curl --proxy-header "Accept: application/json"`, `curl --proxy-header "Accept: application/json"`},
		{"proxy space single public", `curl --proxy-header 'Accept: application/json'`, `curl --proxy-header 'Accept: application/json'`},
		{"proxy equals double sensitive", `curl --proxy-header="X-Custom-Auth: secret val"`, `curl --proxy-header="X-Custom-Auth: [redacted]"`},
		{"proxy equals single sensitive", `curl --proxy-header='X-Custom-Auth: secret val'`, `curl --proxy-header='X-Custom-Auth: [redacted]'`},
		{"proxy equals double public", `curl --proxy-header="Accept: application/json"`, `curl --proxy-header="Accept: application/json"`},
		{"proxy equals single public", `curl --proxy-header='Accept: application/json'`, `curl --proxy-header='Accept: application/json'`},
		{"whitespace and surrounding text", "curl -H\"X-Custom-Auth: \t secret val\" https://example.com", "curl -H\"X-Custom-Auth: \t [redacted]\" https://example.com"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactSecrets(tc.input, nil); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
