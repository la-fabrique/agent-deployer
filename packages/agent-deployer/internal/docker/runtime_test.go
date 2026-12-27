package docker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/deployer"
)

// fakeEngine answers the few Docker Engine endpoints the runtime calls.
type fakeEngine struct {
	mu         sync.Mutex
	containers map[string]*fakeContainer
	created    map[string]any
	stops      bool
	// exits: the container runs when first inspected, then stops, as an image that serves nothing.
	exits bool
	// restarts: Docker restarted the container, which it reports as running.
	restarts bool
}

type fakeContainer struct {
	image   string
	labels  map[string]string
	running bool
	mounts  []containerMount
}

func newRuntime(t *testing.T) (*Runtime, *fakeEngine) {
	fake := &fakeEngine{containers: map[string]*fakeContainer{}}
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)
	runtime, err := New(server.URL, Config{Network: "agents", Project: "stack", FilesVolume: "stack_agent-files", FilesDir: t.TempDir(), StartTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return runtime, fake
}

func (f *fakeEngine) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	path := r.URL.Path
	name := strings.Split(strings.TrimPrefix(path, "/containers/"), "/")[0]
	switch {
	case strings.HasPrefix(path, "/images/"):
	case r.Method == http.MethodPost && path == "/containers/create":
		_ = json.NewDecoder(r.Body).Decode(&f.created)
		labels := map[string]string{}
		for key, value := range f.created["Labels"].(map[string]any) {
			labels[key] = value.(string)
		}
		f.containers[r.URL.Query().Get("name")] = &fakeContainer{image: f.created["Image"].(string), labels: labels}
		_ = json.NewEncoder(w).Encode(map[string]string{"Id": r.URL.Query().Get("name")})
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/start"):
		container, ok := f.containers[name]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if container.running {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		container.running = !f.stops
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/stop"):
		container, ok := f.containers[name]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		container.running = false
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/rename"):
		f.containers[r.URL.Query().Get("name")] = f.containers[name]
		delete(f.containers, name)
	case r.Method == http.MethodGet && path == "/containers/json":
		listed := []map[string]any{}
		for name, container := range f.containers {
			if container.running {
				listed = append(listed, map[string]any{"Names": []string{"/" + name}, "Labels": container.labels})
			}
		}
		_ = json.NewEncoder(w).Encode(listed)
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/json"):
		container, ok := f.containers[name]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		restartCount := 0
		if f.restarts {
			restartCount = 1
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"State": map[string]any{"Running": container.running}, "RestartCount": restartCount, "Config": map[string]any{"Image": container.image, "Labels": container.labels},
			"Mounts": container.mounts,
		})
		if f.exits {
			container.running = false
		}
	case r.Method == http.MethodDelete:
		if _, ok := f.containers[name]; !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		delete(f.containers, name)
	}
}

func supportRh() deployer.Workload {
	return deployer.Workload{Name: "support-rh", Revision: "r1", Image: "produced-agent:dev", Port: 8084, Path: "/ag-ui"}
}

func TestTheAgentMountsOnlyItsOwnWorkspaceReadOnly(t *testing.T) {
	runtime, fake := newRuntime(t)

	started := prepareAndStart(t, runtime, "agents: {}\n")

	mount := fake.created["HostConfig"].(map[string]any)["Mounts"].([]any)[0].(map[string]any)
	if mount["Source"] != "stack_agent-files" || mount["ReadOnly"] != true || mount["VolumeOptions"].(map[string]any)["Subpath"] != started.Workspace {
		t.Errorf("mount = %v", mount)
	}
	instance, found, err := runtime.Instance(context.Background(), "support-rh")
	if err != nil || !found || instance != (deployer.Instance{Revision: "r1", Endpoint: "http://agent-support-rh:8084/ag-ui", Image: "produced-agent:dev"}) {
		t.Errorf("instance = %+v, found %v, err %v", instance, found, err)
	}
}

func TestAContainerThatStopsWhileStartingIsRemoved(t *testing.T) {
	runtime, fake := newRuntime(t)
	fake.stops = true

	err := runtime.Start(context.Background(), supportRh())

	if err == nil || !strings.Contains(err.Error(), "stopped while starting") {
		t.Fatalf("err = %v, want the stop reported", err)
	}
	if len(fake.containers) != 0 {
		t.Errorf("containers left: %v", fake.containers)
	}
}

func TestAContainerWithoutHealthcheckThatExitsAtOnceDidNotStart(t *testing.T) {
	runtime, fake := newRuntime(t)
	fake.exits = true

	err := runtime.Start(context.Background(), supportRh())

	if err == nil || !strings.Contains(err.Error(), "stopped while starting") {
		t.Fatalf("err = %v, want the stop reported", err)
	}
}

func TestDockerBringsACrashedAgentBack(t *testing.T) {
	runtime, fake := newRuntime(t)

	prepareAndStart(t, runtime, "agents: {}\n")

	policy := fake.created["HostConfig"].(map[string]any)["RestartPolicy"].(map[string]any)
	if policy["Name"] != "unless-stopped" {
		t.Errorf("restart policy = %v, want unless-stopped", policy)
	}
}

func TestAContainerDockerRestartsWhileStartingDidNotStart(t *testing.T) {
	runtime, fake := newRuntime(t)
	fake.restarts = true

	err := runtime.Start(context.Background(), supportRh())

	if err == nil || !strings.Contains(err.Error(), "stopped while starting") {
		t.Fatalf("err = %v, want the stop reported", err)
	}
	if len(fake.containers) != 0 {
		t.Errorf("containers left: %v", fake.containers)
	}
}
