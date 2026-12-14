package antigravity

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-loop/sys"
)

func TestSubmission(t *testing.T) {
	const wrapped = `{"status":"SUCCESS","conversation_id":"one","response":"not the verdict","structured_output":{"verdict":"approve"},"usage":{"input_tokens":42,"output_tokens":9,"cache_read_tokens":81,"thinking_tokens":3}}`
	for _, role := range []string{executor.RoleReview, executor.RoleShape} {
		s := session{task: executor.Task{Role: role}}
		r, err := s.submission([]byte(wrapped))
		if err != nil || string(r.Structured) != `{"verdict":"approve"}` || s.conversation != "one" || r.Usage.State != "complete" || *r.Usage.Cached != 81 || *r.Usage.Reasoning != 3 {
			t.Fatalf("%+v %v", r, err)
		}
		for _, object := range []string{`{"summary":123,"extra":true}`, `{"blocker":{"paths":["a","a"],"reason":"r","evidence":"e"}}`} {
			r, err := s.submission([]byte(`{"status":"SUCCESS","conversation_id":"one","structured_output":` + object + `}`))
			if err != nil || string(r.Structured) != object || r.Ending != executor.EndFinish || r.Blocker != nil {
				t.Errorf("role %s got %+v %v, want passthrough %s", role, r, err, object)
			}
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

func TestSubmissionBuildValidation(t *testing.T) {
	cases := []struct{ name, object, detail string }{
		{"unknown key", `{"summary":"done","extra_field":123}`, ""},
		{"case sensitive key", `{"Summary":"done"}`, ""},
		{"combined defect", `{"blocker":{"paths":["a.go","a.go"],"reason":"blocked","evidence":"err"},"extra_field":123}`, "invalid agy blocker"},
		{"number", `{"summary":123}`, ""},
		{"boolean", `{"summary":false}`, ""},
		{"array", `{"summary":[]}`, ""},
		{"object", `{"summary":{}}`, ""},
		{"duplicate", `{"blocker":{"paths":["a.go","a.go"],"reason":"blocked","evidence":"err"}}`, "invalid agy blocker"},
		{"decoded nonadjacent duplicate", `{"blocker":{"paths":["a.go","b.go","\u0061.go"],"reason":"blocked","evidence":"err"}}`, "invalid agy blocker"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := session{task: executor.Task{Role: executor.RoleBuild}}
			_, err := s.submission([]byte(`{"status":"SUCCESS","conversation_id":"one","structured_output":` + tc.object + `}`))
			e, ok := sys.AsError(err)
			if !ok || e.Reason != executor.ReasonProtocol || (tc.detail != "" && e.Detail != tc.detail) {
				t.Fatalf("error got %v, want protocol detail %q", err, tc.detail)
			}
		})
	}
}

func TestSubmissionBuildValid(t *testing.T) {
	cases := []struct {
		name, object string
		blocker      *executor.BlockerClaim
	}{
		{"omitted", `{}`, nil},
		{"null", `{"summary":null,"blocker":null}`, nil},
		{"summary", `{"summary":"done"}`, nil},
		{"empty summary", `{"summary":""}`, nil},
		{"blocker", `{"blocker":{"paths":["a.go"],"reason":"blocked","evidence":"err"}}`, &executor.BlockerClaim{Paths: []string{"a.go"}, Reason: "blocked", Evidence: "err"}},
		{"both", `{"summary":"blocked","blocker":{"paths":["b.go","a.go"," a.go "],"reason":" blocked ","evidence":"err"}}`, &executor.BlockerClaim{Paths: []string{"b.go", "a.go", " a.go "}, Reason: " blocked ", Evidence: "err"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := session{task: executor.Task{Role: executor.RoleBuild}}
			r, err := s.submission([]byte(`{"status":"SUCCESS","conversation_id":"one","structured_output":` + tc.object + `}`))
			ending := executor.EndFinish
			if tc.blocker != nil {
				ending = executor.EndBlocker
			}
			if err != nil || r.Ending != ending || r.Structured != nil || !reflect.DeepEqual(r.Blocker, tc.blocker) {
				t.Fatalf("got %+v %v, want ending %s blocker %+v and no structured output", r, err, ending, tc.blocker)
			}
		})
	}
}

func TestSubmissionBlankBlocker(t *testing.T) {
	cases := []struct{ name, claim string }{
		{"empty path", `{"paths":["x",""],"reason":"locked","evidence":"change required"}`},
		{"whitespace path", `{"paths":["x"," \t\u00a0"],"reason":"locked","evidence":"change required"}`},
		{"whitespace reason", `{"paths":["x"],"reason":"   ","evidence":"change required"}`},
		{"whitespace evidence", `{"paths":["x"],"reason":"locked","evidence":"\t\n"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := session{task: executor.Task{Role: executor.RoleBuild}}
			_, err := s.submission([]byte(`{"status":"SUCCESS","conversation_id":"one","structured_output":{"blocker":` + tc.claim + `}}`))
			e, ok := sys.AsError(err)
			if !ok || e.Reason != executor.ReasonProtocol || e.Detail != "invalid agy blocker" {
				t.Fatalf("error got %v, want protocol: invalid agy blocker", err)
			}
		})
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

func TestSubmissionInvalidConversationID(t *testing.T) {
	cases := []struct{ name, id string }{
		{"empty", ""}, {"dash", "-flag"}, {"space", "conv id"},
		{"tab", "conv\tid"}, {"carriage return", "conv\rid"},
		{"newline", "conv\nid"}, {"nul", "conv\x00id"},
		{"escape", "conv\x1b[31m"}, {"vertical tab", "conv\vid"},
		{"form feed", "conv\fid"}, {"delete", "conv\x7fid"},
		{"non-breaking space", "conv\u00a01"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, established := range []bool{false, true} {
				t.Run(map[bool]string{false: "fresh", true: "continuation"}[established], func(t *testing.T) {
					var s session
					if established {
						_, err := s.submission([]byte(`{"status":"SUCCESS","conversation_id":"conv-id","structured_output":{},"usage":{"input_tokens":20,"output_tokens":7,"cache_read_tokens":3,"thinking_tokens":0}}`))
						if err != nil {
							t.Fatal(err)
						}
					}
					previousConversation, previousTotals := s.conversation, s.totals
					id, err := json.Marshal(tc.id)
					if err != nil {
						t.Fatal(err)
					}
					payload := `{"status":"SUCCESS","conversation_id":` + string(id) + `,"structured_output":{},"usage":{"input_tokens":30,"output_tokens":11,"cache_read_tokens":5,"thinking_tokens":1}}`
					r, err := s.submission([]byte(payload))
					e, ok := sys.AsError(err)
					if !ok || e.Reason != executor.ReasonProtocol || e.Detail != "agy conversation id missing or changed" {
						t.Fatalf("error got %v, want protocol: agy conversation id missing or changed", err)
					}
					if s.conversation != previousConversation || !reflect.DeepEqual(s.totals, previousTotals) {
						t.Fatalf("state got %q %+v, want %q %+v", s.conversation, s.totals, previousConversation, previousTotals)
					}
					want := [4]int{30, 11, 5, 1}
					if established {
						want = [4]int{10, 4, 2, 1}
					}
					got := []*int{r.Usage.Input, r.Usage.Output, r.Usage.Cached, r.Usage.Reasoning}
					for i, n := range got {
						if n == nil || *n != want[i] {
							t.Errorf("usage[%d] got %v, want %d", i, n, want[i])
						}
					}
					if r.Usage.State != executor.UsageComplete || r.Usage.Source != executor.UsageHarness {
						t.Errorf("usage got %+v, want complete harness", r.Usage)
					}
				})
			}
		})
	}
}
