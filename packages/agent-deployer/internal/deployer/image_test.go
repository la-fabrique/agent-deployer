package deployer

import (
	"errors"
	"testing"
)

func TestTheAgentRunsFromTheImageOfTheDeployerAndIsOfferedWhereItAnswers(t *testing.T) {
	f := newFixture()

	status := f.deployAndWait(t, supportRh("r1"))

	if status.State != Ready {
		t.Fatalf("status = %+v, want ready", status)
	}
	if started := f.runtime.started[0]; started.Image != "produced-agent:dev" || started.Port != 8084 || started.Path != "/ag-ui" {
		t.Errorf("started = %+v, want the deployer's image at :8084/ag-ui", started)
	}
	if offered := f.catalog.declared[0].Endpoint; offered.Port != 8084 || offered.Path != "/ag-ui" || offered.Protocol != "AGUI" {
		t.Errorf("offered at %+v, want AGUI at :8084/ag-ui", offered)
	}
}

func TestTheSameRevisionReplacesAnAgentThatRunsFromAnotherImage(t *testing.T) {
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))
	f.deployer.config.AgentImage = "produced-agent:next"

	status := f.deployAndWait(t, supportRh("r1"))

	if status.State != Ready || status.ServedRevision != "r1" {
		t.Fatalf("status = %+v, want ready at r1", status)
	}
	if len(f.runtime.started) != 2 || f.runtime.started[1].Image != "produced-agent:next" {
		t.Errorf("started = %+v, want a second start from the new image", f.runtime.started)
	}
}

func TestANewImageThatCannotBePulledLeavesTheRunningAgentAsItWas(t *testing.T) {
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))
	f.deployer.config.AgentImage = "produced-agent:next"
	f.runtime.failPrepare = errors.New("pull produced-agent:next: registry unreachable")

	status := f.deployAndWait(t, supportRh("r1"))

	if status.State != Failed || status.ServedRevision != "r1" || len(f.runtime.started) != 1 {
		t.Errorf("status = %+v, started %d times, want failed with the first start still served", status, len(f.runtime.started))
	}
}

func TestAVaultOutOfReachKeepsAnAgentThatRunsFromAnotherImage(t *testing.T) {
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))
	f.deployer.config.AgentImage = "produced-agent:next"
	f.vault.failAccess = errors.New("vault unreachable")

	status := f.deployAndWait(t, supportRh("r1"))

	if status.State != Failed || status.ServedRevision != "r1" || len(f.runtime.started) != 1 {
		t.Errorf("status = %+v, started %d times, want the failure reported and the agent kept", status, len(f.runtime.started))
	}
	if len(f.catalog.declared) != 2 {
		t.Errorf("declared %d times, want the declaration renewed", len(f.catalog.declared))
	}
}
