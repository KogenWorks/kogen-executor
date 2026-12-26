package antigravity

import (
	"bytes"
	"encoding/json"
	"github.com/KogenAI/kogen-executor/executor"
	"io"
	"strings"
	"unicode/utf8"
)

// promptLimit is a sanity bound on a stream-json prompt sent over agy's stdin
// pipe, which has no argv size limit. The previous 131072-byte cap was only
// the largest size that had been tested, not an input limit of agy; 16 MiB
// matches claudecode's sanity bound and covers Kogen's 524288-byte review
// ceiling plus framing.
const promptLimit = 16 << 20

func (adapter) FirstPromptLimit(string) int { return promptLimit }

func (a adapter) FirstPromptBytes(role string, b executor.Brief) int {
	if b.Lean {
		return len(leanPrompt(role, b.Stable+"\n\n"+b.Dynamic, false))
	}
	return len(a.render(role, b.Stable+"\n\n"+b.Dynamic))
}

const (
	agyImageReading = "Your read_file tool shows you a PNG or JPEG file as an image. Where the task says that file reading is text-only, or that only view_image delivers pixels, it means Kogen's native tools, not yours. Open a picture with read_file before you say what it shows, and open two pictures one directly after the other before you say that they match. "
	agySubmission   = "Submit the requested fields directly using the structured output schema. Use literal field values. Never put a second copy of the submission inside a string field."
)

func roleConstraints(role string) string {
	head := "You are implementing one requested feature in this Git checkout, the current directory. Kogen will independently run the configured checks, an independent review and the single commit.\n" +
		"Work only in this checkout. Do not load skills, plugins or files outside it.\n" +
		"Do not commit, push, switch branches, stash or rewrite Git state.\n" +
		"Do not edit the protected paths named in the task: edits to them are refused, and any change to them is detected and stops the Build.\n" +
		"If observed evidence demonstrates that current protected files contradict the approved behavior or contain a fixture defect, report a blocker in the blocker field of your structured final result, with their exact protected paths, a concrete reason and observed command/step/error evidence. Do not change production semantics solely to accommodate a demonstrated bad fixture. Plain blocked text does not stop the Build.\n"
	if role == executor.RoleReview {
		head = "You are the independent reviewer of one candidate in this Git checkout, the current directory. Kogen will independently run the configured checks and the single commit.\n" +
			"Work only in this checkout. Do not load skills, plugins or files outside it.\n" +
			"You may repair concrete defects within the approved Intent. Do not commit, push, switch branches, stash or rewrite Git state.\n" +
			"Do not edit the protected paths named in the task: edits to them are refused, and any change to them is detected and stops the Build.\n"
	}
	return head + agyImageReading + agySubmission
}

func leanPrompt(role, prompt string, later bool) string {
	if later {
		return "Kogen's independent verification of your previous round:\n\n" + prompt
	}
	return roleConstraints(role) + "\n\n" + prompt
}

func (a adapter) render(role, prompt string) string {
	instructions := "You are running a headless Kogen task. Work only in this checkout. Do not load skills, plugins or files outside it. "
	if role == executor.RoleShape {
		instructions += "This checkout is read-only for you: do not edit, create or delete any file. "
	} else {
		instructions += "Use built-in file editing tools for permitted changes. Kogen runs the checks. "
	}
	instructions += agyImageReading
	instructions += agySubmission
	return instructions + "\n\n" + prompt + "\n\n" + instructions
}
func inputFor(text string) io.Reader {
	msg := map[string]any{"event": "user", "message": map[string]string{"role": "user", "content": text}}
	data, _ := json.Marshal(msg)
	return bytes.NewReader(append(data, '\n'))
}

func finalResult(src io.Reader, emit executor.Sink) (json.RawMessage, error) {
	return finalResultWatched(src, emit, nil)
}

// pathParam is a tool call's path parameter, matched case-insensitively.
func pathParam(params map[string]any) string {
	for k, v := range params {
		if s, ok := v.(string); ok && strings.EqualFold(k, "path") {
			return s
		}
	}
	return ""
}

// toolDetail is the command or path a tool call was given, bounded on a rune boundary.
func toolDetail(params map[string]any) string {
	for _, key := range []string{"CommandLine", "command", "Path", "path", "AbsolutePath", "file_path", "TargetFile"} {
		for k, v := range params {
			if s, ok := v.(string); ok && s != "" && strings.EqualFold(k, key) {
				if len(s) > 300 {
					cut := 300
					for cut > 0 && !utf8.RuneStart(s[cut]) {
						cut--
					}
					s = s[:cut] + "..."
				}
				return s
			}
		}
	}
	return ""
}

// observeTool tracks the open tool calls of the silence watch from one step update.
func observeTool(sil *executor.Silence, event, id, kind, state, tool, infoName string, params map[string]any) {
	if event != "step_update" || kind != "tool" {
		return
	}
	if tool == "" {
		tool = infoName
	}
	if id == "" {
		id = tool
	}
	switch state {
	case "DONE", "ERROR", "CANCELED", "CANCELLED", "FAILED":
		sil.ToolFinished(id)
	default:
		sil.ToolStarted(id, tool, toolDetail(params))
	}
}

func finalResultWatched(src io.Reader, emit executor.Sink, sil *executor.Silence) (json.RawMessage, error) {
	d := json.NewDecoder(src)
	var result json.RawMessage
	for {
		var e struct {
			Step struct {
				ID    string `json:"step_id"`
				Kind  string `json:"step_type"`
				State string `json:"state"`
				Tool  string `json:"tool_name"`
				Info  struct {
					Name   string          `json:"name"`
					Params map[string]any  `json:"parameters"`
					Error  json.RawMessage `json:"error"`
				} `json:"tool_info"`
			} `json:"step_update"`
			Event string `json:"event"`
			Init  struct {
				PermissionMode string `json:"permission_mode"`
			} `json:"init"`
			Result json.RawMessage `json:"result"`
		}
		err := d.Decode(&e)
		if err == io.EOF {
			break
		}
		if err != nil || e.Event == "" || len(result) != 0 {
			return nil, executor.Fail(executor.ReasonProtocol, "invalid agy event stream")
		}
		if sil != nil {
			sil.Event()
			observeTool(sil, e.Event, e.Step.ID, e.Step.Kind, e.Step.State, e.Step.Tool, e.Step.Info.Name, e.Step.Info.Params)
		}
		if e.Event == "init" {
			if e.Init.PermissionMode != "always-proceed" {
				return nil, executor.Fail(executor.ReasonProtocol, "agy reports permission mode "+e.Init.PermissionMode+", not always-proceed")
			}
			if emit != nil {
				emit(map[string]any{"event": "executor_init", "executor": executor.Antigravity, "permission_mode": e.Init.PermissionMode})
			}
		}
		step := e.Step
		if emit != nil && e.Event == "step_update" && step.Kind == "tool" && step.State == "DONE" && step.Tool != "" && step.Info.Name == step.Tool {
			hasErr := len(step.Info.Error) != 0 && !bytes.Equal(step.Info.Error, []byte("null"))
			switch step.Tool {
			case "read_file":
				if !hasErr && pathParam(step.Info.Params) != "" {
					emit(map[string]any{"event": "executor_tool", "executor": executor.Antigravity, "name": "Read", "arguments": map[string]any{"file_path": pathParam(step.Info.Params)}, "denied": false, "result_error": false})
				}
			case "edit_file", "replace_file_content", "multi_replace_file_content":
				if p := pathParam(step.Info.Params); p != "" {
					emit(map[string]any{"event": "executor_tool", "executor": executor.Antigravity, "name": "Edit", "arguments": map[string]any{"file_path": p}, "denied": false, "result_error": hasErr})
				}
			case "write_file", "write_to_file":
				if p := pathParam(step.Info.Params); p != "" {
					emit(map[string]any{"event": "executor_tool", "executor": executor.Antigravity, "name": "Write", "arguments": map[string]any{"file_path": p}, "denied": false, "result_error": hasErr})
				}
			case "run_command":
				emit(map[string]any{"event": "executor_tool", "executor": executor.Antigravity, "name": "Bash", "arguments": map[string]any{"command": toolDetail(step.Info.Params)}, "denied": false, "result_error": hasErr})
			}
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
