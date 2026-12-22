Feature: State image reading to the Antigravity agent
  This feature runs one first round per role through the public API of the
  Antigravity executor. A scripted agy stands in for the real one and records
  what it receives on its standard input.

  Background:
    Given image-reading-is-stated-to-the-agent: the image reading text is
      """
      Your read_file tool shows you a PNG or JPEG file as an image. Where the task says that file reading is text-only, or that only view_image delivers pixels, it means Kogen's native tools, not yours. Open a picture with read_file before you say what it shows, and open two pictures one directly after the other before you say that they match.
      """

  Scenario: Every role is told that its file reading shows images
    When image-reading-is-stated-to-the-agent: a scripted agy receives the first prompt of the roles shape, build and review
    Then image-reading-is-stated-to-the-agent: the prompt of each role contains the image reading text

  Scenario: The submission sentence stays last and the other instructions stay as they were
    When image-reading-is-stated-to-the-agent: a scripted agy receives the first prompt of the roles shape, build and review
    Then image-reading-is-stated-to-the-agent: in each prompt the image reading text and one space stand directly before the last "Submit the requested fields directly"
    And image-reading-is-stated-to-the-agent: the shape brief stands between two equal copies of the instructions, which without the image reading text are
      """
      You are running a headless Kogen task. Work only in this checkout. Do not load skills, plugins or files outside it. This checkout is read-only for you: do not edit, create or delete any file. Submit the requested fields directly using the structured output schema. Use literal field values. Never put a second copy of the submission inside a string field.
      """
    And image-reading-is-stated-to-the-agent: the build and review briefs stand between two equal copies of the instructions, which without the image reading text are
      """
      You are running a headless Kogen task. Work only in this checkout. Do not load skills, plugins or files outside it. Use built-in file editing tools for permitted changes. Kogen runs the checks. Submit the requested fields directly using the structured output schema. Use literal field values. Never put a second copy of the submission inside a string field.
      """

  Scenario: The reported first prompt size is the size of the prompt with the text
    When image-reading-is-stated-to-the-agent: a scripted agy receives the first prompt of the roles shape, build and review
    Then image-reading-is-stated-to-the-agent: FirstPromptBytes for each role and its brief is the byte length of the prompt that was sent
    And image-reading-is-stated-to-the-agent: the prompt of each role contains the image reading text
