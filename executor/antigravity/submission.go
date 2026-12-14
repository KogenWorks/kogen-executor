package antigravity

import (
	"bytes"
	"encoding/json"
	"github.com/KogenAI/kogen-executor/executor"
)

// Schema-driven tasks consume only agy's final structured output. Its response
// text can contain commentary and multiple copies of the submitted object.
func (s *session) submission(data []byte) (executor.RoundResult, error) {
	var env struct {
		Ending string          `json:"ending"`
		Status string          `json:"status"`
		ID     string          `json:"conversation_id"`
		Object json.RawMessage `json:"structured_output"`
		Usage  struct {
			Input     *int `json:"input_tokens"`
			Output    *int `json:"output_tokens"`
			Cached    *int `json:"cache_read_tokens"`
			Reasoning *int `json:"thinking_tokens"`
		} `json:"usage"`
	}
	fail := func(msg string) (executor.RoundResult, error) {
		return executor.RoundResult{}, executor.Fail(executor.ReasonProtocol, msg)
	}
	if json.Unmarshal(data, &env) != nil || env.Status == "" {
		return fail("agy returned no valid status")
	}
	if env.Status != "SUCCESS" {
		return executor.RoundResult{}, executor.Fail(executor.ReasonFailed, "agy did not finish successfully")
	}
	if env.ID == "" || (s.conversation != "" && s.conversation != env.ID) {
		return fail("agy conversation id missing or changed")
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(env.Object, &obj) != nil || obj == nil {
		return fail("agy returned no structured output object")
	}
	u := env.Usage
	state, source := executor.UsageUnknown, executor.UsageNone
	for _, n := range []*int{u.Input, u.Output, u.Cached, u.Reasoning} {
		if n != nil {
			if *n < 0 {
				return fail("negative agy usage")
			}
			state, source = executor.UsagePartial, executor.UsageHarness
		}
	}
	if u.Input != nil && u.Output != nil && u.Cached != nil {
		state = executor.UsageComplete
	}
	r := executor.RoundResult{Ending: executor.EndFinish, Usage: executor.Usage{Input: u.Input, Output: u.Output, Cached: u.Cached, Reasoning: u.Reasoning, Source: source, State: state}}
	if s.task.Role == executor.RoleBuild {
		if raw, ok := obj["blocker"]; ok && string(raw) != "null" {
			var b executor.BlockerClaim
			d := json.NewDecoder(bytes.NewReader(raw))
			d.DisallowUnknownFields()
			if d.Decode(&b) != nil || len(b.Paths) == 0 || b.Reason == "" || b.Evidence == "" {
				return fail("invalid agy blocker")
			}
			r.Ending = executor.EndBlocker
			r.Blocker = &b
		}
	} else {
		r.Structured = env.Object
	}
	if env.Ending == "no_call" && r.Ending != executor.EndBlocker {
		r.Ending = executor.EndNoCall
	}
	s.conversation = env.ID
	r.Handle = s.handle
	return r, nil
}
