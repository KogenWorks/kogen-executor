package claudecode

import "testing"

func TestRedactBasicAuth(t *testing.T) {
	cases := []struct {
		name, input, want string
	}{
		{"short unquoted", `-u :secret`, `-u :[redacted]`},
		{"long unquoted", `--user :secret`, `--user :[redacted]`},
		{"equals unquoted", `--user=:secret`, `--user=:[redacted]`},
		{"short double quoted", `-u ":secret"`, `-u ":[redacted]"`},
		{"long double quoted", `--user ":secret"`, `--user ":[redacted]"`},
		{"short single quoted", `-u ':secret'`, `-u ':[redacted]'`},
		{"long single quoted", `--user ':secret'`, `--user ':[redacted]'`},
		{"username", `-u user:secret`, `-u user:[redacted]`},
		{"username with spaces", `--user "alice smith:secret"`, `--user "alice smith:[redacted]"`},
		{"single quoted username", `--user 'bob:secret'`, `--user 'bob:[redacted]'`},
		{"short escaped quote", `curl -u "user\"name:secret123" https://example.com`, `curl -u "user\"name:[redacted]" https://example.com`},
		{"long escaped quote", `curl --user "user\"name:secret123" https://example.com`, `curl --user "user\"name:[redacted]" https://example.com`},
		{"equals escaped quote", `curl --user="user\"name:secret123" https://example.com`, `curl --user="user\"name:[redacted]" https://example.com`},
		{"short escaped backslash", `curl -u "user\\name:secret123" https://example.com -d 'hello'`, `curl -u "user\\name:[redacted]" https://example.com -d 'hello'`},
		{"long escaped backslash", `curl --user "user\\name:secret123" https://example.com`, `curl --user "user\\name:[redacted]" https://example.com`},
		{"equals escaped backslash", `curl --user="user\\name:secret123" https://example.com`, `curl --user="user\\name:[redacted]" https://example.com`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactSecrets(tc.input, nil); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
