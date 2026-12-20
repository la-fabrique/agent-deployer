// Package agent stands in for a published agent: it is started as the deployer starts any agent, and tells whoever
// holds its token what it was started with. It never calls an LLM nor a tool.
package agent

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Received is what the deployer gave the agent. The LLM key is shown by its hash only, the form the LLM key registry
// knows it by.
type Received struct {
	Agent         string            `json:"agent"`
	VersionDigest string            `json:"versionDigest"`
	Definition    string            `json:"definition"`
	LLMBaseURL    string            `json:"llmBaseUrl"`
	LLMKeyHash    string            `json:"llmKeyHash"`
	Environment   map[string]string `json:"environment"`
}

// The variables the deployer sets for every agent: Environment holds the others, such as the access of the tools.
var platformVariables = map[string]bool{
	"AGENT_NAME": true, "VERSION_DIGEST": true, "AGUI_TOKEN": true, "ANTHROPIC_API_KEY": true, "ANTHROPIC_BASE_URL": true,
}

// Load fails when the published version holds no definition of the agent, as a produced agent would.
func Load(definitions string, environ []string) (Received, string, error) {
	env := map[string]string{}
	for _, entry := range environ {
		if name, value, found := strings.Cut(entry, "="); found {
			env[name] = value
		}
	}
	if env["AGUI_TOKEN"] == "" {
		return Received{}, "", fmt.Errorf("AGUI_TOKEN is not set")
	}
	definition, err := os.ReadFile(filepath.Join(definitions, filepath.Base(env["AGENT_NAME"])+".yaml"))
	if err != nil {
		return Received{}, "", fmt.Errorf("read the definition: %w", err)
	}
	received := Received{
		Agent:         env["AGENT_NAME"],
		VersionDigest: env["VERSION_DIGEST"],
		Definition:    string(definition),
		LLMBaseURL:    env["ANTHROPIC_BASE_URL"],
		LLMKeyHash:    hashOf(env["ANTHROPIC_API_KEY"]),
		Environment:   map[string]string{},
	}
	for name, value := range env {
		if !platformVariables[name] {
			received.Environment[name] = value
		}
	}
	return received, env["AGUI_TOKEN"], nil
}

func hashOf(key string) string {
	if key == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(key))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Handler requires the agent's token on every route, as a produced agent does.
func Handler(received Received, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		given, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(given), []byte(token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(received)
	})
}
