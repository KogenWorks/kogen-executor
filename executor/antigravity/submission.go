package antigravity

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode"

	"github.com/KogenAI/kogen-executor/executor"
)

type counters struct {
	Input     *int `json:"input_tokens"`
	Output    *int `json:"output_tokens"`
	Cached    *int `json:"cache_read_tokens"`
	Reasoning *int `json:"thinking_tokens"`
}

func delta(total, previous *int) *int {
	if total == nil || previous == nil || *total < *previous {
		return nil
	}
	n := *total - *previous
	return &n
}

// unfinished is the failure detail of a result whose status is not SUCCESS; Round adds its cause.
const unfinished = "agy did not finish successfully"

// Schema-driven tasks consume only agy's final structured output. Its response
// text can contain commentary and multiple copies of the submitted object.
func (s *session) submission(data []byte) (executor.RoundResult, error) {
	var env struct {
		Denied []json.RawMessage `json:"denied_actions"`
		Ending string            `json:"ending"`
		Status string            `json:"status"`
		ID     string            `json:"conversation_id"`
		Object json.RawMessage   `json:"structured_output"`
		Usage  counters          `json:"usage"`
	}
	fail := func(msg string) (executor.RoundResult, error) {
		return executor.RoundResult{}, executor.Fail(executor.ReasonProtocol, msg)
	}
	if json.Unmarshal(data, &env) != nil || env.Status == "" {
		return fail("agy returned no valid status")
	}
	u := env.Usage
	for _, n := range []*int{u.Input, u.Output, u.Cached, u.Reasoning} {
		if n != nil && *n < 0 {
			return fail("negative agy usage")
		}
	}
	if s.conversation != "" {
		u.Input = delta(u.Input, s.totals.Input)
		u.Output = delta(u.Output, s.totals.Output)
		u.Cached = delta(u.Cached, s.totals.Cached)
		u.Reasoning = delta(u.Reasoning, s.totals.Reasoning)
	}
	state, source := executor.UsageUnknown, executor.UsageNone
	if u.Input != nil || u.Output != nil || u.Cached != nil || u.Reasoning != nil {
		state, source = executor.UsagePartial, executor.UsageHarness
	}
	if u.Input != nil && u.Output != nil && u.Cached != nil {
		state = executor.UsageComplete
	}
	r := executor.RoundResult{Ending: executor.EndFinish, Usage: executor.Usage{Input: u.Input, Output: u.Output, Cached: u.Cached, Reasoning: u.Reasoning, Source: source, State: state}}
	if env.Status != "SUCCESS" {
		return r, executor.Fail(executor.ReasonFailed, unfinished)
	}
	if env.ID == "" || strings.HasPrefix(env.ID, "-") || strings.IndexFunc(env.ID, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 || (s.conversation != "" && s.conversation != env.ID) {
		return r, executor.Fail(executor.ReasonProtocol, "agy conversation id missing or changed")
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(env.Object, &obj) != nil || obj == nil {
		if len(env.Denied) > 0 {
			return r, executor.Fail(executor.ReasonFailed, "agy denied a tool request and returned no submission")
		}
		return r, executor.Fail(executor.ReasonProtocol, "agy returned no structured output object")
	}
	if s.task.Role == executor.RoleBuild {
		if raw, ok := obj["blocker"]; ok && string(raw) != "null" {
			var b executor.BlockerClaim
			d := json.NewDecoder(bytes.NewReader(raw))
			d.DisallowUnknownFields()
			if d.Decode(&b) != nil || len(b.Paths) == 0 || strings.TrimSpace(b.Reason) == "" || strings.TrimSpace(b.Evidence) == "" {
				return r, executor.Fail(executor.ReasonProtocol, "invalid agy blocker")
			}
			seen := make(map[string]bool)
			for _, path := range b.Paths {
				if strings.TrimSpace(path) == "" || seen[path] {
					return r, executor.Fail(executor.ReasonProtocol, "invalid agy blocker")
				}
				seen[path] = true
			}
			r.Ending = executor.EndBlocker
			r.Blocker = &b
		}
		for key := range obj {
			if key != "summary" && key != "blocker" {
				return r, executor.Fail(executor.ReasonProtocol, "invalid agy build submission")
			}
		}
		if raw, ok := obj["summary"]; ok && string(raw) != "null" {
			var summary string
			if json.Unmarshal(raw, &summary) != nil {
				return r, executor.Fail(executor.ReasonProtocol, "invalid agy build submission")
			}
		}
	} else {
		r.Structured = env.Object
	}
	if env.Ending == "no_call" && r.Ending != executor.EndBlocker {
		r.Ending = executor.EndNoCall
	}
	s.totals = env.Usage
	s.conversation = env.ID
	r.Handle = s.handle
	return r, nil
}
