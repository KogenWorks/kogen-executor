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
