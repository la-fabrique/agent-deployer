package docker

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/deployer"
)

func prepare(t *testing.T, runtime *Runtime, definition string) deployer.Workload {
	t.Helper()
	workload := supportRh()
	workspace, err := runtime.Prepare(context.Background(), workload, []deployer.File{
		{Path: "support-rh.yaml", Content: []byte(definition)},
		{Path: ".agents/skills/leave/SKILL.md", Content: []byte("Leave rules\n")},
		{Path: "scripts/prepare.sh", Content: []byte("#!/bin/sh\n"), Executable: true},
	})
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	workload.Workspace = workspace
	return workload
}

func prepareAndStart(t *testing.T, runtime *Runtime, definition string) deployer.Workload {
	t.Helper()
	workload := prepare(t, runtime, definition)
	if err := runtime.Start(context.Background(), workload); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := runtime.Settle(context.Background(), workload); err != nil {
		t.Fatalf("Settle: %v", err)
	}
	return workload
}

func (r *Runtime) definitionIn(workspace string) string {
	content, _ := os.ReadFile(filepath.Join(r.config.FilesDir, workspace, "support-rh.yaml"))
	return string(content)
}

func TestAnyUserReadsTheFilesOfTheVersionAndRunsItsExecutableOnes(t *testing.T) {
	runtime, _ := newRuntime(t)

	folder := filepath.Join(runtime.config.FilesDir, prepare(t, runtime, "agents: {}\n").Workspace)

	for path, want := range map[string]os.FileMode{
		"": 0o755, ".agents/skills/leave": 0o755, ".agents/skills/leave/SKILL.md": 0o644, "scripts/prepare.sh": 0o755,
	} {
		info, err := os.Stat(filepath.Join(folder, path))
		if err != nil || info.Mode().Perm() != want {
			t.Errorf("%q: %v, err %v, want mode %v", path, info, err, want)
		}
	}
}

func TestPreparingAVersionLeavesTheFilesOfTheRunningAgent(t *testing.T) {
	runtime, _ := newRuntime(t)
	running := prepareAndStart(t, runtime, "first")

	next := prepare(t, runtime, "second")

	if runtime.definitionIn(running.Workspace) != "first" || runtime.definitionIn(next.Workspace) != "second" {
		t.Fatalf("running %q, next %q", runtime.definitionIn(running.Workspace), runtime.definitionIn(next.Workspace))
	}
	if err := runtime.Discard(next.Workspace); err != nil {
		t.Fatalf("Discard: %v", err)
	}
	if runtime.definitionIn(running.Workspace) != "first" || runtime.definitionIn(next.Workspace) != "" {
		t.Error("want only the running agent's files left")
	}
}

func TestTheFilesOfAReplacedVersionAreRemovedOnceTheNewOneAnswers(t *testing.T) {
	runtime, _ := newRuntime(t)
	previous := prepareAndStart(t, runtime, "first")

	next := prepareAndStart(t, runtime, "second")

	if runtime.definitionIn(previous.Workspace) != "" || runtime.definitionIn(next.Workspace) != "second" {
		t.Error("want only the new version's files left")
	}
}

func TestRemovingTheAgentRemovesItsFiles(t *testing.T) {
	runtime, _ := newRuntime(t)
	prepareAndStart(t, runtime, "agents: {}\n")

	if err := runtime.Remove(context.Background(), "support-rh"); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	if left, _ := os.ReadDir(runtime.config.FilesDir); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestAFileNeverLeavesItsWorkspace(t *testing.T) {
	runtime, _ := newRuntime(t)

	_, err := runtime.Prepare(context.Background(), supportRh(), []deployer.File{{Path: "../../conges-paie/a", Content: []byte("x")}})

	if err == nil {
		t.Fatal("want the path refused")
	}
	if left, _ := os.ReadDir(filepath.Join(runtime.config.FilesDir, "support-rh")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestTheDeployerStartsOnlyWithTheVolumeTheAgentsMount(t *testing.T) {
	for name, test := range map[string]struct {
		change func(*containerMount)
		want   string
	}{
		"the same volume":      {func(*containerMount) {}, ""},
		"another volume":       {func(m *containerMount) { m.Name = "other_agent-files" }, `is the volume "other_agent-files"`},
		"a folder of the host": {func(m *containerMount) { m.Type, m.Name = "bind", "" }, "is the bind"},
		"mounted elsewhere":    {func(m *containerMount) { m.Destination = "/elsewhere" }, "no volume is mounted"},
		"read-only":            {func(m *containerMount) { m.RW = false }, "read-only"},
	} {
		t.Run(name, func(t *testing.T) {
			runtime, fake := newRuntime(t)
			mount := containerMount{Type: "volume", Name: "stack_agent-files", Destination: runtime.config.FilesDir, RW: true}
			test.change(&mount)
			fake.containers["deployer"] = &fakeContainer{running: true, mounts: []containerMount{mount}}

			err := runtime.CheckFilesVolume(context.Background(), "deployer")

			if test.want == "" && err != nil || test.want != "" && (err == nil || !strings.Contains(err.Error(), test.want)) {
				t.Errorf("err = %v, want %q", err, test.want)
			}
			if left, _ := os.ReadDir(runtime.config.FilesDir); len(left) != 0 {
				t.Errorf("left behind: %v", left)
			}
		})
	}
}

func TestTheDeployerDoesNotStartWhenItCannotWriteTheFiles(t *testing.T) {
	runtime, fake := newRuntime(t)
	fake.containers["deployer"] = &fakeContainer{running: true, mounts: []containerMount{
		{Type: "volume", Name: "stack_agent-files", Destination: runtime.config.FilesDir, RW: true},
	}}
	// A missing folder refuses the write for root too, unlike a folder without write permission.
	if err := os.Remove(runtime.config.FilesDir); err != nil {
		t.Fatal(err)
	}

	err := runtime.CheckFilesVolume(context.Background(), "deployer")

	if err == nil || !strings.Contains(err.Error(), "cannot write") {
		t.Errorf("err = %v, want the write refused", err)
	}
}

func TestTheDeployerDoesNotStartWhenItsContainerIsNotFound(t *testing.T) {
	runtime, _ := newRuntime(t)

	err := runtime.CheckFilesVolume(context.Background(), "renamed")

	if err == nil || !strings.Contains(err.Error(), `no container "renamed"`) {
		t.Errorf("err = %v, want the missing container reported", err)
	}
}
