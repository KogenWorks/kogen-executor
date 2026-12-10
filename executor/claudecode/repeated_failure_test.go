package claudecode

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
)

func TestRepeatedFailureStopsSession(t *testing.T) {
	t.Parallel()
	for _, size := range []int{0, 399, 400, 401} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			t.Parallel()
			h := newHarness(t, fakeConfig{Script: oneRound(finishRound)})
			s := h.startOK()
			feedback := strings.Repeat("x", size)
			if _, err := s.Round(context.Background(), executor.Input{Feedback: feedback}); err != nil {
				t.Fatal(err)
			}
			_, err := s.Round(context.Background(), executor.Input{Feedback: feedback})
			e := wantError(t, err, "executor/"+executor.ReasonRepeatedFailure)
			want := "round 2 received unchanged failure feedback from round 1: "
			if size <= 400 {
				want += feedback
			} else {
				want += feedback[:400] + "..."
			}
			if e.Detail != want {
				t.Fatalf("detail %q, want %q", e.Detail, want)
			}
			_, err = s.Round(context.Background(), executor.Input{Feedback: "different failure"})
			e = wantError(t, err, "executor/failed")
			if !strings.Contains(e.Detail, "cannot continue after a failed round") {
				t.Fatalf("session continued after repeat: %s", e.Detail)
			}
			if got := len(h.eventsNamed("executor_round_started")); got != 1 {
				t.Fatalf("started %d rounds, want 1", got)
			}
		})
	}
}
