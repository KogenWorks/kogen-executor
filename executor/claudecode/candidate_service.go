package claudecode

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"sync"
)

// modelService is the model of the hook test: the parts of the Anthropic API the candidate talks
// to, answering with the scripted calls.
type modelService struct {
	token string
	calls []scriptedCall

	mu       sync.Mutex
	requests int             // message requests answered
	results  map[string]bool // id of a call whose result came back -> it was an error
}

// messagesRequest is the part of a /v1/messages request the service reads.
type messagesRequest struct {
	Model     string `json:"model"`
	MaxTokens int    `json:"max_tokens"`
	Stream    bool   `json:"stream"`
	Messages  []struct {
		// Content is a text or a list of blocks.
		Content json.RawMessage `json:"content"`
	} `json:"messages"`
}

// seen is the number of message requests and the results they carried.
func (s *modelService) seen() (int, map[string]bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests, maps.Clone(s.results)
}

func (s *modelService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+s.token {
		refuse(w, http.StatusUnauthorized, "authentication_error", "invalid credentials")
		return
	}
	if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" && r.URL.Path != "/v1/messages/count_tokens" {
		refuse(w, http.StatusNotFound, "not_found_error", "not found")
		return
	}
	var req messagesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		refuse(w, http.StatusBadRequest, "invalid_request_error", "the request is not a JSON message request")
		return
	}
	if r.URL.Path == "/v1/messages/count_tokens" {
		writeJSON(w, http.StatusOK, map[string]any{"input_tokens": 1})
		return
	}
	block, id := s.next(req)
	answerMessage(w, req, id, block)
}

// next records the results req carries and returns the content block that answers it, with the
// message's id: the call after the last one whose result req carries, or text.
func (s *modelService) next(req messagesRequest) (map[string]any, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests++
	if s.results == nil {
		s.results = map[string]bool{}
	}
	following := 0
	for _, m := range req.Messages {
		var blocks []struct {
			Type      string `json:"type"`
			ToolUseID string `json:"tool_use_id"`
			IsError   bool   `json:"is_error"`
		}
		if json.Unmarshal(m.Content, &blocks) != nil {
			continue // plain text
		}
		for _, b := range blocks {
			for i, c := range s.calls {
				if b.Type == "tool_result" && b.ToolUseID == c.id {
					s.results[c.id] = b.IsError
					following = max(following, i+1)
				}
			}
		}
	}
	id := "msg_kogen_" + strconv.Itoa(s.requests)
	if following == len(s.calls) || req.MaxTokens <= 1 {
		return map[string]any{"type": "text", "text": "Done."}, id
	}
	c := s.calls[following]
	return map[string]any{"type": "tool_use", "id": c.id, "name": c.tool, "input": c.input}, id
}

// answerMessage writes the assistant message with the one block, as an event stream when the
// request asks for one.
func answerMessage(w http.ResponseWriter, req messagesRequest, id string, block map[string]any) {
	stop := "end_turn"
	start := map[string]any{"type": "text", "text": ""}
	delta := map[string]any{"type": "text_delta", "text": block["text"]}
	if block["type"] == "tool_use" {
		input, _ := json.Marshal(block["input"]) // a map of strings
		stop = "tool_use"
		start = map[string]any{"type": "tool_use", "id": block["id"], "name": block["name"], "input": map[string]any{}}
		delta = map[string]any{"type": "input_json_delta", "partial_json": string(input)}
	}
	message := map[string]any{
		"id": id, "type": "message", "role": "assistant", "model": req.Model,
		"content": []any{block}, "stop_reason": stop, "stop_sequence": nil,
		"usage": map[string]any{"input_tokens": 1, "output_tokens": 1},
	}
	if !req.Stream {
		writeJSON(w, http.StatusOK, message)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	event := func(name string, data map[string]any) {
		data["type"] = name
		b, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, b)
	}
	message["content"], message["stop_reason"] = []any{}, nil
	event("message_start", map[string]any{"message": message})
	event("content_block_start", map[string]any{"index": 0, "content_block": start})
	event("content_block_delta", map[string]any{"index": 0, "delta": delta})
	event("content_block_stop", map[string]any{"index": 0})
	event("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": map[string]any{"output_tokens": 1}})
	event("message_stop", map[string]any{})
}

// refuse writes an error in the Anthropic format.
func refuse(w http.ResponseWriter, status int, kind, message string) {
	writeJSON(w, status, map[string]any{"type": "error", "error": map[string]any{"type": kind, "message": message}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
