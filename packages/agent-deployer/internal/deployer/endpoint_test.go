package deployer

import (
	"errors"
	"testing"
)

func (f fixture) answersAt(address string) {
	f.runtime.mu.Lock()
	defer f.runtime.mu.Unlock()
	instance := f.runtime.running["support-rh"]
	instance.Endpoint = address
	f.runtime.running["support-rh"] = instance
}

func TestAnAgentThatKeepsRunningIsOfferedWhereItWasStarted(t *testing.T) {
	for name, failAccess := range map[string]error{
		"tools' access unchanged": nil,
		"vault out of reach":      errors.New("vault unreachable"),
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			f.deployAndWait(t, supportRh("r1"))
			f.answersAt("http://agent-support-rh:9000/agui")
			f.vault.failAccess = failAccess

			f.deployAndWait(t, supportRh("r1"))

			if len(f.runtime.started) != 1 || len(f.catalog.declared) != 2 {
				t.Fatalf("started %d times, declared %d times; want one start and a renewed declaration", len(f.runtime.started), len(f.catalog.declared))
			}
			want := Endpoint{Host: "agent-support-rh", Port: 9000, Path: "/agui", Protocol: "AGUI"}
			if offered := f.catalog.declared[1].Endpoint; offered != want {
				t.Errorf("offered at %+v, want %+v", offered, want)
			}
		})
	}
}

func TestANewRevisionIsOfferedWhereTheImageOfTheDeployerAnswers(t *testing.T) {
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))
	f.answersAt("http://agent-support-rh:9000/agui")

	f.deployAndWait(t, supportRh("r2"))

	want := Endpoint{Host: "agent-support-rh", Port: 8084, Path: "/ag-ui", Protocol: "AGUI"}
	if offered := f.catalog.declared[1].Endpoint; offered != want {
		t.Errorf("offered at %+v, want %+v", offered, want)
	}
}

func TestAnAgentWhoseAddressIsUnreadableIsOfferedWhereTheImageAnswers(t *testing.T) {
	for _, address := range []string{"", "http://agent-support-rh/ag-ui", "://"} {
		f := newFixture()
		f.deployAndWait(t, supportRh("r1"))
		f.answersAt(address)

		f.deployAndWait(t, supportRh("r1"))

		want := Endpoint{Host: "agent-support-rh", Port: 8084, Path: "/ag-ui", Protocol: "AGUI"}
		if offered := f.catalog.declared[1].Endpoint; offered != want {
			t.Errorf("%q: offered at %+v, want %+v", address, offered, want)
		}
	}
}
