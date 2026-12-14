Feature: Redact Basic Auth with empty usernames
  Scenario: Redact empty usernames and preserve existing Basic Auth forms
    Then executor-redact-empty-user-basic-auth: redacting each input gives the expected output:
      | input                       | want                            |
      | -u :secret                  | -u :[redacted]                  |
      | --user :secret              | --user :[redacted]              |
      | --user=:secret              | --user=:[redacted]              |
      | -u ":secret"                | -u ":[redacted]"                |
      | --user ":secret"            | --user ":[redacted]"            |
      | -u ':secret'                | -u ':[redacted]'                |
      | --user ':secret'            | --user ':[redacted]'            |
      | -u :mysecret                | -u :[redacted]                  |
      | --user :mysecret            | --user :[redacted]              |
      | --user ":mysecret"          | --user ":[redacted]"            |
      | --user ':mysecret'          | --user ':[redacted]'            |
      | -u user:secret              | -u user:[redacted]              |
      | --user "alice smith:secret" | --user "alice smith:[redacted]" |
      | --user 'bob:secret'         | --user 'bob:[redacted]'         |
