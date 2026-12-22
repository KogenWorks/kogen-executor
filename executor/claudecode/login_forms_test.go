package claudecode

import "testing"

func TestRedactEveryLoginForm(t *testing.T) {
	cases := []struct{ name, input, want string }{
		{"quoted short", `curl '-uuser:two words'`, `curl '-uuser:[redacted]'`},
		{"quoted long equals", `curl "--user=user:two words"`, `curl "--user=user:[redacted]"`},
		{"quoted proxy short", `curl '-Uuser:two words'`, `curl '-Uuser:[redacted]'`},
		{"quoted proxy short escaped quote", `curl "-Uuser:pa\"ss word" tail`, `curl "-Uuser:[redacted]" tail`},
		{"quoted proxy long equals", `curl "--proxy-user=user:two words"`, `curl "--proxy-user=user:[redacted]"`},
		{"quoted proxy long", `curl '--proxy-useruser:two words'`, `curl '--proxy-useruser:[redacted]'`},
		{"quoted short escaped quote", `curl "-uuser:pa\"ss word" tail`, `curl "-uuser:[redacted]" tail`},
		{"quoted proxy long escaped quote", `curl "--proxy-useruser:pa\"ss word" tail`, `curl "--proxy-useruser:[redacted]" tail`},
		{"quoted short equals", `curl '-u=user:two words' tail`, `curl '-u=user:[redacted]' tail`},
		{"quoted proxy short equals", `curl "-U=user:two words" tail`, `curl "-U=user:[redacted]" tail`},
		{"quoted short space", `curl '-u user:two words' tail`, `curl '-u user:[redacted]' tail`},
		{"quoted proxy short space", `curl "-U user:pa\"ss word" tail`, `curl "-U user:[redacted]" tail`},
		{"quoted user agent", `curl '--user-agent=client:version' --verbose`, `curl '--user-agent=client:version' --verbose`},
		{"unquoted user agent", `curl --user-agent='client:version' --verbose`, `curl --user-agent='client:version' --verbose`},
		{"glued proxy", `curl --proxy-useruser:s3cr3t`, `curl --proxy-useruser:[redacted]`},
		{"glued proxy single quoted", `curl --proxy-user'user:two words'`, `curl --proxy-user'user:[redacted]'`},
		{"glued proxy double quoted", `curl --proxy-user"user:pa\"ss word" tail`, `curl --proxy-user"user:[redacted]" tail`},
		{"proxy space", `curl --proxy-user user:pass tail`, `curl --proxy-user user:[redacted] tail`},
		{"proxy equals", `curl --proxy-user=user:pass tail`, `curl --proxy-user=user:[redacted] tail`},
		{"user equals", `curl --user=user:pass`, `curl --user=user:[redacted]`},
		{"header escaped authorization", `curl --header=Authorization:Bearer\ topsecret123 https://example.com`, `curl --header=Authorization:[redacted] https://example.com`},
		{"proxy header escaped authorization", `curl --proxy-header=Authorization:Bearer\ topsecret123 https://example.com`, `curl --proxy-header=Authorization:[redacted] https://example.com`},
		{"header escaped password", `curl --header=Password:two\ secret\ words https://example.com`, `curl --header=Password:[redacted] https://example.com`},
		{"upper case header flag", `curl --HEADER=Password:two\ words`, `curl --HEADER=Password:[redacted]`},
		{"header escaped public", `curl --header=User-Agent:my\ agent https://example.com`, `curl --header=User-Agent:my\ agent https://example.com`},
		{"proxy header escaped public", `curl --proxy-header=User-Agent:my\ agent https://example.com`, `curl --proxy-header=User-Agent:my\ agent https://example.com`},
		{"attached header escaped public", `curl -HUser-Agent:my\ agent https://example.com`, `curl -HUser-Agent:my\ agent https://example.com`},
		{"header public", `curl --header=Accept:application/json`, `curl --header=Accept:application/json`},
		{"header unescaped space", `curl --header=Authorization:Bearer topsecret123`, `curl --header=Authorization:Bearer [redacted]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := redactSecrets(tc.input, nil); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
