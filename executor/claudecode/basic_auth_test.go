package claudecode

import "testing"

func TestRedactBasicAuth(t *testing.T) {
	cases := []struct {
		name, input, want string
	}{
		{"ansi escaped colon in username", `curl -u $'user\:secret' h`, `curl -u $'user\:[redacted]' h`},
		{"ansi short space", `curl -u $'alice:before\'after' h`, `curl -u $'alice:[redacted]' h`},
		{"ansi short equals", `curl -u=$'alice:before\'after' h`, `curl -u=$'alice:[redacted]' h`},
		{"ansi short attached", `curl -u$'alice:before\'after' h`, `curl -u$'alice:[redacted]' h`},
		{"ansi long space", `curl --user $'alice:before\'after' h`, `curl --user $'alice:[redacted]' h`},
		{"ansi long equals", `curl --user=$'alice:before\'after' h`, `curl --user=$'alice:[redacted]' h`},
		{"attached unquoted", `curl -uadmin:supersecret123`, `curl -uadmin:[redacted]`},
		{"attached double quoted", `curl -u"admin:supersecret123"`, `curl -u"admin:[redacted]"`},
		{"attached single quoted", `curl -u'user:secret' https://example.com`, `curl -u'user:[redacted]' https://example.com`},
		{"attached unquoted with surrounding text", `curl -uuser:secret https://example.com`, `curl -uuser:[redacted] https://example.com`},
		{"attached empty username", `curl -u:secret h`, `curl -u:[redacted] h`},
		{"attached empty password", `curl -uuser: h`, `curl -uuser:[redacted] h`},
		{"bare short", `curl -u`, `curl -u`},
		{"prefixed short", `tool -url`, `tool -url`},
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
