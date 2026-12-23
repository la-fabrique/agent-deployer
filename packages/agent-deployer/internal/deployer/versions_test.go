package deployer

import (
	"context"
	"errors"
	"testing"
)

type fakeVersions struct {
	asked []Package
	fail  error
}

func (f *fakeVersions) Files(_ context.Context, version Package) ([]File, error) {
	f.asked = append(f.asked, version)
	if f.fail != nil {
		return nil, f.fail
	}
	return []File{{Path: version.Reference + ".yaml", Content: []byte("agents: {}\n")}}, nil
}

func TestTheAgentStartsFromTheFilesOfTheVersionAskedFor(t *testing.T) {
	f := newFixture()
	deployment := supportRh("r1")

	f.deployAndWait(t, deployment)

	if len(f.versions.asked) != 1 || f.versions.asked[0] != deployment.Package {
		t.Fatalf("asked for %+v, want %+v", f.versions.asked, deployment.Package)
	}
	files := f.runtime.prepared[f.runtime.started[0].Workspace]
	if len(files) != 1 || files[0].Path != "support-rh.yaml" {
		t.Errorf("started from %+v, want the version's files", files)
	}
}

func TestAVersionThatCannotBeReadLeavesTheRunningAgentAsItWas(t *testing.T) {
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))
	token := f.vault.tokens["support-rh"]
	f.versions.fail = errors.New("the factory's database does not answer")

	status := f.deployAndWait(t, supportRh("r2"))

	if status.State != Failed || status.Reason != f.versions.fail.Error() || status.ServedRevision != "r1" {
		t.Fatalf("status = %+v, want the reason, with r1 still served", status)
	}
	if f.vault.tokens["support-rh"] != token || len(f.keys.keys) != 1 || len(f.runtime.prepared) != 1 {
		t.Errorf("keys %v, workspaces %v: want the running agent untouched", f.keys.keys, f.runtime.prepared)
	}
}

func TestTheSameRevisionDoesNotNeedTheVersionAgain(t *testing.T) {
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))
	f.versions.fail = errors.New("the factory's database does not answer")

	if status := f.deployAndWait(t, supportRh("r1")); status.State != Ready {
		t.Errorf("status = %+v, want ready", status)
	}
}

func TestARefusedKeyRemovesTheFilesOfTheVersionThatDoesNotStart(t *testing.T) {
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))
	f.keys.failDeclare = errors.New("LLM key registry refused the call (HTTP 403)")

	status := f.deployAndWait(t, supportRh("r2"))

	if status.State != Failed || status.ServedRevision != "r1" {
		t.Fatalf("status = %+v, want failed with r1 still served", status)
	}
	if _, kept := f.runtime.prepared["support-rh/r1"]; !kept || len(f.runtime.prepared) != 1 {
		t.Errorf("workspaces = %v, want only the running agent's", f.runtime.prepared)
	}
}
