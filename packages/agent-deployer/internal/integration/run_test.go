//go:build integration

package integration

import (
	"net/http"
	"slices"
	"testing"
)

const definition = "agents:\n  root:\n    model: claude\n"

func TestTheDeployerRunsTheAgentAndOffersItInTheRegistry(t *testing.T) {
	name := uniqueName(t)
	v := publishedVersion(t, name, definition)

	status := deploy(t, name, deployment(t, "1", v))

	if status.State != "ready" || status.ServedRevision != "1" {
		t.Fatalf("the agent is %s at revision %q: %s", status.State, status.ServedRevision, status.Reason)
	}
	token := agentToken(t, name)
	agent, code := callAgent(t, status, token)
	if code != http.StatusOK {
		t.Fatalf("the agent refuses the token written in the vault: HTTP %d", code)
	}
	if agent.Agent != name || agent.Definition != definition || agent.VersionDigest != v.digest {
		t.Fatalf("the agent does not run the published version: %+v", agent)
	}
	if _, code := callAgent(t, status, "another-token"); code != http.StatusUnauthorized {
		t.Fatalf("the agent answers without its token: HTTP %d", code)
	}
	listed, found := registryAgentOf(t, name)
	if !found || listed.Metadata.Annotations["la-fabrique.github.io/published-by"] != "factory" ||
		listed.Metadata.Annotations["la-fabrique.github.io/groups"] != "human-resources" {
		t.Fatalf("the registry does not offer the agent to human-resources: %+v", listed)
	}
}

func TestTheImageAndTheEntryAnEarlierCallerSendsAreIgnored(t *testing.T) {
	name := uniqueName(t)
	request := deployment(t, "1", publishedVersion(t, name, definition))
	request["engine"] = map[string]any{"image": "produced-agent.dev.internal/no-such-image:1"}
	request["entry"] = map[string]any{"protocol": "ag-ui", "port": 9999, "path": "/elsewhere"}

	status := deploy(t, name, request)

	if status.State != "ready" {
		t.Fatalf("the agent is %s: %s", status.State, status.Reason)
	}
	if agent, code := callAgent(t, status, agentToken(t, name)); code != http.StatusOK || agent.Agent != name {
		t.Fatalf("the agent does not answer: HTTP %d, %+v", code, agent)
	}
}

func TestTheAgentCallsTheLLMWithAKeyOfItsOwnLimitedToItsModels(t *testing.T) {
	name := uniqueName(t)
	status := deploy(t, name, deployment(t, "1", publishedVersion(t, name, definition)))

	agent, _ := callAgent(t, status, agentToken(t, name))
	keys := llmKeysOf(t, name)
	if len(keys) != 1 || keys[0].Value.KeyHash != agent.LLMKeyHash || !slices.Equal(keys[0].Value.AllowedModels, []string{"claude-sonnet-4-0"}) {
		t.Fatalf("the LLM key registry does not hold the agent's key for its models: %+v, agent %s", keys, agent.LLMKeyHash)
	}
	if agent.LLMBaseURL == "" {
		t.Fatal("the agent is not given the LLM's address")
	}
}

func TestTheSameRevisionKeepsTheAgentAsItRuns(t *testing.T) {
	name := uniqueName(t)
	request := deployment(t, "1", publishedVersion(t, name, definition))
	deploy(t, name, request)
	token := agentToken(t, name)

	again := deploy(t, name, request)

	if again.State != "ready" || agentToken(t, name) != token {
		t.Fatalf("the agent was started again: %s, token changed: %t", again.State, agentToken(t, name) != token)
	}
}

func TestANewRevisionReplacesTheAgentAndRevokesItsPreviousKey(t *testing.T) {
	name := uniqueName(t)
	deploy(t, name, deployment(t, "1", publishedVersion(t, name, definition)))
	previous := agentToken(t, name)
	changed := definition + "# changed\n"

	status := deploy(t, name, deployment(t, "2", publishedVersion(t, name, changed)))

	agent, code := callAgent(t, status, agentToken(t, name))
	if status.ServedRevision != "2" || code != http.StatusOK || agent.Definition != changed {
		t.Fatalf("the new version does not answer: revision %q, HTTP %d, %q", status.ServedRevision, code, agent.Definition)
	}
	if agentToken(t, name) == previous {
		t.Fatal("the new agent kept the previous token")
	}
	if keys := llmKeysOf(t, name); len(keys) != 1 || keys[0].Value.KeyHash != agent.LLMKeyHash {
		t.Fatalf("the previous LLM key is not revoked: %+v", keys)
	}
	if left := workspacesOf(t, name); len(left) != 1 {
		t.Fatalf("the files of the previous version are not removed: %v", left)
	}
}

func TestAnAgentThatDoesNotStartLeavesNothingBehind(t *testing.T) {
	name := uniqueName(t)
	// A version without the agent's definition: the agent stops at once.
	status := deploy(t, name, deployment(t, "1", publishedFiles(t, name, map[string]string{"AGENTS.md": "Answer in French.\n"})))

	if status.State != "failed" || status.Reason == "" {
		t.Fatalf("the agent is %s, reason %q", status.State, status.Reason)
	}
	assertNothingLeft(t, name)
}

func TestThePreviousAgentAnswersAgainWhenANewRevisionDoesNotStart(t *testing.T) {
	name := uniqueName(t)
	first := deployment(t, "1", publishedVersion(t, name, definition))
	deploy(t, name, first)

	// A version without the agent's definition: the agent stops at once.
	status := deploy(t, name, deployment(t, "2", publishedFiles(t, name, map[string]string{"AGENTS.md": "Answer in French.\n"})))

	if status.State != "failed" || status.ServedRevision != "1" {
		t.Fatalf("the agent is %s at revision %q: %s", status.State, status.ServedRevision, status.Reason)
	}
	keys := llmKeysOf(t, name)
	if left := workspacesOf(t, name); len(keys) != 1 || len(left) != 1 {
		t.Fatalf("want one key and one workspace, got %+v and %v", keys, left)
	}
	if _, found := registryAgentOf(t, name); !found {
		t.Fatal("the registry no longer offers the agent")
	}
	again := deploy(t, name, first)
	agent, code := callAgent(t, again, agentToken(t, name))
	if again.State != "ready" || code != http.StatusOK || agent.LLMKeyHash != keys[0].Value.KeyHash {
		t.Fatalf("the previous agent does not answer with its token and key: %s, HTTP %d", again.State, code)
	}
}

func TestTheAgentDoesNotStartWhenTheLLMKeyRegistryRefusesItsKey(t *testing.T) {
	name := uniqueName(t)
	selectLLMKeyRegistryScenario(t, "read-only")
	t.Cleanup(func() { selectLLMKeyRegistryScenario(t, "dev") })

	status := deploy(t, name, deployment(t, "1", publishedVersion(t, name, definition)))

	if status.State != "failed" {
		t.Fatalf("the agent is %s without a key the LLM accepts", status.State)
	}
	assertNothingLeft(t, name)
}

func TestRemovingTheAgentWithdrawsItAndErasesItsSecrets(t *testing.T) {
	name := uniqueName(t)
	deploy(t, name, deployment(t, "1", publishedVersion(t, name, definition)))

	if got := deployer(t, http.MethodDelete, "/agents/"+name, nil); got.status != http.StatusNoContent {
		t.Fatalf("DELETE: HTTP %d %s", got.status, got.body)
	}

	if got := deployer(t, http.MethodGet, "/agents/"+name, nil); got.status != http.StatusNotFound {
		t.Fatalf("the deployer still runs the agent: HTTP %d", got.status)
	}
	assertNothingLeft(t, name)
	if got := deployer(t, http.MethodDelete, "/agents/"+name, nil); got.status != http.StatusNoContent {
		t.Fatalf("removing an agent that is not there: HTTP %d", got.status)
	}
}

func TestTheAgentStartsWithTheAccessOfItsCompanyToolsOnly(t *testing.T) {
	name, tool, other := uniqueName(t), uniqueName(t), uniqueName(t)
	enterToolAccess(t, tool, map[string]string{"PAYROLL_KEY_RO": "payroll-key", "PAYROLL_API_URL": "http://payroll.dev.internal"})
	enterToolAccess(t, other, map[string]string{"CALENDAR_KEY": "calendar-key"})

	status := deploy(t, name, deployment(t, "1", publishedVersion(t, name, definition), tool))

	agent, _ := callAgent(t, status, agentToken(t, name))
	if agent.Environment["PAYROLL_KEY_RO"] != "payroll-key" || agent.Environment["PAYROLL_API_URL"] != "http://payroll.dev.internal" {
		t.Fatalf("the agent lacks the access of its tool: %v", agent.Environment)
	}
	if _, given := agent.Environment["CALENDAR_KEY"]; given {
		t.Fatal("the agent holds the access of a tool it does not use")
	}
}

func TestTheAgentIsGivenTheCollectorOfTheInstallation(t *testing.T) {
	name := uniqueName(t)

	status := deploy(t, name, deployment(t, "1", publishedVersion(t, name, definition)))

	agent, _ := callAgent(t, status, agentToken(t, name))
	if got := agent.Environment["OTEL_EXPORTER_OTLP_ENDPOINT"]; got != env(t, "AGENTS_OTLP_ENDPOINT") {
		t.Fatalf("the agent sends its traces to %q", got)
	}
}

// assertNothingLeft checks that no container, token, LLM key, registry declaration or file of the agent remains.
func assertNothingLeft(t *testing.T, name string) {
	t.Helper()
	if token := agentToken(t, name); token != "" {
		t.Error("the agent's token stays in the vault")
	}
	if keys := llmKeysOf(t, name); len(keys) != 0 {
		t.Errorf("the agent's LLM keys stay declared: %+v", keys)
	}
	if _, found := registryAgentOf(t, name); found {
		t.Error("the registry still offers the agent")
	}
	if left := workspacesOf(t, name); len(left) != 0 {
		t.Errorf("the agent's files stay on the volume: %v", left)
	}
	var list struct {
		Agents []agentStatus `json:"agents"`
	}
	deployer(t, http.MethodGet, "/agents", nil).decode(t, &list)
	for _, agent := range list.Agents {
		if agent.Name == name && agent.State == "ready" {
			t.Error("the agent still runs")
		}
	}
}
