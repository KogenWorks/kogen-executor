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
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactSecrets(tc.input, nil); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
