package antigravity

import (
	"github.com/KogenAI/kogen-executor/executor"
	"strings"
	"testing"
)

func TestSubmission(t *testing.T) {
	const wrapped = `{"status":"SUCCESS","conversation_id":"one","response":"not the verdict","structured_output":{"verdict":"approve"},"usage":{"input_tokens":42,"output_tokens":9,"cache_read_tokens":81,"thinking_tokens":3}}`
	for _, role := range []string{executor.RoleReview, executor.RoleShape} {
		s := session{task: executor.Task{Role: role}}
		r, err := s.submission([]byte(wrapped))
		if err != nil || string(r.Structured) != `{"verdict":"approve"}` || s.conversation != "one" || r.Usage.State != "complete" || *r.Usage.Cached != 81 || *r.Usage.Reasoning != 3 {
			t.Fatalf("%+v %v", r, err)
		}
		for _, bad := range []string{"null", "{}", strings.Replace(wrapped, "SUCCESS", "FAILED", 1), strings.Replace(wrapped, "one", "two", 1), strings.Replace(wrapped, "structured_output", "result", 1), strings.Replace(wrapped, "42", "-1", 1)} {
			if _, err := s.submission([]byte(bad)); err == nil {
				t.Errorf("accepted %s", bad)
			}
		}
	}
	s := session{task: executor.Task{Role: executor.RoleBuild}}
	r, err := s.submission([]byte(`{"status":"SUCCESS","conversation_id":"one","structured_output":{"blocker":{"paths":["x"],"reason":"locked","evidence":"change required"}}}`))
	if err != nil || r.Ending != executor.EndBlocker || r.Blocker.Paths[0] != "x" || r.Structured != nil || r.Usage.State != executor.UsageUnknown {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestContinuationUsage(t *testing.T) {
	var s session
	round := func(usage string) executor.Usage {
		t.Helper()
		res, err := s.submission([]byte(`{"conversation_id":"one","status":"SUCCESS","structured_output":{},"usage":` + usage + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return res.Usage
	}
	first := round(`{"input_tokens":17696,"output_tokens":24355,"cache_read_tokens":53384,"thinking_tokens":21518}`)
	u := round(`{"input_tokens":45285,"output_tokens":31779,"cache_read_tokens":150259,"thinking_tokens":26147}`)
	if *first.Input != 17696 || *u.Input != 27589 || *u.Output != 7424 || *u.Cached != 96875 || *u.Reasoning != 4629 {
		t.Fatal(u)
	}
	u = round(`{"input_tokens":45,"output_tokens":31779}`)
	if u.Input != nil || u.Cached != nil || *u.Output != 0 || u.State != executor.UsagePartial {
		t.Fatal(u)
	}
	u = round(`{"cache_read_tokens":333333}`)
	if u.Cached != nil || u.State != executor.UsageUnknown {
		t.Fatal(u)
	}
}
