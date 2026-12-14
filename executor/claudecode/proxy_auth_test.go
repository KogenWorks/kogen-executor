package claudecode

import "testing"

func TestProxyBasicAuthRedaction(t *testing.T) {
	cases := []struct{ name, input, want string }{
		{"ansi escaped colon in username", `curl -U $'user\:secret' h`, `curl -U $'user\:[redacted]' h`},
		{"ansi short space", `curl -U $'proxy:before\'after' h`, `curl -U $'proxy:[redacted]' h`},
		{"ansi short equals", `curl -U=$'proxy:before\'after' h`, `curl -U=$'proxy:[redacted]' h`},
		{"ansi short attached", `curl -U$'proxy:before\'after' h`, `curl -U$'proxy:[redacted]' h`},
		{"ansi long space", `curl --proxy-user $'proxy:before\'after' h`, `curl --proxy-user $'proxy:[redacted]' h`},
		{"ansi long equals", `curl --proxy-user=$'proxy:before\'after' h`, `curl --proxy-user=$'proxy:[redacted]' h`},
		{"attached unquoted", `curl -Uproxy:proxysecret456`, `curl -Uproxy:[redacted]`},
		{"attached single quoted", `curl -U'proxy:proxysecret456'`, `curl -U'proxy:[redacted]'`},
		{"attached double quoted", `curl -U"user:secret" https://example.com`, `curl -U"user:[redacted]" https://example.com`},
		{"attached empty username", `curl -U:secret h`, `curl -U:[redacted] h`},
		{"attached empty password", `curl -Uuser: h`, `curl -Uuser:[redacted] h`},
		{"bare short", `curl -U`, `curl -U`},
		{"prefixed short", `tool -UTF8`, `tool -UTF8`},
		{"empty username", `curl -U :secret h`, `curl -U :[redacted] h`},
		{"empty password", `curl -U user: h`, `curl -U user:[redacted] h`},
		{"empty quoted username", `curl --proxy-user=":secret" h`, `curl --proxy-user=":[redacted]" h`},
		{"escaped colon", `curl -U "user\:secret" h`, `curl -U "user\:[redacted]" h`},
		{"short", `curl -U user:pass https://example.com`, `curl -U user:[redacted] https://example.com`},
		{"long", `curl --proxy-user user:pass https://example.com`, `curl --proxy-user user:[redacted] https://example.com`},
		{"regression", `curl --proxy-user "proxy user:proxy pass" https://example.com`, `curl --proxy-user "proxy user:[redacted]" https://example.com`},
		{"single", `curl -U 'proxy user:proxy pass' https://example.com`, `curl -U 'proxy user:[redacted]' https://example.com`},
		{"long equals", `curl --proxy-user=user:pass https://example.com`, `curl --proxy-user=user:[redacted] https://example.com`},
		{"short equals", `curl -U=user:pass https://example.com`, `curl -U=user:[redacted] https://example.com`},
		{"long equals single", `curl --proxy-user='proxy user:proxy pass' https://example.com`, `curl --proxy-user='proxy user:[redacted]' https://example.com`},
		{"short equals double", `curl -U="proxy user:proxy pass" https://example.com`, `curl -U="proxy user:[redacted]" https://example.com`},
		{"escaped double", `curl -U "proxy \"user:proxy \"pass tail" https://example.com`, `curl -U "proxy \"user:[redacted]" https://example.com`},
		{"single trailing backslash short", `curl -U 'user:pass\' https://example.com -d 'hello'`, `curl -U 'user:[redacted]' https://example.com -d 'hello'`},
		{"single trailing backslash long", `curl --proxy-user 'user:pass\' https://example.com -d 'hello'`, `curl --proxy-user 'user:[redacted]' https://example.com -d 'hello'`},
		{"single trailing backslash long equals", `curl --proxy-user='user:pass\' https://example.com -d 'hello'`, `curl --proxy-user='user:[redacted]' https://example.com -d 'hello'`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactSecrets(tc.input, nil); got != tc.want {
				t.Errorf("got %q want %q", got, tc.want)
			}
		})
	}
}
