package deployer

import "testing"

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
