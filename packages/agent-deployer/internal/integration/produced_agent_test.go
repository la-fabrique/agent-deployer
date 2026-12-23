//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"
)

func TestTheProducedAgentRepliesToAMessage(t *testing.T) {
	url, token := env(t, "PRODUCED_AGENT_URL"), env(t, "PRODUCED_AGENT_TOKEN")
	message := "How many days of leave do I have left?"
	run := map[string]any{
		"threadId": uniqueName(t), "runId": uniqueName(t),
		"messages": []any{map[string]any{"id": "1", "role": "user", "content": message}},
		"tools":    []any{}, "context": []any{}, "state": map[string]any{}, "forwardedProps": map[string]any{},
	}

	if got := send(t, http.MethodPost, url, bearer("another-token"), run); got.status != http.StatusUnauthorized {
		t.Fatalf("the agent answers without its token: HTTP %d", got.status)
	}
	got := send(t, http.MethodPost, url, bearer(token), run)

	events := string(got.body)
	if got.status != http.StatusOK || !strings.Contains(events, "You said: ") || !strings.Contains(events, message) ||
		!strings.Contains(events, "RUN_FINISHED") {
		t.Fatalf("the agent does not reply: HTTP %d %s", got.status, events)
	}
}
