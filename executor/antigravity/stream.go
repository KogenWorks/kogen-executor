package antigravity

import (
	"bytes"
	"encoding/json"
	"github.com/KogenAI/kogen-executor/executor"
	"io"
)

const promptLimit = 128 * 1024

func (adapter) FirstPromptLimit(string) int { return promptLimit }

func (a adapter) FirstPromptBytes(role string, b executor.Brief) int {
	return len(a.render(role, b.Stable+"\n\n"+b.Dynamic))
}

func (a adapter) render(role, prompt string) string {
	instructions := "You are running a headless Kogen task. Do not use Bash, shell commands, subagents, or tools requiring confirmation. Inspect only this checkout with built-in read, list and search tools. Do not load skills, plugins or files outside this checkout. "
	if a.readOnly || role == executor.RoleShape {
		instructions += "Do not edit any files or wait for plan approval. "
	} else {
		instructions += "Use built-in file editing tools for permitted changes. Kogen runs the checks. "
	}
	instructions += "Submit the requested fields directly using the structured output schema. Use literal field values. Never put a second copy of the submission inside a string field."
	return instructions + "\n\n" + prompt + "\n\n" + instructions
}
func inputFor(text string) io.Reader {
	msg := map[string]any{"event": "user", "message": map[string]string{"role": "user", "content": text}}
	data, _ := json.Marshal(msg)
	return bytes.NewReader(append(data, '\n'))
}

func finalResult(src io.Reader, emit executor.Sink) (json.RawMessage, error) {
	d := json.NewDecoder(src)
	var result json.RawMessage
	for {
		var e struct {
			Step struct {
				Kind  string `json:"step_type"`
				State string `json:"state"`
				Tool  string `json:"tool_name"`
				Info  struct {
					Name   string                `json:"name"`
					Params struct{ Path string } `json:"parameters"`
					Error  json.RawMessage       `json:"error"`
				} `json:"tool_info"`
			} `json:"step_update"`
			Event  string          `json:"event"`
			Result json.RawMessage `json:"result"`
		}
		err := d.Decode(&e)
		if err == io.EOF {
			break
		}
		if err != nil || e.Event == "" || len(result) != 0 {
			return nil, executor.Fail(executor.ReasonProtocol, "invalid agy event stream")
		}
		step := e.Step
		if emit != nil && e.Event == "step_update" && step.Kind == "tool" && step.State == "DONE" && step.Tool == "read_file" && step.Info.Name == step.Tool && (len(step.Info.Error) == 0 || bytes.Equal(step.Info.Error, []byte("null"))) && step.Info.Params.Path != "" {
			emit(map[string]any{"event": "executor_tool", "executor": executor.Antigravity, "name": "Read", "arguments": map[string]any{"file_path": step.Info.Params.Path}, "denied": false, "result_error": false})
		}
		if e.Event == "result" {
			result = e.Result
			if len(result) == 0 || bytes.Equal(bytes.TrimSpace(result), []byte("null")) {
				return nil, executor.Fail(executor.ReasonProtocol, "empty agy result")
			}
		}
	}
	if len(result) == 0 {
		return nil, executor.Fail(executor.ReasonProtocol, "no agy result")
	}
	return result, nil
}
