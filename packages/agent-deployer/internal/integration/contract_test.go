//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"
)

func TestOnlyAPublisherCallsTheDeployer(t *testing.T) {
	agents := env(t, "AGENT_DEPLOYER_URL") + "/agents"
	cases := []struct {
		caller  string
		headers map[string]string
		status  int
	}{
		{"no token", nil, http.StatusUnauthorized},
		{"a publisher token for another audience", bearer(publisherToken(t, "agent-registry")), http.StatusUnauthorized},
		{"Jean of the IT, without the agent-publisher role", bearer(itToken(t, "agent-deployer")), http.StatusForbidden},
		{"a publisher", bearer(publisherToken(t, "agent-deployer")), http.StatusOK},
	}
	for _, c := range cases {
		if got := send(t, http.MethodGet, agents, c.headers, nil); got.status != c.status {
			t.Errorf("%s: HTTP %d, expected %d", c.caller, got.status, c.status)
		}
	}
}

func TestTheDeployerTellsTheGuaranteesItKeeps(t *testing.T) {
	var guarantees struct {
		Runtime            string `json:"runtime"`
		Isolation          string `json:"isolation"`
		SecretOutsideAgent bool   `json:"secretOutsideAgent"`
		LimitedEgress      bool   `json:"limitedEgress"`
	}
	deployer(t, http.MethodGet, "/guarantees", nil).decode(t, &guarantees)
	if guarantees.Runtime != "docker" || guarantees.Isolation != "container" || guarantees.SecretOutsideAgent || guarantees.LimitedEgress {
		t.Fatalf("guarantees: %+v", guarantees)
	}
}

func TestAnAgentRequiringAGuaranteeTheDeployerDoesNotKeepIsRefused(t *testing.T) {
	name := uniqueName(t)
	request := deployment(t, "1", publishedVersion(t, name, definition))
	request["requiredGuarantees"] = []string{"limitedEgress"}

	if got := deployer(t, http.MethodPut, "/agents/"+name, request); got.status != http.StatusConflict {
		t.Fatalf("HTTP %d %s", got.status, got.body)
	}
}

func TestAnAgentThatNeedsAProgramTheDeployerDoesNotGiveIsRefused(t *testing.T) {
	name := uniqueName(t)
	request := deployment(t, "1", publishedVersion(t, name, definition))
	request["needs"] = map[string]any{"programs": []string{"git", "mvn"}}

	got := deployer(t, http.MethodPut, "/agents/"+name, request)
	if got.status != http.StatusConflict || !strings.Contains(string(got.body), "mvn") {
		t.Fatalf("HTTP %d %s", got.status, got.body)
	}
	if got := deployer(t, http.MethodGet, "/agents/"+name, nil); got.status != http.StatusNotFound {
		t.Fatalf("the refused agent has a state: HTTP %d %s", got.status, got.body)
	}
}

func TestAVersionOutsideThePublishedOnesIsRefused(t *testing.T) {
	name := uniqueName(t)
	request := deployment(t, "1", version{reference: name, digest: "sha256:../../" + name})

	if got := deployer(t, http.MethodPut, "/agents/"+name, request); got.status != http.StatusUnprocessableEntity {
		t.Fatalf("HTTP %d %s", got.status, got.body)
	}
}

func TestAnAgentTheFactoryDidNotPublishIsNeverReplacedNorRemoved(t *testing.T) {
	name := uniqueName(t)
	declareForeignAgent(t, name)

	if got := deployer(t, http.MethodPut, "/agents/"+name, deployment(t, "1", publishedVersion(t, name, definition))); got.status != http.StatusConflict {
		t.Fatalf("PUT: HTTP %d %s", got.status, got.body)
	}
	if got := deployer(t, http.MethodDelete, "/agents/"+name, nil); got.status != http.StatusConflict {
		t.Fatalf("DELETE: HTTP %d %s", got.status, got.body)
	}
	if _, found := registryAgentOf(t, name); !found {
		t.Fatal("the registry no longer holds the agent")
	}
}
