package deployer

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
)

type fakeRuntime struct {
	mu      sync.Mutex
	running map[string]Instance
	// stopped: the agent a start put aside, until it is settled or restored.
	stopped     map[string]Instance
	started     []Workload
	failPrepare error
	failStart   error
	failRestore error
	// prepared: the files of each workspace created and not yet removed.
	prepared map[string][]File
	// preparing: when set, Prepare signals its entry there, then waits until its request is stopped.
	preparing chan struct{}
	// startHangs: Start waits until its request is stopped, as a container that never answers.
	startHangs bool
}

func (f *fakeRuntime) Host(agent string) string { return "agent-" + agent }

func (f *fakeRuntime) Prepare(ctx context.Context, w Workload, files []File) (string, error) {
	f.mu.Lock()
	preparing, failure := f.preparing, f.failPrepare
	f.preparing = nil
	f.mu.Unlock()
	if preparing != nil {
		close(preparing)
		<-ctx.Done()
		return "", ctx.Err()
	}
	if failure != nil {
		return "", failure
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	workspace := w.Name + "/" + w.Revision
	f.prepared[workspace] = files
	return workspace, nil
}

func (f *fakeRuntime) Discard(workspace string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.prepared, workspace)
	return nil
}

func (f *fakeRuntime) Start(ctx context.Context, w Workload) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = append(f.started, w)
	if previous, found := f.running[w.Name]; found {
		f.stopped[w.Name] = previous
		delete(f.running, w.Name)
	}
	if f.startHangs {
		<-ctx.Done()
		return ctx.Err()
	}
	if f.failStart != nil {
		return f.failStart
	}
	f.running[w.Name] = Instance{Revision: w.Revision, Access: w.Access, Endpoint: "http://agent-" + w.Name + ":8084/ag-ui", Image: w.Image}
	return nil
}

func (f *fakeRuntime) Settle(_ context.Context, w Workload) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.stopped, w.Name)
	return nil
}

func (f *fakeRuntime) Restore(_ context.Context, w Workload) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	previous, found := f.stopped[w.Name]
	if f.failRestore != nil || !found {
		return false, f.failRestore
	}
	f.running[w.Name] = previous
	delete(f.stopped, w.Name)
	delete(f.prepared, w.Workspace)
	return true, nil
}

func (f *fakeRuntime) Remove(_ context.Context, agent string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.stopped, agent)
	delete(f.running, agent)
	return nil
}

func (f *fakeRuntime) Instance(_ context.Context, agent string) (Instance, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	instance, found := f.running[agent]
	return instance, found, nil
}

func (f *fakeRuntime) Running(context.Context) (map[string]Instance, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running, nil
}

type fakeCatalog struct {
	mu          sync.Mutex
	owners      map[string]Owner
	declared    []Listing
	failDeclare error
}

func (f *fakeCatalog) OwnerOf(_ context.Context, name string) (Owner, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.owners[name], nil
}

func (f *fakeCatalog) Declare(_ context.Context, agent Listing) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failDeclare != nil {
		return f.failDeclare
	}
	f.declared = append(f.declared, agent)
	f.owners[agent.Name] = Factory
	return nil
}

func (f *fakeCatalog) Withdraw(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.owners, name)
	return nil
}

type fakeVault struct {
	mu         sync.Mutex
	tokens     map[string]string
	access     map[string]map[string]string
	failAccess error
	// unreachable: the vault takes no write; failWrite: it answers, then refuses the token.
	unreachable error
	failWrite   error
}

func (f *fakeVault) CheckReachable(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.unreachable
}

// The version follows the values, as a new write in the vault would.
func (f *fakeVault) CompanyToolAccess(_ context.Context, tool string) (map[string]string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failAccess != nil {
		return nil, "", f.failAccess
	}
	access, found := f.access[tool]
	if !found {
		return map[string]string{}, "", nil
	}
	return maps.Clone(access), fmt.Sprint(access), nil
}

func (f *fakeVault) WriteAgentToken(_ context.Context, agent, token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := errors.Join(f.unreachable, f.failWrite); err != nil {
		return err
	}
	f.tokens[agent] = token
	return nil
}

// As the real vault client: a call on a stopped request fails.
func (f *fakeVault) DeleteAgentToken(ctx context.Context, agent string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.tokens, agent)
	return nil
}

type fakeKeys struct {
	mu          sync.Mutex
	next        int
	keys        map[string]string // id -> agent
	failRevoke  error
	failDeclare error
}

func (f *fakeKeys) Declare(_ context.Context, agent, _ string, _ []string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failDeclare != nil {
		return "", f.failDeclare
	}
	f.next++
	id := string(rune('a' + f.next))
	f.keys[id] = agent
	return id, nil
}

func (f *fakeKeys) IDsOf(_ context.Context, agent string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []string
	for id, owner := range f.keys {
		if owner == agent {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (f *fakeKeys) Revoke(ctx context.Context, id string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failRevoke != nil {
		return f.failRevoke
	}
	delete(f.keys, id)
	return nil
}
