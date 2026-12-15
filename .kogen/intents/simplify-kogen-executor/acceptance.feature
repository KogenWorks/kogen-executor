Feature: Simplify Antigravity without changing supported use
  Scenario: Role selection
    Given simplify-kogen-executor: the Antigravity package sources
    Then simplify-kogen-executor: only the role selects the mode and instructions
      | removed | NewReadOnly | readOnly |
      | RoleShape | plan | Do not edit |
      | otherwise | accept-edits | Use built-in file editing tools |

  Scenario: Checkpoint validation
    Given simplify-kogen-executor: the Antigravity package sources
    Then simplify-kogen-executor: checkpoint checks retain presence without repeating submission validation
      | required | Conversation | Totals | |
      | submission only | leading dash | whitespace and controls | negative usage |
