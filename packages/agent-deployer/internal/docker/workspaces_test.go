package docker

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/deployer"
)

func prepare(t *testing.T, runtime *Runtime, definition string) deployer.Workload {
	t.Helper()
	workload := supportRh()
	workspace, err := runtime.Prepare(context.Background(), workload, []deployer.File{
		{Path: "support-rh.yaml", Content: []byte(definition)},
		{Path: ".agents/skills/leave/SKILL.md", Content: []byte("Leave rules\n")},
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
	return workload
}

func (r *Runtime) definitionIn(workspace string) string {
	content, _ := os.ReadFile(filepath.Join(r.config.FilesDir, workspace, "support-rh.yaml"))
	return string(content)
}

func TestAnyUserReadsTheFilesOfTheVersion(t *testing.T) {
	runtime, _ := newRuntime(t)

	folder := filepath.Join(runtime.config.FilesDir, prepare(t, runtime, "agents: {}\n").Workspace)

	for path, want := range map[string]os.FileMode{"": 0o755, ".agents/skills/leave": 0o755, ".agents/skills/leave/SKILL.md": 0o644} {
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
