package deployer

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func runningOnThePreviousImage(t *testing.T) fixture {
	t.Helper()
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))
	f.deployer.config.AgentImage = "produced-agent:next"
	return f
}

func regrouped(revision string) Deployment {
	deployment := supportRh(revision)
	deployment.Groups = []string{"managers"}
	deployment.Tools = nil
	return deployment
}

func (f fixture) assertPreviousAgentServes(t *testing.T, status Status, token string) {
	t.Helper()
	if status.State != Failed || status.ServedRevision != "r1" {
		t.Errorf("status = %+v, want failed with r1 still served", status)
	}
	if image := f.runtime.running["support-rh"].Image; image != "produced-agent:dev" {
		t.Errorf("the agent runs from %q, want its previous image", image)
	}
	if f.vault.tokens["support-rh"] != token || token == "" {
		t.Error("want the vault to hold the token the previous agent accepts")
	}
	if len(f.keys.keys) != 1 || f.catalog.owners["support-rh"] != Factory || len(f.runtime.prepared) != 1 {
		t.Errorf("keys %v, owner %v, workspaces %v: want those of the previous agent only", f.keys.keys, f.catalog.owners["support-rh"], f.runtime.prepared)
	}
}

func (f fixture) lastGroups() []string { return f.catalog.declared[len(f.catalog.declared)-1].Groups }

func TestThePreviousAgentComesBackWhenItsReplacementFails(t *testing.T) {
	for name, fail := range map[string]func(fixture){
		"the new one does not start":  func(f fixture) { f.runtime.failStart = errors.New("stopped while starting") },
		"the registry refuses it":     func(f fixture) { f.catalog.failDeclare = errors.New("registry unreachable") },
		"the vault refuses its token": func(f fixture) { f.vault.failWrite = errors.New("permission denied") },
	} {
		t.Run(name, func(t *testing.T) {
			f := runningOnThePreviousImage(t)
			token := f.vault.tokens["support-rh"]
			fail(f)

			status := f.deployAndWait(t, supportRh("r2"))

			f.assertPreviousAgentServes(t, status, token)
		})
	}
}

func TestAPreviousAgentThatCannotComeBackIsRemovedEntirely(t *testing.T) {
	f := runningOnThePreviousImage(t)
	f.runtime.failStart = errors.New("stopped while starting")
	f.runtime.failRestore = errors.New("docker engine unreachable")

	status := f.deployAndWait(t, supportRh("r1"))

	if status.State != Failed || status.ServedRevision != "" {
		t.Errorf("status = %+v, want failed with nothing served", status)
	}
	if len(f.vault.tokens) != 0 || len(f.keys.keys) != 0 || f.catalog.owners["support-rh"] != NoOne {
		t.Errorf("left behind: tokens %v, keys %v, owner %v", f.vault.tokens, f.keys.keys, f.catalog.owners["support-rh"])
	}
}

func TestNewGroupsAreDeclaredWhenTheMoveToTheNewImageFails(t *testing.T) {
	for name, test := range map[string]struct {
		fail   func(fixture)
		starts int
	}{
		"image not pulled":     {func(f fixture) { f.runtime.failPrepare = errors.New("registry unreachable") }, 1},
		"LLM key refused":      {func(f fixture) { f.keys.failDeclare = errors.New("read-only") }, 1},
		"vault out of reach":   {func(f fixture) { f.vault.unreachable = errors.New("vault unreachable") }, 1},
		"token refused":        {func(f fixture) { f.vault.failWrite = errors.New("permission denied") }, 2},
		"agent does not start": {func(f fixture) { f.runtime.failStart = errors.New("stopped while starting") }, 2},
	} {
		t.Run(name, func(t *testing.T) {
			f := runningOnThePreviousImage(t)
			token := f.vault.tokens["support-rh"]
			test.fail(f)

			status := f.deployAndWait(t, regrouped("r1"))

			if !slices.Equal(f.lastGroups(), []string{"managers"}) {
				t.Errorf("declared groups = %v, want the new ones", f.lastGroups())
			}
			if len(f.runtime.started) != test.starts {
				t.Errorf("started %d times, want %d", len(f.runtime.started), test.starts)
			}
			if f.vault.tokens["support-rh"] != token || status.State != Failed || status.ServedRevision != "r1" {
				t.Errorf("status = %+v, want the failure told and the previous agent served with its token", status)
			}
		})
	}
}

func TestAnotherRevisionThatFailsDoesNotChangeTheGroupsOfTheRunningAgent(t *testing.T) {
	f := runningOnThePreviousImage(t)
	f.runtime.failPrepare = errors.New("registry unreachable")

	f.deployAndWait(t, regrouped("r2"))

	if !slices.Equal(f.lastGroups(), []string{"human-resources"}) {
		t.Errorf("declared groups = %v, want those of the revision served", f.lastGroups())
	}
}

func TestNewGroupsSentWhileTheAgentStartsAreNotLost(t *testing.T) {
	f := runningOnThePreviousImage(t)
	preparing := make(chan struct{})
	f.runtime.preparing = preparing
	if _, err := f.deployer.Deploy(context.Background(), supportRh("r1")); err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	<-preparing

	status := f.deployAndWait(t, regrouped("r1"))

	if status.State != Ready || !slices.Equal(f.lastGroups(), []string{"managers"}) {
		t.Errorf("status = %+v, declared groups = %v, want ready with the new groups", status, f.lastGroups())
	}
	// One declaration for the first start, one for the last request: the request it replaced declares nothing.
	if len(f.catalog.declared) != 2 {
		t.Errorf("declared %d times, want 2", len(f.catalog.declared))
	}
}
