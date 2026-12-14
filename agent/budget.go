package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/KogenAI/kogen-loop/provider"
	"github.com/KogenAI/kogen-loop/sys"
)

// BuildReviewBudget is the fixed provider response budget of native Build and independent
// Review: one logical Respond call, absolute, shared by refresh, lock waits, retries and backoff.
// Shape, Refine, init and the workers leave the client's budget zero: the loop's 30 minutes.
const BuildReviewBudget = 10 * time.Minute

// ApplyBuildReview gives the client Build and Review use their fixed response budget.
func ApplyBuildReview(c *provider.Client) *provider.Client {
	if c != nil {
		c.ResponseBudget = BuildReviewBudget
	}
	return c
}

// BudgetEvent is the run-log record of the effective response budget of c, which a run
// records once when it starts, not per request.
func BudgetEvent(c *provider.Client) map[string]any {
	d := provider.ResponseBudget
	if c != nil && c.ResponseBudget != 0 {
		d = c.ResponseBudget
	}
	return map[string]any{"event": "response_budget", "budget_ms": d.Milliseconds(), "budget": describeBudget(d)}
}

// describeBudget is how Kogen names a response budget: whole minutes as "10 minutes" or
// "30 minutes", and any other duration as Go renders it.
func describeBudget(d time.Duration) string {
	if d == 10*time.Minute || d == 30*time.Minute {
		return fmt.Sprintf("%d minutes", d/time.Minute)
	}
	return d.String()
}

// NameBudgetExpiry renames the expiry of Build and Review's explicit budget in a provider
// failure. The pinned library renders an explicit budget as a Go duration ("10m0s") and its own
// default as "30 minutes"; classification, exit code and every other message and duration are
// unchanged.
func NameBudgetExpiry(err error, budget time.Duration) error {
	e, ok := err.(*sys.Error)
	if !ok || budget != BuildReviewBudget || e.Class != "provider" || e.Reason != "unavailable" {
		return err
	}
	if rest, found := strings.CutSuffix(e.Detail, " response wait exceeded "+budget.String()); found {
		renamed := *e
		renamed.Detail = rest + " response wait exceeded " + describeBudget(budget)
		return &renamed
	}
	return err
}

// responseObservations are the attempt-record fields a classified failure carries, copied as
// recorded (an absent value stays null). Bytes are never reported as a parsed delta or as token
// usage: ttft_ms stays null when the record has no first parsed delta.
var responseObservations = []string{
	"headers_ms", "first_byte_ms", "last_byte_ms", "last_progress_ms", "ttft_ms", "stream_bytes", "end_reason",
}

// ClassifyResponseFailure names the cause of a native Build/Review response failure from the
// error a round returned and the attempt records the round emitted (the record field of the
// session's request.attempt events, in order; the last describes the attempt that ended the
// call). NameBudgetExpiry is applied first. It returns err unchanged unless err is a
// provider/unavailable *sys.Error at BuildReviewBudget that fits a cause: the absolute budget
// expiry (response_budget_expired, which wins whenever the final error is the budget expiry),
// the loop's first-byte or stream-idle limit (stream_idle_expired, last end_reason idle) or a
// transport failure (transport_failure, last end_reason transport). The classified error is a
// copy keeping Class, Reason, Exit and Lines and every existing ProviderFailure entry, adding
// response_cause and the sanitized observations of the last attempt. Only the budget expiry's
// message gains an absolute-response-deadline suffix; idle and transport messages are unchanged.
func ClassifyResponseFailure(err error, budget time.Duration, attempts []map[string]any) error {
	named := NameBudgetExpiry(err, budget)
	e, ok := named.(*sys.Error)
	if !ok || budget != BuildReviewBudget || e.Class != "provider" || e.Reason != "unavailable" {
		return err
	}
	var last map[string]any
	if n := len(attempts); n > 0 {
		last = attempts[n-1]
	}
	cause := ""
	switch {
	case strings.HasSuffix(e.Detail, " response wait exceeded "+describeBudget(budget)):
		cause = "response_budget_expired"
	case last["end_reason"] == "idle":
		cause = "stream_idle_expired"
	case last["end_reason"] == "transport":
		cause = "transport_failure"
	default:
		return err
	}
	c := *e
	c.ProviderFailure = make(map[string]any, len(e.ProviderFailure)+len(responseObservations)+1)
	for k, v := range e.ProviderFailure {
		c.ProviderFailure[k] = v
	}
	c.ProviderFailure["response_cause"] = cause
	for _, k := range responseObservations {
		c.ProviderFailure[k] = last[k]
	}
	if cause == "response_budget_expired" {
		c.Detail += budgetDeadlineSuffix(last)
	}
	return &c
}

// budgetDeadlineSuffix names the absolute response deadline in a budget expiry's message:
// still receiving stream bytes when the last attempt ended on the budget with positive
// stream_bytes, no stream bytes received when it ended on the budget with none, and the plain
// deadline otherwise.
func budgetDeadlineSuffix(last map[string]any) string {
	if last["end_reason"] == "budget" {
		if positiveStreamBytes(last["stream_bytes"]) {
			return " (absolute response deadline reached while still receiving stream bytes)"
		}
		return " (absolute response deadline reached with no stream bytes received)"
	}
	return " (absolute response deadline reached)"
}

// positiveStreamBytes reports a recorded stream_bytes count above zero.
func positiveStreamBytes(v any) bool {
	switch n := v.(type) {
	case int64:
		return n > 0
	case int:
		return n > 0
	case float64:
		return n > 0
	case json.Number:
		s := n.String()
		if strings.HasPrefix(s, "-") {
			return false
		}
		if _, err := json.Marshal(n); err != nil {
			return false
		}
		if i := strings.IndexAny(s, "eE"); i >= 0 {
			s = s[:i]
		}
		return strings.ContainsAny(s, "123456789")
	}
	return false
}
