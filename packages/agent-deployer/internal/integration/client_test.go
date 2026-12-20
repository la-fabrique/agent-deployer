//go:build integration

// Package integration runs the deployer's contract against the running development stack, as the factory calls it:
// each test publishes its own agents, under a unique name, and removes them.
package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func env(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	if value == "" {
		t.Fatalf("%s is not set: the integration tests run with npm run stack:verify", name)
	}
	return value
}

// token is a token of the development realm for the given audience, from the form fields of the grant.
func token(t *testing.T, scope string, grant url.Values) string {
	t.Helper()
	grant.Set("scope", scope)
	response, err := http.PostForm(env(t, "KEYCLOAK_TOKEN_URL"), grant)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var answer struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&answer); err != nil || answer.AccessToken == "" {
		t.Fatalf("Keycloak: no token for %s (HTTP %d)", scope, response.StatusCode)
	}
	return answer.AccessToken
}

// publisherToken is what the factory, or a company pipeline, calls the deployer and the registry with.
func publisherToken(t *testing.T, scope string) string {
	return token(t, scope, url.Values{"grant_type": {"client_credentials"}, "client_id": {"agent-publisher"}, "client_secret": {"agent-publisher-dev-secret"}})
}

// itToken is the token of Jean, of the IT: he has the resource-admin role, not agent-publisher.
func itToken(t *testing.T, scope string) string {
	return token(t, scope, url.Values{"grant_type": {"password"}, "client_id": {"company-tools-cli"}, "username": {"jean"}, "password": {"jean"}})
}

type reply struct {
	status int
	body   []byte
}

func (r reply) decode(t *testing.T, into any) {
	t.Helper()
	if err := json.Unmarshal(r.body, into); err != nil {
		t.Fatalf("unreadable answer %q: %v", r.body, err)
	}
}

// headers are added as they are: Authorization for the platform's services, X-Vault-Token for the vault.
func send(t *testing.T, method, target string, headers map[string]string, body any) reply {
	t.Helper()
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		payload = bytes.NewReader(encoded)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, method, target, payload)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, target, err)
	}
	defer response.Body.Close()
	read, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return reply{status: response.StatusCode, body: read}
}

func deployer(t *testing.T, method, path string, body any) reply {
	t.Helper()
	return send(t, method, env(t, "AGENT_DEPLOYER_URL")+path, bearer(publisherToken(t, "agent-deployer")), body)
}

// uniqueName keeps each test apart from the others and from a previous run on the same stack.
func uniqueName(t *testing.T) string {
	t.Helper()
	return "it-" + strings.ToLower(rand.Text()[:10])
}

// version is one published version of an agent's workspace, as the factory freezes it on the definitions volume.
type version struct {
	reference string
	digest    string
}

// publishedVersion writes the version the factory would copy; without a definition, the agent cannot start.
func publishedVersion(t *testing.T, agent, definition string) version {
	t.Helper()
	sum := sha256.Sum256([]byte(agent + definition))
	v := version{reference: agent, digest: "sha256:" + hex.EncodeToString(sum[:])}
	folder := filepath.Join(env(t, "DEFINITIONS_DIR"), ".versions", v.reference, strings.TrimPrefix(v.digest, "sha256:"))
	// Readable by the agent's user, who is not the tests'.
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if definition != "" {
		if err := os.WriteFile(filepath.Join(folder, agent+".yaml"), []byte(definition), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return v
}

// deployment is the request the factory sends for the agent at this version.
func deployment(t *testing.T, revision string, v version, tools ...string) map[string]any {
	t.Helper()
	return map[string]any{
		"revision": revision,
		"engine":   map[string]any{"image": env(t, "AGENT_IMAGE")},
		"package":  map[string]any{"reference": v.reference, "digest": v.digest},
		"entry":    map[string]any{"protocol": "ag-ui", "port": 8084, "path": "/ag-ui"},
		"auth":     map[string]any{"mode": "static"},
		"groups":   []string{"human-resources"},
		"llm":      map[string]any{"provider": "anthropic", "models": []string{"claude-sonnet-4-0"}},
		"tools":    tools,
	}
}

type agentStatus struct {
	Name           string `json:"name"`
	State          string `json:"state"`
	Reason         string `json:"reason"`
	ServedRevision string `json:"servedRevision"`
	Endpoint       *struct {
		URL string `json:"url"`
	} `json:"endpoint"`
}

// deploy publishes the agent and waits until the deployer tells it ready or failed; the agent is removed after the test.
func deploy(t *testing.T, name string, request map[string]any) agentStatus {
	t.Helper()
	t.Cleanup(func() { deployer(t, http.MethodDelete, "/agents/"+name, nil) })
	accepted := deployer(t, http.MethodPut, "/agents/"+name, request)
	if accepted.status != http.StatusAccepted {
		t.Fatalf("PUT /agents/%s: HTTP %d %s", name, accepted.status, accepted.body)
	}
	return settled(t, name)
}

func settled(t *testing.T, name string) agentStatus {
	t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		var status agentStatus
		got := deployer(t, http.MethodGet, "/agents/"+name, nil)
		if got.status == http.StatusOK {
			got.decode(t, &status)
			if status.State != "starting" {
				return status
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("the agent %s is still starting", name)
	return agentStatus{}
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}
