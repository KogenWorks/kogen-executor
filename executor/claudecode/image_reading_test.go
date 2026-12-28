package claudecode

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
)

func TestImageReadingTextByRole(t *testing.T) {
	t.Parallel()
	const want = "Your Read tool shows you a PNG, JPEG, GIF or WebP file as an image. Where the task says that file reading is text-only, or names view_image, it means Kogen's native tools: open the picture with Read instead. Open a picture before you say what it shows, and open two pictures one directly after the other before you say that they match. A large picture may reach you scaled down."
	for _, tc := range []struct {
		name       string
		role       string
		structured string
	}{
		{name: "shape", role: executor.RoleShape, structured: `{"files":[]}`},
		{name: "build", role: executor.RoleBuild},
		{name: "review", role: executor.RoleReview, structured: `{"verdict":"approve"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			round := finishRound
			if tc.structured != "" {
				round = structuredRound(tc.structured)
			}
			h := roleHarness(t, tc.role, fakeConfig{Script: oneRound(round)})
			s := h.startOK()
			defer s.Close()
			if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
				t.Fatalf("round: %v", err)
			}
			flag := "--append-system-prompt"
			if tc.role == executor.RoleBuild {
				flag = "--system-prompt"
			}
			prompt := string(h.f.prompt(1))
			if tc.role != executor.RoleBuild && !strings.Contains(prompt, want) {
				t.Errorf("%s stdin prompt missing image reading text: got %q, want substring %q", tc.role, prompt, want)
			}
			sys := argAfter(h.f.argv(1), flag)
			if !strings.Contains(sys, want) {
				t.Errorf("%s %s missing image reading text: got %q, want substring %q", tc.role, flag, sys, want)
			}
		})
	}
}

func TestToolResultImages(t *testing.T) {
	t.Parallel()
	img := map[string]any{
		"type":   "image",
		"source": map[string]any{"type": "base64", "media_type": "image/png", "data": "QUJD"},
	}
	cases := []struct {
		name       string
		path       string
		content    any
		isErr      bool
		wantImages int
		wantBytes  int
		wantItems  int
	}{
		{
			name:       "single image",
			path:       "a.png",
			content:    []any{img},
			wantImages: 1,
			wantBytes:  0,
			wantItems:  1,
		},
		{
			name:       "two images and text",
			path:       "pages.pdf",
			content:    []any{img, map[string]any{"type": "text", "text": "two pages"}, img},
			wantImages: 2,
			wantBytes:  9,
			wantItems:  3,
		},
		{
			name:      "plain text",
			path:      "notes.txt",
			content:   "plain text",
			wantBytes: 10,
			wantItems: 1,
		},
		{
			name:      "empty list",
			path:      "empty.txt",
			content:   []any{},
			wantBytes: 0,
			wantItems: 0,
		},
		{
			name:       "error with image",
			path:       "err.png",
			content:    []any{img},
			isErr:      true,
			wantImages: 1,
			wantBytes:  0,
			wantItems:  1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			const id = "toolu_read_1"
			roundEvents := []map[string]any{
				{
					"type": "assistant",
					"message": map[string]any{
						"role": "assistant",
						"content": []any{
							map[string]any{
								"type":  "tool_use",
								"id":    id,
								"name":  "Read",
								"input": map[string]any{"file_path": tc.path},
							},
						},
					},
				},
				{
					"type": "user",
					"message": map[string]any{
						"role": "user",
						"content": []any{
							map[string]any{
								"type":        "tool_result",
								"tool_use_id": id,
								"content":     tc.content,
								"is_error":    tc.isErr,
							},
						},
					},
				},
			}
			h := newHarness(t, fakeConfig{
				RoundEvents: [][]map[string]any{roundEvents},
				Script:      oneRound(finishRound),
			})
			s := h.startOK()
			defer s.Close()
			if _, err := s.Round(context.Background(), executor.Input{}); err != nil {
				t.Fatalf("round: %v", err)
			}
			tools := h.eventsNamed("executor_tool")
			if len(tools) != 1 {
				t.Fatalf("executor_tool events got %d, want 1: %v", len(tools), tools)
			}
			ev := tools[0]
			gotImages, hasImages := ev["result_images"]
			if tc.wantImages > 0 {
				if !hasImages || gotImages != tc.wantImages {
					t.Errorf("result_images got %v (present=%v), want %d", gotImages, hasImages, tc.wantImages)
				}
			} else if hasImages {
				t.Errorf("result_images got %v, want absent", gotImages)
			}
			if got := ev["result_bytes"]; got != tc.wantBytes {
				t.Errorf("result_bytes got %v, want %d", got, tc.wantBytes)
			}
			if got := ev["result_items"]; got != tc.wantItems {
				t.Errorf("result_items got %v, want %d", got, tc.wantItems)
			}
			if got := ev["result_error"]; got != tc.isErr {
				t.Errorf("result_error got %v, want %v", got, tc.isErr)
			}
			raw, err := json.Marshal(h.events)
			if err != nil {
				t.Fatalf("marshal events: %v", err)
			}
			if strings.Contains(string(raw), "QUJD") {
				t.Errorf("image data leaked into events: %s", raw)
			}
		})
	}
}
