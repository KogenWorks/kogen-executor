Feature: Decode Antigravity Shape question checkpoints strictly
  Scenario: Resume only a valid single checkpoint object
    When exec-antigravity-question-reject-unknown-fields: Shape resumes checkpoints with these changes to freshly saved bytes:
      | change      | data                           | session          | reason   | agy |
      | unchanged   |                                | original handle  | none     | yes |
      | whitespace  |                                | original handle  | none     | yes |
      | top-level   | "unexpected_field": "injected" | nil              | protocol | no  |
      | totals      | "unexpected_field": "injected" | nil              | protocol | no  |
      | trailing    | {}                             | nil              | protocol | no  |
      | trailing    | {                              | nil              | protocol | no  |
    Then exec-antigravity-question-reject-unknown-fields: each resume returns the listed session and error reason with the listed agy invocation status
