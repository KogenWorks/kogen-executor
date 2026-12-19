package claudecode

import (
	"encoding/json"

	"github.com/KogenAI/kogen-executor/executor"
)

// observeOpenTools feeds one redacted stream line to the silence watch: an assistant tool_use
// opens a call, a user tool_result closes it.
func observeOpenTools(sil *executor.Silence, line []byte, env []string) {
	var ev struct {
		Type    string `json:"type"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &ev) != nil || (ev.Type != "assistant" && ev.Type != "user") {
		return
	}
	var items []struct {
		Type      string         `json:"type"`
		ID        string         `json:"id"`
		Name      string         `json:"name"`
		Input     map[string]any `json:"input"`
		ToolUseID string         `json:"tool_use_id"`
	}
	if json.Unmarshal(ev.Message.Content, &items) != nil {
		return
	}
	for _, it := range items {
		switch {
		case ev.Type == "assistant" && it.Type == "tool_use" && it.ID != "":
			sil.ToolStarted(it.ID, it.Name, toolTarget(it.Input, env))
		case ev.Type == "user" && it.Type == "tool_result" && it.ToolUseID != "":
			sil.ToolFinished(it.ToolUseID)
		}
	}
}

// toolTarget is the command or path a tool call was given, redacted and bounded on a rune boundary.
func toolTarget(input map[string]any, env []string) string {
	for _, key := range []string{"command", "file_path", "path", "notebook_path", "pattern", "url"} {
		if s, ok := input[key].(string); ok && s != "" {
			return bound(redactSecrets(s, secretEnvValues(env)), 300)
		}
	}
	return ""
}
