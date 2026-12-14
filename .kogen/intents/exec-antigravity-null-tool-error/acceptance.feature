Feature: Preserve Antigravity Read evidence with no tool error

  Scenario: Omitted error emits Read evidence
    Given exec-antigravity-null-tool-error: the Antigravity event stream is:
      """
      {"event":"step_update","step_update":{"step_type":"tool","state":"DONE","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"formatter.js"},"output":"1 lines, 61 bytes"}}}
      {"event":"result","result":{"status":"SUCCESS"}}
      """
    Then exec-antigravity-null-tool-error: finalResult emits exactly these sink events:
      """
      [{"event":"executor_tool","executor":"antigravity","name":"Read","arguments":{"file_path":"formatter.js"},"denied":false,"result_error":false}]
      """

  Scenario: Null error emits Read evidence
    Given exec-antigravity-null-tool-error: the Antigravity event stream is:
      """
      {"event":"step_update","step_update":{"step_type":"tool","state":"DONE","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"formatter.js"},"output":"1 lines, 61 bytes","error":null}}}
      {"event":"result","result":{"status":"SUCCESS"}}
      """
    Then exec-antigravity-null-tool-error: finalResult emits exactly these sink events:
      """
      [{"event":"executor_tool","executor":"antigravity","name":"Read","arguments":{"file_path":"formatter.js"},"denied":false,"result_error":false}]
      """

  Scenario: Non-null errors suppress Read evidence
    Given exec-antigravity-null-tool-error: the Antigravity event stream is:
      """
      {"event":"step_update","step_update":{"step_type":"tool","state":"DONE","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"formatter.js"},"error":"1 lines, 61 bytes"}}}
      {"event":"step_update","step_update":{"step_type":"tool","state":"DONE","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"formatter.js"},"error":{}}}}
      {"event":"step_update","step_update":{"step_type":"tool","state":"DONE","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"formatter.js"},"error":false}}}
      {"event":"step_update","step_update":{"step_type":"tool","state":"DONE","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"formatter.js"},"error":0}}}
      {"event":"step_update","step_update":{"step_type":"tool","state":"DONE","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"formatter.js"},"error":[]}}}
      {"event":"step_update","step_update":{"step_type":"tool","state":"DONE","tool_name":"read_file","tool_info":{"name":"read_file","parameters":{"Path":"formatter.js"},"error":""}}}
      {"event":"result","result":{"status":"SUCCESS"}}
      """
    Then exec-antigravity-null-tool-error: finalResult emits exactly these sink events:
      """
      []
      """
