// Package messages stands in for the company's LLM: it speaks the streamed Anthropic Messages API and repeats the last
// message it is sent, so that a caller recognizes the answer to its own message.
package messages

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type request struct {
	Model    string    `json:"model"`
	Stream   bool      `json:"stream"`
	Messages []message `json:"messages"`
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
	}
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return fmt.Errorf("message content: %w", err)
	}
	for _, block := range blocks {
		*c += content(block.Text)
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
	stream(w, asked.Model, "You said: "+string(asked.Messages[len(asked.Messages)-1].Content))
}

func stream(w http.ResponseWriter, model, text string) {
	send(w, "message_start", map[string]any{"message": map[string]any{
		"id": "msg_dev", "type": "message", "role": "assistant", "model": model, "content": []any{},
		"usage": map[string]int{"input_tokens": 1, "output_tokens": 0},
	}})
	send(w, "content_block_start", map[string]any{"index": 0, "content_block": map[string]string{"type": "text", "text": ""}})
	send(w, "content_block_delta", map[string]any{"index": 0, "delta": map[string]string{"type": "text_delta", "text": text}})
	send(w, "content_block_stop", map[string]any{"index": 0})
	send(w, "message_delta", map[string]any{
		"delta": map[string]string{"stop_reason": "end_turn"}, "usage": map[string]int{"output_tokens": 1},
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
