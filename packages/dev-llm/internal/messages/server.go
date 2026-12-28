// Package messages stands in for the company's LLM: it speaks the streamed Anthropic Messages API and repeats the last
// message it is sent, so that a caller recognizes the answer to its own message. The message "call <tool> <JSON input>"
// calls that tool instead, when the request offers it: its result is then the last message, repeated in turn.
package messages

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

type request struct {
	Model    string    `json:"model"`
	Stream   bool      `json:"stream"`
	Messages []message `json:"messages"`
	Tools    []tool    `json:"tools"`
}

type tool struct {
	Name string `json:"name"`
}

type message struct {
	Content content `json:"content"`
}

// content is a plain string or a list of blocks: the API accepts both.
type content string

func (c *content) UnmarshalJSON(raw []byte) error {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		*c = content(text)
		return nil
	}
	var blocks []struct {
		Text string `json:"text"`
		// Set on a tool result, whose text is one level down.
		Content content `json:"content"`
	}
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return fmt.Errorf("message content: %w", err)
	}
	for _, block := range blocks {
		*c += content(block.Text) + block.Content
	}
	return nil
}

func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/messages", answer)
	return mux
}

func answer(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Api-Key") == "" {
		refuse(w, http.StatusUnauthorized, "authentication_error", "x-api-key header is required")
		return
	}
	var asked request
	if err := json.NewDecoder(r.Body).Decode(&asked); err != nil {
		refuse(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}
	if !asked.Stream || len(asked.Messages) == 0 {
		refuse(w, http.StatusBadRequest, "invalid_request_error", "only a streamed request with messages is answered")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	last := string(asked.Messages[len(asked.Messages)-1].Content)
	if name, input, found := toolCall(last, asked.Tools); found {
		stream(w, asked.Model, "tool_use",
			map[string]any{"type": "tool_use", "id": "toolu_dev", "name": name, "input": map[string]any{}},
			map[string]string{"type": "input_json_delta", "partial_json": input})
		return
	}
	stream(w, asked.Model, "end_turn",
		map[string]any{"type": "text", "text": ""},
		map[string]string{"type": "text_delta", "text": "You said: " + last})
}

func toolCall(text string, offered []tool) (name, input string, found bool) {
	call, isCall := strings.CutPrefix(text, "call ")
	name, input, _ = strings.Cut(call, " ")
	isOffered := slices.ContainsFunc(offered, func(t tool) bool { return t.Name == name })
	return name, input, isCall && isOffered && json.Valid([]byte(input))
}

func stream(w http.ResponseWriter, model, stopReason string, block map[string]any, delta map[string]string) {
	send(w, "message_start", map[string]any{"message": map[string]any{
		"id": "msg_dev", "type": "message", "role": "assistant", "model": model, "content": []any{},
		"usage": map[string]int{"input_tokens": 1, "output_tokens": 0},
	}})
	send(w, "content_block_start", map[string]any{"index": 0, "content_block": block})
	send(w, "content_block_delta", map[string]any{"index": 0, "delta": delta})
	send(w, "content_block_stop", map[string]any{"index": 0})
	send(w, "message_delta", map[string]any{
		"delta": map[string]string{"stop_reason": stopReason}, "usage": map[string]int{"output_tokens": 1},
	})
	send(w, "message_stop", map[string]any{})
}

func send(w http.ResponseWriter, event string, data map[string]any) {
	data["type"] = event
	encoded, _ := json.Marshal(data)
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, encoded)
}

func refuse(w http.ResponseWriter, status int, kind, reason string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "error", "error": map[string]string{"type": kind, "message": reason}})
}
