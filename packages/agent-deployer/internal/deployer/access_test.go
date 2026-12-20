package deployer

import (
	"context"
	"errors"
	"testing"
)

func leaveAgent(revision string) Deployment {
	deployment := supportRh(revision)
	deployment.Tools = []string{"leave-balances"}
	return deployment
}

func withPayrollTools(f fixture) fixture {
	f.vault.access["leave-balances"] = map[string]string{"PAYROLL_KEY_RO": "ro-1"}
	f.vault.access["payroll-data"] = map[string]string{"PAYROLL_KEY_RW": "rw-1"}
	return f
}

func TestTheAgentStartsWithTheAccessOfItsToolsOnly(t *testing.T) {
	f := withPayrollTools(newFixture())

	f.deployAndWait(t, leaveAgent("r1"))

	env := f.runtime.started[0].Env
	if env["PAYROLL_KEY_RO"] != "ro-1" {
		t.Errorf("env = %v, want the access of the leave balances tool", env)
	}
	if _, found := env["PAYROLL_KEY_RW"]; found {
		t.Errorf("env = %v: the agent must not receive the access of a tool it does not use", env)
	}
}

func TestARepublicationStartsTheAgentWithTheAccessTheITReplaced(t *testing.T) {
	f := withPayrollTools(newFixture())
	f.deployAndWait(t, leaveAgent("r1"))
	f.vault.access["leave-balances"] = map[string]string{"PAYROLL_KEY_RO": "ro-2"}

	f.deployAndWait(t, leaveAgent("r1"))

	if len(f.runtime.started) != 2 || f.runtime.started[1].Env["PAYROLL_KEY_RO"] != "ro-2" {
		t.Errorf("started %d times, want a new start with the new access", len(f.runtime.started))
	}
}

func TestKeepsTheRunningAgentWhenItsAccessIsUnchanged(t *testing.T) {
	f := withPayrollTools(newFixture())
	f.deployAndWait(t, leaveAgent("r1"))

	f.deployAndWait(t, leaveAgent("r1"))

	if len(f.runtime.started) != 1 {
		t.Errorf("started %d times, want the running agent kept", len(f.runtime.started))
	}
}

func TestRefusesAToolAccessThatReplacesAPlatformVariable(t *testing.T) {
	f := newFixture()
	f.vault.access["leave-balances"] = map[string]string{"ANTHROPIC_BASE_URL": "http://elsewhere"}

	status := f.deployAndWait(t, leaveAgent("r1"))

	if status.State != Failed || len(f.runtime.started) != 0 {
		t.Errorf("status = %+v, started %d: want a failure before any start", status, len(f.runtime.started))
	}
}

func TestRefusesTwoToolsThatNeedTheSameVariable(t *testing.T) {
	f := withPayrollTools(newFixture())
	f.vault.access["payroll-data"] = map[string]string{"PAYROLL_KEY_RO": "rw-1"}
	deployment := leaveAgent("r1")
	deployment.Tools = []string{"leave-balances", "payroll-data"}

	if status := f.deployAndWait(t, deployment); status.State != Failed {
		t.Errorf("status = %+v, want a failure", status)
	}
}

func TestRefusesAToolNameThatLeadsOutOfTheToolsAccess(t *testing.T) {
	f := newFixture()
	deployment := leaveAgent("r1")
	deployment.Tools = []string{"../../agent-tokens/other-agent"}

	if _, err := f.deployer.Deploy(context.Background(), deployment); !errors.Is(err, ErrInvalid) {
		t.Errorf("err = %v, want ErrInvalid", err)
	}
}

func TestRenewsTheDeclarationOfTheRunningAgentWhenTheVaultIsOutOfReach(t *testing.T) {
	f := withPayrollTools(newFixture())
	f.deployAndWait(t, leaveAgent("r1"))
	f.vault.failAccess = errors.New("vault unreachable")
	regrouped := leaveAgent("r1")
	regrouped.Groups = []string{"hr", "managers"}

	status := f.deployAndWait(t, regrouped)

	if status.State != Failed {
		t.Errorf("status = %+v, want a failure that tells the access may be stale", status)
	}
	if len(f.runtime.started) != 1 {
		t.Errorf("started %d times, want the running agent kept", len(f.runtime.started))
	}
	if last := f.catalog.declared[len(f.catalog.declared)-1]; len(last.Groups) != 2 {
		t.Errorf("declared %+v, want the new groups", last)
	}
}
