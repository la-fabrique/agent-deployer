package deployer

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

type fixture struct {
	deployer *Deployer
	runtime  *fakeRuntime
	catalog  *fakeCatalog
	vault    *fakeVault
	keys     *fakeKeys
	versions *fakeVersions
}

func newFixture() fixture {
	f := fixture{
		runtime:  &fakeRuntime{running: map[string]Instance{}, stopped: map[string]Instance{}, prepared: map[string][]File{}},
		catalog:  &fakeCatalog{owners: map[string]Owner{}},
		vault:    &fakeVault{tokens: map[string]string{}, access: map[string]map[string]string{}},
		keys:     &fakeKeys{keys: map[string]string{}},
		versions: &fakeVersions{},
	}
	f.deployer = New(Systems{Runtime: f.runtime, Catalog: f.catalog, Versions: f.versions}, NewSecrets(f.vault, f.keys), Config{AgentImage: "produced-agent:dev", LLMBaseURL: "http://llm:8080", DeployTimeout: time.Minute})
	return f
}

func supportRh(revision string) Deployment {
	return Deployment{
		Name: "support-rh", Revision: revision,
		Package: Package{Reference: "support-rh", Digest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		Groups:  []string{"human-resources"},
		LLM:     LLM{Provider: "anthropic", Models: []string{"claude-haiku-5-5"}},
		Tools:   []string{"rh-documents"},
	}
}

func (f fixture) deployAndWait(t *testing.T, deployment Deployment) Status {
	t.Helper()
	if _, err := f.deployer.Deploy(context.Background(), deployment); err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	for range 200 {
		status, err := f.deployer.Status(context.Background(), deployment.Name)
		if err != nil {
			t.Fatalf("Status: %v", err)
		}
		if status != nil && status.State != Starting {
			return *status
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the agent is still starting")
	return Status{}
}

func TestRunsTheAgentWithItsSecretsThenOffersItInTheChat(t *testing.T) {
	f := newFixture()

	status := f.deployAndWait(t, supportRh("r1"))

	if status.State != Ready || status.ServedRevision != "r1" {
		t.Fatalf("status = %+v, want ready at r1", status)
	}
	env := f.runtime.started[0].Env
	if env["AGUI_TOKEN"] != f.vault.tokens["support-rh"] || env["ANTHROPIC_API_KEY"] == "" || env["ANTHROPIC_BASE_URL"] != "http://llm:8080" {
		t.Errorf("env = %v: the agent must get the vault's token, its own key and the LLM's address", env)
	}
	declared := f.catalog.declared[0]
	if declared.Endpoint.Host != "agent-support-rh" || !slices.Equal(declared.Groups, []string{"human-resources"}) {
		t.Errorf("declared = %+v", declared)
	}
}

func TestKeepsTheRunningAgentWhenTheRevisionIsUnchanged(t *testing.T) {
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))
	token := f.vault.tokens["support-rh"]

	f.deployAndWait(t, supportRh("r1"))

	if len(f.runtime.started) != 1 || f.vault.tokens["support-rh"] != token {
		t.Errorf("started %d times, token changed: %v; want one start and the same token", len(f.runtime.started), f.vault.tokens["support-rh"] != token)
	}
	if len(f.catalog.declared) != 2 {
		t.Errorf("declared %d times, want the declaration renewed", len(f.catalog.declared))
	}
}

func TestANewRevisionRevokesThePreviousKeyOnceTheAgentAnswers(t *testing.T) {
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))

	f.deployAndWait(t, supportRh("r2"))

	if ids, _ := f.keys.IDsOf(context.Background(), "support-rh"); len(ids) != 1 {
		t.Errorf("keys of the agent = %v, want only the new one", ids)
	}
}

func TestAnAgentThatDoesNotStartLeavesNothingBehind(t *testing.T) {
	f := newFixture()
	f.runtime.failStart = errors.New("the agent's container stopped while starting")

	status := f.deployAndWait(t, supportRh("r1"))

	if status.State != Failed || status.Reason == "" {
		t.Fatalf("status = %+v, want failed with its reason", status)
	}
	if len(f.vault.tokens) != 0 || len(f.keys.keys) != 0 || len(f.catalog.declared) != 0 {
		t.Errorf("left behind: tokens %v, keys %v, declared %v", f.vault.tokens, f.keys.keys, f.catalog.declared)
	}
}

func TestNeverRunsAnAgentTheFactoryDidNotPublish(t *testing.T) {
	f := newFixture()
	f.catalog.owners["support-rh"] = Other

	_, err := f.deployer.Deploy(context.Background(), supportRh("r1"))

	if !errors.Is(err, ErrNotOurs) {
		t.Fatalf("err = %v, want ErrNotOurs", err)
	}
	if err := f.deployer.Remove(context.Background(), "support-rh"); !errors.Is(err, ErrNotOurs) {
		t.Errorf("Remove: err = %v, want ErrNotOurs", err)
	}
}

func TestRefusesAnAgentThatRequiresAMissingGuarantee(t *testing.T) {
	f := newFixture()
	deployment := supportRh("r1")
	deployment.RequiredGuarantees = []string{"limitedEgress"}

	if _, err := f.deployer.Deploy(context.Background(), deployment); !errors.Is(err, ErrGuarantee) {
		t.Fatalf("err = %v, want ErrGuarantee", err)
	}
}

func TestRefusesAnAgentThatNeedsAProgramItsImageDoesNotHold(t *testing.T) {
	f := newFixture()
	deployment := supportRh("r1")
	deployment.Programs = []string{"git", "mvn"}

	_, err := f.deployer.Deploy(context.Background(), deployment)
	if !errors.Is(err, ErrProgram) || !strings.Contains(err.Error(), `["mvn"]`) {
		t.Fatalf("err = %v, want ErrProgram naming mvn alone", err)
	}
	deployment.Programs = []string{"git", "gh", "python3"}
	if _, err := f.deployer.Deploy(context.Background(), deployment); err != nil {
		t.Fatalf("an agent that needs programs of its image is refused: %v", err)
	}
}

func TestRefusesAWorkspaceReferenceOutsideItsFolder(t *testing.T) {
	f := newFixture()
	deployment := supportRh("r1")
	deployment.Package.Reference = "../conges-paie"

	if _, err := f.deployer.Deploy(context.Background(), deployment); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
}

func TestRefusesADigestThatIsNotOne(t *testing.T) {
	f := newFixture()
	deployment := supportRh("r1")
	deployment.Package.Digest = "../../conges-paie"

	if _, err := f.deployer.Deploy(context.Background(), deployment); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
}

func TestRemovingTheAgentStopsItAndErasesItsSecrets(t *testing.T) {
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))

	if err := f.deployer.Remove(context.Background(), "support-rh"); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	status, _ := f.deployer.Status(context.Background(), "support-rh")
	if status != nil || len(f.vault.tokens) != 0 || len(f.keys.keys) != 0 || f.catalog.owners["support-rh"] != NoOne {
		t.Errorf("status %v, tokens %v, keys %v, owner %v: want nothing left", status, f.vault.tokens, f.keys.keys, f.catalog.owners["support-rh"])
	}
}

func TestARepublicationThatCannotStartLeavesTheRunningAgentAsItWas(t *testing.T) {
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))
	token := f.vault.tokens["support-rh"]
	f.runtime.failPrepare = errors.New("pull produced-agent:dev: registry unreachable")

	status := f.deployAndWait(t, supportRh("r2"))

	if status.State != Failed || status.ServedRevision != "r1" {
		t.Fatalf("status = %+v, want failed with r1 still served", status)
	}
	if f.vault.tokens["support-rh"] != token || f.catalog.owners["support-rh"] != Factory || len(f.keys.keys) != 1 {
		t.Errorf("token changed %v, owner %v, keys %v: want the running agent untouched", f.vault.tokens["support-rh"] != token, f.catalog.owners["support-rh"], f.keys.keys)
	}
}

func TestADeclarationThatIsNotRenewedKeepsTheRunningAgent(t *testing.T) {
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))
	f.catalog.failDeclare = errors.New("the agent registry refused the Agent")

	status := f.deployAndWait(t, supportRh("r1"))

	if status.State != Failed || status.ServedRevision != "r1" {
		t.Fatalf("status = %+v, want the failure reported with r1 still served", status)
	}
	if len(f.vault.tokens) != 1 || len(f.keys.keys) != 1 {
		t.Errorf("tokens %v, keys %v: want the running agent's secrets kept", f.vault.tokens, f.keys.keys)
	}
}

func TestAPreviousKeyThatIsNotRevokedDoesNotFailTheRunningAgent(t *testing.T) {
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))
	f.keys.failRevoke = errors.New("LLM key registry refused the call (HTTP 500)")

	status := f.deployAndWait(t, supportRh("r2"))

	if status.State != Ready || status.ServedRevision != "r2" {
		t.Fatalf("status = %+v, want ready at r2", status)
	}
}

func TestRemovingAnAgentThatIsStartingKeepsItFromComingBack(t *testing.T) {
	f := newFixture()
	preparing := make(chan struct{})
	f.runtime.preparing = preparing
	if _, err := f.deployer.Deploy(context.Background(), supportRh("r1")); err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	<-preparing

	if err := f.deployer.Remove(context.Background(), "support-rh"); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	status, _ := f.deployer.Status(context.Background(), "support-rh")
	if status != nil || len(f.runtime.started) != 0 || len(f.vault.tokens) != 0 || len(f.keys.keys) != 0 {
		t.Errorf("status %v, starts %d, tokens %v, keys %v: want nothing started nor left", status, len(f.runtime.started), f.vault.tokens, f.keys.keys)
	}
}

func TestANewerRequestReplacesTheOneInProgressAndReportsItsOwnResult(t *testing.T) {
	f := newFixture()
	preparing := make(chan struct{})
	f.runtime.preparing = preparing
	if _, err := f.deployer.Deploy(context.Background(), supportRh("r1")); err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	<-preparing

	status := f.deployAndWait(t, supportRh("r2"))

	if status.State != Ready || status.ServedRevision != "r2" {
		t.Fatalf("status = %+v, want ready at r2, not the failure of the replaced request", status)
	}
	if len(f.runtime.started) != 1 || f.runtime.started[0].Revision != "r2" {
		t.Errorf("started = %+v, want r2 only", f.runtime.started)
	}
}

func TestTheSameRequestAgainWhileStartingStartsNothingNew(t *testing.T) {
	f := newFixture()
	preparing := make(chan struct{})
	f.runtime.preparing = preparing
	if _, err := f.deployer.Deploy(context.Background(), supportRh("r1")); err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	<-preparing

	status, err := f.deployer.Deploy(context.Background(), supportRh("r1"))

	if err != nil || status.State != Starting {
		t.Fatalf("status = %+v, err %v, want the start in progress", status, err)
	}
	if err := f.deployer.Remove(context.Background(), "support-rh"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
}

func TestAStartStoppedByItsDeadlineStillLeavesNothingBehind(t *testing.T) {
	f := newFixture()
	f.deployer.config.DeployTimeout = 20 * time.Millisecond
	f.runtime.startHangs = true

	status := f.deployAndWait(t, supportRh("r1"))

	if status.State != Failed {
		t.Fatalf("status = %+v, want failed", status)
	}
	if len(f.vault.tokens) != 0 || len(f.keys.keys) != 0 {
		t.Errorf("left behind after the deadline: tokens %v, keys %v", f.vault.tokens, f.keys.keys)
	}
}
