Feature: Redact proxy basic-auth passwords

  Scenario: Unquoted proxy credentials
    Then executor-redact-proxy-user-basic-auth: redacting each command gives the expected command:
      | input                                           | want                                                  |
      | curl -U user:pass https://example.com            | curl -U user:[redacted] https://example.com            |
      | curl --proxy-user user:pass https://example.com  | curl --proxy-user user:[redacted] https://example.com  |

  Scenario: Quoted proxy credentials with spaces
    Then executor-redact-proxy-user-basic-auth: redacting each command gives the expected command:
      | input                                                           | want                                                             |
      | curl --proxy-user "proxy user:proxy pass" https://example.com    | curl --proxy-user "proxy user:[redacted]" https://example.com    |
      | curl --proxy-user 'proxy user:proxy pass' https://example.com    | curl --proxy-user 'proxy user:[redacted]' https://example.com    |
      | curl -U "proxy user:proxy pass" https://example.com              | curl -U "proxy user:[redacted]" https://example.com              |
      | curl -U 'proxy user:proxy pass' https://example.com              | curl -U 'proxy user:[redacted]' https://example.com              |

  Scenario: Equals-form proxy credentials
    Then executor-redact-proxy-user-basic-auth: redacting each command gives the expected command:
      | input                                                           | want                                                            |
      | curl --proxy-user=user:pass https://example.com                  | curl --proxy-user=user:[redacted] https://example.com            |
      | curl --proxy-user="proxy user:proxy pass" https://example.com    | curl --proxy-user="proxy user:[redacted]" https://example.com    |
      | curl --proxy-user='proxy user:proxy pass' https://example.com    | curl --proxy-user='proxy user:[redacted]' https://example.com    |
      | curl -U=user:pass https://example.com                            | curl -U=user:[redacted] https://example.com                      |
      | curl -U="proxy user:proxy pass" https://example.com              | curl -U="proxy user:[redacted]" https://example.com              |
      | curl -U='proxy user:proxy pass' https://example.com              | curl -U='proxy user:[redacted]' https://example.com              |

  Scenario: Escaped quotes inside proxy credentials
    Then executor-redact-proxy-user-basic-auth: redacting each command gives the expected command:
      | input                                                                   | want                                                              |
      | curl -U "proxy \\"user:proxy \\"pass tail" https://example.com          | curl -U "proxy \\"user:[redacted]" https://example.com           |
      | curl -U 'proxy \\'user:proxy \\'pass tail' https://example.com          | curl -U 'proxy \\'user:[redacted]' https://example.com           |
      | curl --proxy-user "proxy user:proxy \\"pass tail" https://example.com  | curl --proxy-user "proxy user:[redacted]" https://example.com     |
      | curl --proxy-user 'proxy user:proxy \\'pass tail' https://example.com  | curl --proxy-user 'proxy user:[redacted]' https://example.com     |
      | curl --proxy-user="proxy \\"user:proxy \\"pass tail" https://example.com | curl --proxy-user="proxy \\"user:[redacted]" https://example.com |
      | curl --proxy-user='proxy \\'user:proxy \\'pass tail' https://example.com | curl --proxy-user='proxy \\'user:[redacted]' https://example.com |

  Scenario: Existing origin basic-auth redaction
    Then executor-redact-proxy-user-basic-auth: redacting each command gives the expected command:
      | input                                                           | want                                                            |
      | curl -u admin:secret; echo ok                                   | curl -u admin:[redacted]; echo ok                               |
      | curl -u 'my user:s3cr3tpass' https://example.com                  | curl -u 'my user:[redacted]' https://example.com                 |
      | curl --user "admin user:s3cr3tpass" https://example.com          | curl --user "admin user:[redacted]" https://example.com          |
      | curl --user=admin:fixtureTail h                                  | curl --user=admin:[redacted] h                                  |
