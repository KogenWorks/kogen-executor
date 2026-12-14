Feature: Preserve arguments after single-quoted proxy credentials
  This feature covers the reported Go call `redactSecrets("curl -U 'user:pass\\' https://example.com -d 'hello'", nil)`.
  It returned `"curl -U 'user:[redacted]'hello'"`, swallowing `" https://example.com -d '"`.
  The correct result is `"curl -U 'user:[redacted]' https://example.com -d 'hello'"`.
  The long forms `redactSecrets("curl --proxy-user 'user:pass\\' https://example.com -d 'hello'", nil)`
  and `redactSecrets("curl --proxy-user='user:pass\\' https://example.com -d 'hello'", nil)`
  must also preserve `" https://example.com -d 'hello'"`.
  Double-quoted credentials such as `curl -U "user:pa\"ss"` still redact.

  Scenario: Redact only the proxy password
    Then exec-proxy-auth-single-quote: the proxy commands redact to the expected text:
      | input                                                         | want                                                           |
      | curl -U 'user:pass\\' https://example.com -d 'hello'           | curl -U 'user:[redacted]' https://example.com -d 'hello'        |
      | curl --proxy-user 'user:pass\\' https://example.com -d 'hello' | curl --proxy-user 'user:[redacted]' https://example.com -d 'hello' |
      | curl --proxy-user='user:pass\\' https://example.com -d 'hello' | curl --proxy-user='user:[redacted]' https://example.com -d 'hello' |
      | curl -U "user:pa\\"ss"                                         | curl -U "user:[redacted]"                                      |
      | curl -U user:pass https://example.com                          | curl -U user:[redacted] https://example.com                    |
