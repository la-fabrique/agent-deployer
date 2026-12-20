//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
)

// agentToken is the token the chat reads in the vault to call the agent; empty when there is none.
func agentToken(t *testing.T, agent string) string {
	t.Helper()
	got := send(t, http.MethodGet, env(t, "VAULT_URL")+"/v1/agent-tokens/"+agent, vaultToken(t), nil)
	if got.status == http.StatusNotFound {
		return ""
	}
	var secret struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if got.status != http.StatusOK {
		t.Fatalf("vault: HTTP %d %s", got.status, got.body)
	}
	got.decode(t, &secret)
	return secret.Data.Token
}

func vaultToken(t *testing.T) map[string]string {
	return map[string]string{"X-Vault-Token": env(t, "VAULT_TOKEN")}
}

// enterToolAccess writes the access of a company tool, as the IT does.
func enterToolAccess(t *testing.T, tool string, access map[string]string) {
	t.Helper()
	got := send(t, http.MethodPost, env(t, "VAULT_URL")+"/v1/company-tools/data/"+tool, vaultToken(t), map[string]any{"data": access})
	if got.status/100 != 2 {
		t.Fatalf("vault: HTTP %d %s", got.status, got.body)
	}
	t.Cleanup(func() {
		send(t, http.MethodDelete, env(t, "VAULT_URL")+"/v1/company-tools/metadata/"+tool, vaultToken(t), nil)
	})
}

type llmKey struct {
	ID    string `json:"id"`
	Value struct {
		KeyHash       string            `json:"keyHash"`
		AllowedModels []string          `json:"allowedModels"`
		Metadata      map[string]string `json:"metadata"`
	} `json:"value"`
}

// llmKeysOf lists the keys the LLM accepts for the agent: their hashes, never the keys.
func llmKeysOf(t *testing.T, agent string) []llmKey {
	t.Helper()
	var answer struct {
		Resources []llmKey `json:"resources"`
	}
	send(t, http.MethodGet, env(t, "LLM_KEY_REGISTRY_URL")+"/api/config/resources/llm.apiKey", nil, nil).decode(t, &answer)
	var keys []llmKey
	for _, key := range answer.Resources {
		if key.Value.Metadata["agent"] == agent {
			keys = append(keys, key)
		}
	}
	return keys
}

func selectLLMKeyRegistryScenario(t *testing.T, name string) {
	t.Helper()
	if got := send(t, http.MethodPut, env(t, "LLM_KEY_REGISTRY_URL")+"/scenario", nil, map[string]string{"name": name}); got.status != http.StatusOK {
		t.Fatalf("LLM key registry stand-in: HTTP %d %s", got.status, got.body)
	}
}

type registryAgent struct {
	Metadata struct {
		Annotations map[string]string `json:"annotations"`
	} `json:"metadata"`
}

// registryAgentOf is the agent as the agent registry lists it; found is false when it is not declared.
func registryAgentOf(t *testing.T, name string) (registryAgent, bool) {
	t.Helper()
	got := send(t, http.MethodGet, env(t, "AGENT_REGISTRY_URL")+"/v0/agents/"+url.PathEscape(name), bearer(publisherToken(t, "agent-registry")), nil)
	var agent registryAgent
	if got.status == http.StatusNotFound {
		return agent, false
	}
	if got.status != http.StatusOK {
		t.Fatalf("agent registry: HTTP %d %s", got.status, got.body)
	}
	got.decode(t, &agent)
	return agent, true
}

// declareForeignAgent declares an agent the factory did not publish, as a company pipeline would.
func declareForeignAgent(t *testing.T, name string) {
	t.Helper()
	document := map[string]any{
		"apiVersion": "ar.dev/v1alpha1",
		"kind":       "Agent",
		"metadata":   map[string]any{"name": name},
		"spec": map[string]any{"source": map[string]any{"endpoints": []any{
			map[string]any{"protocol": "AGUI", "port": 8084, "path": "/ag-ui"},
		}}},
	}
	registry := env(t, "AGENT_REGISTRY_URL")
	if got := send(t, http.MethodPost, registry+"/v0/apply", bearer(publisherToken(t, "agent-registry")), document); got.status != http.StatusOK || containsFailure(got.body) {
		t.Fatalf("agent registry: HTTP %d %s", got.status, got.body)
	}
	t.Cleanup(func() {
		send(t, http.MethodDelete, registry+"/v0/agents/"+name+"/latest", bearer(publisherToken(t, "agent-registry")), nil)
	})
}

func containsFailure(body []byte) bool {
	var answer struct {
		Results []struct {
			Status string `json:"status"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return true
	}
	for _, result := range answer.Results {
		if result.Status == "failed" {
			return true
		}
	}
	return false
}

// received is what the agent tells whoever holds its token it was started with.
type received struct {
	Agent         string            `json:"agent"`
	VersionDigest string            `json:"versionDigest"`
	Definition    string            `json:"definition"`
	LLMBaseURL    string            `json:"llmBaseUrl"`
	LLMKeyHash    string            `json:"llmKeyHash"`
	Environment   map[string]string `json:"environment"`
}

// callAgent calls the agent at its address on the agents network, as the chat does.
func callAgent(t *testing.T, status agentStatus, token string) (received, int) {
	t.Helper()
	if status.Endpoint == nil {
		t.Fatalf("the agent %s has no address", status.Name)
	}
	got := send(t, http.MethodGet, status.Endpoint.URL, bearer(token), nil)
	var answer received
	if got.status == http.StatusOK {
		got.decode(t, &answer)
	}
	return answer, got.status
}
