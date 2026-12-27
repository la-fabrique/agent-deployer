package deployer

import (
	"context"
	"reflect"
	"sync"
)

// attempt is one request to run an agent, from its acceptance to its end.
type attempt struct {
	deployment Deployment
	// Stops the start in progress: a newer request or a removal replaces this one.
	cancel context.CancelFunc
	status Status
}

// attempts keeps, per agent, the last request only while it starts or once it failed: a running agent's state is read
// from the runtime. An attempt that is no longer the agent's current one was replaced, and must change nothing.
type attempts struct {
	mu      sync.Mutex
	current map[string]*attempt
	// One lock per agent: its starts and its removal run one at a time.
	locks map[string]*sync.Mutex
}

func newAttempts() *attempts {
	return &attempts{current: map[string]*attempt{}, locks: map[string]*sync.Mutex{}}
}

// starting is the agent's attempt still starting for the same request, if any: that request again starts nothing new. The
// same revision with other groups or tools is another request, which would otherwise be lost.
func (a *attempts) starting(deployment Deployment) (Status, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	current, ok := a.current[deployment.Name]
	if !ok || current.status.State != Starting || !reflect.DeepEqual(current.deployment, deployment) {
		return Status{}, false
	}
	return current.status, true
}

// replace makes this attempt the agent's current one and stops the one it replaces.
func (a *attempts) replace(name string, next *attempt) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if previous, ok := a.current[name]; ok {
		previous.cancel()
	}
	a.current[name] = next
}

// forget stops the agent's current attempt, if any, and drops its state.
func (a *attempts) forget(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if current, ok := a.current[name]; ok {
		current.cancel()
		delete(a.current, name)
	}
}

func (a *attempts) isCurrent(name string, candidate *attempt) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.current[name] == candidate
}

// finish records how the attempt ended, unless it was replaced meanwhile: a success leaves no state.
func (a *attempts) finish(name string, finished *attempt, failure error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.current[name] != finished {
		return
	}
	if failure == nil {
		delete(a.current, name)
		return
	}
	finished.status = Status{Name: name, State: Failed, Reason: failure.Error()}
}

func (a *attempts) statusOf(name string) (Status, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	current, ok := a.current[name]
	if !ok {
		return Status{}, false
	}
	return current.status, true
}

func (a *attempts) statuses() map[string]Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	all := make(map[string]Status, len(a.current))
	for name, current := range a.current {
		all[name] = current.status
	}
	return all
}

func (a *attempts) lock(name string) (unlock func()) {
	a.mu.Lock()
	lock, ok := a.locks[name]
	if !ok {
		lock = &sync.Mutex{}
		a.locks[name] = lock
	}
	a.mu.Unlock()
	lock.Lock()
	return lock.Unlock
}
