package docker

import (
	"context"
	"testing"
)

const settledName = "stack-agent-support-rh"

func TestThePreviousContainerIsKeptStoppedUntilTheNewOneIsSettled(t *testing.T) {
	runtime, fake := newRuntime(t)
	previous := prepareAndStart(t, runtime, "first")
	next := prepare(t, runtime, "second")

	if err := runtime.Start(context.Background(), next); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if kept := fake.containers[settledName]; kept == nil || kept.running {
		t.Errorf("previous container = %+v, want it kept, stopped", kept)
	}
	if runtime.definitionIn(previous.Workspace) != "first" {
		t.Error("want the previous files kept")
	}
	if running, err := runtime.Running(context.Background()); err != nil || len(running) != 0 {
		t.Errorf("running = %v, err %v: want no agent told before it is settled", running, err)
	}
}

func TestThePreviousContainerComesBackWithItsFiles(t *testing.T) {
	runtime, fake := newRuntime(t)
	previous := prepareAndStart(t, runtime, "first")
	next := prepare(t, runtime, "second")
	fake.exits = true
	if err := runtime.Start(context.Background(), next); err == nil {
		t.Fatal("want the start to fail")
	}
	fake.exits = false

	if restored, err := runtime.Restore(context.Background(), next); err != nil || !restored {
		t.Fatalf("Restore: %v, err %v", restored, err)
	}

	if len(fake.containers) != 1 || !fake.containers[settledName].running {
		t.Errorf("containers = %v, want the previous one only, running", fake.containers)
	}
	if runtime.definitionIn(previous.Workspace) != "first" || runtime.definitionIn(next.Workspace) != "" {
		t.Error("want the previous files only")
	}
}

func TestRestoringAnAgentThatWasNeverStoppedKeepsIt(t *testing.T) {
	runtime, fake := newRuntime(t)
	prepareAndStart(t, runtime, "first")

	if restored, err := runtime.Restore(context.Background(), prepare(t, runtime, "second")); err != nil || !restored {
		t.Fatalf("Restore: %v, err %v", restored, err)
	}

	if !fake.containers[settledName].running {
		t.Error("want the agent still running")
	}
}

func TestRemovingAnAgentRemovesAReplacementLeftHalfway(t *testing.T) {
	runtime, fake := newRuntime(t)
	prepareAndStart(t, runtime, "first")
	if err := runtime.Start(context.Background(), prepare(t, runtime, "second")); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if err := runtime.Remove(context.Background(), "support-rh"); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	if len(fake.containers) != 0 {
		t.Errorf("containers left: %v", fake.containers)
	}
}

func TestThereIsNothingToRestoreAfterAFirstStart(t *testing.T) {
	runtime, _ := newRuntime(t)

	restored, err := runtime.Restore(context.Background(), prepare(t, runtime, "first"))

	if err != nil || restored {
		t.Errorf("restored %v, err %v, want nothing restored", restored, err)
	}
}
