Feature: Enforce the pretool path policy on both paths
  The policy protects protected.yaml in an isolated checkout. Its .git directory
  is inside the checkout, and outside is a sibling directory.

  Scenario: Deny a protected notebook alongside an allowed file
    When exec-hook-check-notebook-path-with-file-path: RunHook receives this pretool payload under the notebook policy:
      """
      {"tool_name":"NotebookEdit","tool_input":{"file_path":"safe.go","notebook_path":"protected.yaml"}}
      """
    Then exec-hook-check-notebook-path-with-file-path: RunHook denies the call and logs the resolved path "protected.yaml" with denial reason "this is a protected path (protected.yaml)"

  Scenario: Deny an out-of-checkout notebook alongside an allowed file
    When exec-hook-check-notebook-path-with-file-path: RunHook receives this pretool payload under the notebook policy:
      """
      {"tool_name":"NotebookEdit","tool_input":{"file_path":"safe.go","notebook_path":"../outside/notebook.ipynb"}}
      """
    Then exec-hook-check-notebook-path-with-file-path: RunHook denies the call and logs the resolved path "../outside/notebook.ipynb" with denial reason "the path is outside the checkout"

  Scenario: Deny a notebook under .git alongside an allowed file
    When exec-hook-check-notebook-path-with-file-path: RunHook receives this pretool payload under the notebook policy:
      """
      {"tool_name":"NotebookEdit","tool_input":{"file_path":"safe.go","notebook_path":".git/notebook.ipynb"}}
      """
    Then exec-hook-check-notebook-path-with-file-path: RunHook denies the call and logs the resolved path ".git/notebook.ipynb" with denial reason "paths under .git are not editable"

  Scenario: Deny a protected file alongside an allowed notebook
    When exec-hook-check-notebook-path-with-file-path: RunHook receives this pretool payload under the notebook policy:
      """
      {"tool_name":"NotebookEdit","tool_input":{"file_path":"protected.yaml","notebook_path":"safe.ipynb"}}
      """
    Then exec-hook-check-notebook-path-with-file-path: RunHook denies the call and logs the resolved path "protected.yaml" with denial reason "this is a protected path (protected.yaml)"

  Scenario: Allow two permitted checkout paths
    When exec-hook-check-notebook-path-with-file-path: RunHook receives this pretool payload under the notebook policy:
      """
      {"tool_name":"NotebookEdit","tool_input":{"file_path":"safe.go","notebook_path":"safe.ipynb"}}
      """
    Then exec-hook-check-notebook-path-with-file-path: RunHook allows the call and logs an allow sentinel
