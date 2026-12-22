Feature: Declare image reading for the Claude Code executor
  This feature uses the public API of the Claude Code executor with a scripted
  agent tool in place of the real one. No scenario calls a model.

  Scenario: The descriptor declares images for every role
    When agent-tool-declares-image-reading: the descriptor of the Claude Code executor is read
    Then agent-tool-declares-image-reading: Images is true in its Capabilities
    And agent-tool-declares-image-reading: Images is true through For in each of the roles shape, build and review

  Scenario: The limitations say how images are opened
    When agent-tool-declares-image-reading: the descriptor of the Claude Code executor is read
    Then agent-tool-declares-image-reading: the limitations of the roles are exactly
      """
      {
        "shape": [
          "no exact persistent resume: same-session continuation only within a running role invocation",
          "images are opened by the agent tool's own Read, not as Kogen-custodied typed images",
          "no Kogen scratch probe",
          "no native working-window replay",
          "no Shape workers",
          "research by Claude tools is harness-observed only, not a Kogen documentation record"
        ],
        "build": [
          "no exact persistent resume: same-session continuation only within a running role invocation",
          "images are opened by the agent tool's own Read, not as Kogen-custodied typed images",
          "no Kogen scratch probe",
          "no native working-window replay"
        ],
        "review": [
          "no exact persistent resume: same-session continuation only within a running role invocation",
          "images are opened by the agent tool's own Read, not as Kogen-custodied typed images",
          "no Kogen scratch probe",
          "no native working-window replay"
        ]
      }
      """

  Scenario: Every role is told that its Read shows images
    When agent-tool-declares-image-reading: the scripted agent tool receives the first round of the roles shape, build and review
    Then agent-tool-declares-image-reading: for each role the prompt on its standard input contains
      """
      Your Read tool shows you a PNG, JPEG, GIF or WebP file as an image. Where the task says that file reading is text-only, or names view_image, it means Kogen's native tools: open the picture with Read instead. Open a picture before you say what it shows, and open two pictures one directly after the other before you say that they match. A large picture may reach you scaled down.
      """
    And agent-tool-declares-image-reading: for each role the value of --append-system-prompt contains
      """
      Your Read tool shows you a PNG, JPEG, GIF or WebP file as an image. Where the task says that file reading is text-only, or names view_image, it means Kogen's native tools: open the picture with Read instead. Open a picture before you say what it shows, and open two pictures one directly after the other before you say that they match. A large picture may reach you scaled down.
      """

  Scenario: The event of a completed call counts the images of its result
    When agent-tool-declares-image-reading: the scripted agent tool reports these Read calls and results
      | path      | result                                                                                                                                                                                                     |
      | a.png     | [{"type":"image","source":{"type":"base64","media_type":"image/png","data":"QUJD"}}]                                                                                                                       |
      | pages.pdf | [{"type":"image","source":{"type":"base64","media_type":"image/png","data":"QUJD"}},{"type":"text","text":"two pages"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"QUJD"}}] |
      | notes.txt | "plain text"                                                                                                                                                                                               |
    Then agent-tool-declares-image-reading: the executor_tool events state
      | path      | result_images | result_error |
      | a.png     | 1             | false        |
      | pages.pdf | 2             | false        |
      | notes.txt | no such field | false        |
    And agent-tool-declares-image-reading: no event contains "QUJD"
    And agent-tool-declares-image-reading: apart from result_images each of these events has exactly the fields
      """
      ["event", "round", "name", "tool_use_id", "denied", "arguments", "result_bytes", "result_error", "result_items", "elapsed_ms"]
      """

  Scenario: The live image test has a case for this executor behind the present switch
    When agent-tool-declares-image-reading: the live tests run without KOGEN_LIVE_EXECUTORS
    Then agent-tool-declares-image-reading: they pass and list "TestLiveImages/claude-code" as skipped
