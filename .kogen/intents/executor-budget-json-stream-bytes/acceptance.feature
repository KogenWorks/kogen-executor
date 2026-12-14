Feature: Name response deadline expiry from JSON stream bytes
  This feature classifies a provider/unavailable ChatGPT response wait expiry at BuildReviewBudget. Each record is the final attempt: last["end_reason"] == "budget". The returned ProviderFailure retains the original value and type of last["stream_bytes"], the end reason and existing diagnostics.
  The reported baseline for the positive 21358 record was:
    GOT: provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached with no stream bytes received)
  The Unmarshal rows use encoding/json.Unmarshal; the zero rows in Unmarshal and UseNumber exercise float64(0) and json.Number("0"), respectively.

  Scenario: Classify budget failures from decoded and native attempt records
    Given executor-budget-json-stream-bytes: the unchanged budget failure fields are
      """json
      {"Exit":4,"ProviderFailure":{"existing":"kept","response_cause":"response_budget_expired","headers_ms":null,"first_byte_ms":null,"last_byte_ms":null,"last_progress_ms":null,"ttft_ms":null}}
      """
    Then executor-budget-json-stream-bytes: budget failures report these messages and preserve the recorded diagnostics
      | encoding  | record                                         | type        | message                                                                                                                                |
      | Unmarshal | {"end_reason":"budget","stream_bytes":21358}   | float64     | provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached while still receiving stream bytes) |
      | UseNumber | {"end_reason":"budget","stream_bytes":21358}   | json.Number | provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached while still receiving stream bytes) |
      | Unmarshal | {"end_reason":"budget","stream_bytes":0.5}     | float64     | provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached while still receiving stream bytes) |
      | UseNumber | {"end_reason":"budget","stream_bytes":0.5}     | json.Number | provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached while still receiving stream bytes) |
      | Unmarshal | {"end_reason":"budget","stream_bytes":0}       | float64     | provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached with no stream bytes received)     |
      | UseNumber | {"end_reason":"budget","stream_bytes":0}       | json.Number | provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached with no stream bytes received)     |
      | Unmarshal | {"end_reason":"budget","stream_bytes":-1}      | float64     | provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached with no stream bytes received)     |
      | UseNumber | {"end_reason":"budget","stream_bytes":-1}      | json.Number | provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached with no stream bytes received)     |
      | Unmarshal | {"end_reason":"budget","stream_bytes":null}    | <nil>       | provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached with no stream bytes received)     |
      | Unmarshal | {"end_reason":"budget","stream_bytes":"21358"} | string      | provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached with no stream bytes received)     |
      | int       | {"end_reason":"budget","stream_bytes":21358}   | int         | provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached while still receiving stream bytes) |
      | int       | {"end_reason":"budget","stream_bytes":0}       | int         | provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached with no stream bytes received)     |
      | int64     | {"end_reason":"budget","stream_bytes":21358}   | int64       | provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached while still receiving stream bytes) |
      | int64     | {"end_reason":"budget","stream_bytes":0}       | int64       | provider/unavailable: ChatGPT response wait exceeded 10 minutes (absolute response deadline reached with no stream bytes received)     |
