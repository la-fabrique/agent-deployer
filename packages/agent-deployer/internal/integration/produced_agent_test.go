//go:build integration

package integration

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/deployer"
)

func TestTheProducedAgentRepliesToAMessage(t *testing.T) {
	message := "How many days of leave do I have left?"

	if got := askProducedAgent(t, "another-token", message); got.status != http.StatusUnauthorized {
		t.Fatalf("the agent answers without its token: HTTP %d", got.status)
	}
	got := askProducedAgent(t, env(t, "PRODUCED_AGENT_TOKEN"), message)

	events := string(got.body)
	if got.status != http.StatusOK || !strings.Contains(events, "You said: ") || !strings.Contains(events, message) ||
		!strings.Contains(events, "RUN_FINISHED") {
		t.Fatalf("the agent does not reply: HTTP %d %s", got.status, events)
	}
}

func TestTheProducedAgentOffersTheSkillsOfItsVersionToTheLLM(t *testing.T) {
	// The LLM calls the tool only when the agent offers it, then repeats what the tool returned.
	got := askProducedAgent(t, env(t, "PRODUCED_AGENT_TOKEN"), `call read_skill {"name":"maternity-leave"}`)

	if events := string(got.body); got.status != http.StatusOK || !strings.Contains(events, "Ask for the expected date of birth") {
		t.Fatalf("the agent does not read its skill: HTTP %d %s", got.status, events)
	}
}

func TestAScriptOfTheProducedAgentRunsTheProgramsAnAgentMayCountOn(t *testing.T) {
	for _, program := range core.AgentPrograms {
		got := askProducedAgent(t, env(t, "PRODUCED_AGENT_TOKEN"), `call run_program {"program":"`+program+`"}`)

		if events := string(got.body); got.status != http.StatusOK || !strings.Contains(events, program+" runs") {
			t.Errorf("the script does not run %s: HTTP %d %s", program, got.status, events)
		}
	}
}

func TestAScriptOfTheProducedAgentSetsGitAndGhUpAndCommits(t *testing.T) {
	got := askProducedAgent(t, env(t, "PRODUCED_AGENT_TOKEN"), "call commit {}")

	if events := string(got.body); got.status != http.StatusOK || !strings.Contains(events, "committed by support-rh") {
		t.Fatalf("the script does not commit: HTTP %d %s", got.status, events)
	}
}

func TestAScriptToolRunsByItsPathOnlyAFileThatStartsAsAScript(t *testing.T) {
	name := uniqueName(t)
	status := deploy(t, name, deployment(t, "1", publishedFiles(t, name, map[string]string{
		name + ".yaml": definition, "scripts/prepare.sh": "#!/bin/sh\necho \"prepared by $(id -u)\"\n", "scripts/notes.sh": "echo prepared\n",
	})))
	folders := workspacesOf(t, name)
	if status.State != "ready" || len(folders) != 1 {
		t.Fatalf("the agent is %s (%s), its folders: %v", status.State, status.Reason, folders)
	}

	for script, want := range map[string]string{"prepare.sh": "prepared by 1000", "notes.sh": "Permission denied"} {
		got := askProducedAgent(t, env(t, "PRODUCED_AGENT_TOKEN"),
			`call run_file {"path":"`+filepath.Join(folders[0], "scripts", script)+`"}`)

		if events := string(got.body); got.status != http.StatusOK || !strings.Contains(events, want) {
			t.Errorf("%s: want %q, got HTTP %d %s", script, want, got.status, events)
		}
	}
}

func askProducedAgent(t *testing.T, token, message string) reply {
	t.Helper()
	return send(t, http.MethodPost, env(t, "PRODUCED_AGENT_URL"), bearer(token), map[string]any{
		"threadId": uniqueName(t), "runId": uniqueName(t),
		"messages": []any{map[string]any{"id": "1", "role": "user", "content": message}},
		"tools":    []any{}, "context": []any{}, "state": map[string]any{}, "forwardedProps": map[string]any{},
	})
}
