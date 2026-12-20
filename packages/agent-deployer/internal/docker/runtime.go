// Package docker runs each published agent in one hardened container, started through the Docker Engine API.
package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/deployer"
)

const (
	// The stack scripts remove the containers carrying this label: Compose does not know them.
	agentLabel     = "ai-build.published-agent"
	projectLabel   = "ai-build.project"
	revisionLabel  = "ai-build.revision"
	accessLabel    = "ai-build.tools-access"
	endpointLabel  = "ai-build.endpoint"
	pollInterval   = 500 * time.Millisecond
	removalTimeout = 30 * time.Second
)

// Config is where the agents run, the same for every agent of the installation.
type Config struct {
	// The agents join this network under their host name: whoever chats with them must be on it too.
	Network string
	// Prefixes the container names and labels them, so that two stacks on one Docker host stay apart.
	Project string
	// Holds every agent's workspace and published versions: an agent mounts only the version it serves.
	DefinitionsVolume string
	StartTimeout      time.Duration
}

type Runtime struct {
	engine *engine
	config Config
}

func New(apiURL string, config Config) (*Runtime, error) {
	base, err := url.Parse(apiURL + "/")
	if err != nil || base.Host == "" {
		return nil, fmt.Errorf("docker engine address %q: %v", apiURL, err)
	}
	return &Runtime{engine: &engine{baseURL: base, client: http.DefaultClient}, config: config}, nil
}

// Host is the name under which the agent answers on the agents network.
func (r *Runtime) Host(agent string) string { return "agent-" + agent }

func (r *Runtime) containerName(agent string) string {
	if r.config.Project == "" {
		return r.Host(agent)
	}
	return r.config.Project + "-" + r.Host(agent)
}

// Prepare pulls the image when the Docker host does not have it.
func (r *Runtime) Prepare(ctx context.Context, image string) error {
	return r.engine.ensureImage(ctx, image)
}

// Start replaces any container of the agent and returns once the new one answers; one that does not is removed.
func (r *Runtime) Start(ctx context.Context, w deployer.Workload) error {
	name := r.containerName(w.Name)
	if err := r.engine.removeContainer(ctx, name); err != nil {
		return err
	}
	id, err := r.engine.createContainer(ctx, name, r.specOf(w))
	if err == nil {
		err = r.engine.startContainer(ctx, id)
	}
	if err == nil {
		err = r.waitHealthy(ctx, name)
	}
	if err != nil {
		// A start stopped by its deadline or by a newer request still removes its container.
		removal, cancel := context.WithTimeout(context.WithoutCancel(ctx), removalTimeout)
		defer cancel()
		return errors.Join(err, r.engine.removeContainer(removal, name))
	}
	return nil
}

func (r *Runtime) Remove(ctx context.Context, agent string) error {
	return r.engine.removeContainer(ctx, r.containerName(agent))
}

// Instance is found only while the agent's container runs.
func (r *Runtime) Instance(ctx context.Context, agent string) (deployer.Instance, bool, error) {
	inspect, err := r.engine.inspectContainer(ctx, r.containerName(agent))
	if errors.Is(err, errNotFound) {
		return deployer.Instance{}, false, nil
	}
	if err != nil || !inspect.isUp() {
		return deployer.Instance{}, false, err
	}
	return instanceOf(inspect.Config.Labels), true, nil
}

// Running lists the agents whose container runs.
func (r *Runtime) Running(ctx context.Context) (map[string]deployer.Instance, error) {
	filters, err := json.Marshal(map[string][]string{"label": {projectLabel + "=" + r.config.Project, agentLabel}})
	if err != nil {
		return nil, err
	}
	var containers []struct{ Labels map[string]string }
	if err := r.engine.call(ctx, http.MethodGet, "/containers/json?filters="+url.QueryEscape(string(filters)), nil, &containers); err != nil {
		return nil, err
	}
	running := map[string]deployer.Instance{}
	for _, container := range containers {
		running[container.Labels[agentLabel]] = instanceOf(container.Labels)
	}
	return running, nil
}

// specOf hardens every agent the same way: non-root (image user), read-only root, no capability, and only the
// published version of its workspace, read-only.
func (r *Runtime) specOf(w deployer.Workload) map[string]any {
	port := fmt.Sprintf("%d/tcp", w.Port)
	return map[string]any{
		"Image":        w.Image,
		"Env":          envList(w.Env),
		"ExposedPorts": map[string]struct{}{port: {}},
		"Labels": map[string]string{
			agentLabel: w.Name, projectLabel: r.config.Project, revisionLabel: w.Revision, accessLabel: w.Access,
			endpointLabel: fmt.Sprintf("http://%s:%d%s", r.Host(w.Name), w.Port, w.Path),
		},
		"HostConfig": map[string]any{
			"ReadonlyRootfs": true,
			"CapDrop":        []string{"ALL"},
			"SecurityOpt":    []string{"no-new-privileges:true"},
			// The image's user owns its writable folders.
			"Tmpfs": map[string]string{"/tmp": "", "/data": "uid=1000,gid=1000", "/work": "uid=1000,gid=1000"},
			"Mounts": []map[string]any{{
				"Type": "volume", "Source": r.config.DefinitionsVolume, "Target": "/definitions", "ReadOnly": true,
				"VolumeOptions": map[string]any{"Subpath": w.Workspace},
			}},
			"NetworkMode": r.config.Network,
			// Docker brings the agent back after a crash or a restart of the host: the chat keeps offering it.
			"RestartPolicy": map[string]string{"Name": "unless-stopped"},
		},
		"NetworkingConfig": map[string]any{
			"EndpointsConfig": map[string]any{r.config.Network: map[string]any{"Aliases": []string{r.Host(w.Name)}}},
		},
	}
}

// An image without a healthcheck is taken as up once seen running twice: a container that exits at once is still
// running when first inspected.
func (r *Runtime) waitHealthy(ctx context.Context, name string) error {
	deadline := time.Now().Add(r.config.StartTimeout)
	seenRunning := false
	for time.Now().Before(deadline) {
		inspect, err := r.engine.inspectContainer(ctx, name)
		if err != nil {
			return err
		}
		if !inspect.isUp() || inspect.RestartCount > 0 {
			return errors.New("the agent's container stopped while starting")
		}
		health := inspect.State.Health
		if (health == nil && seenRunning) || (health != nil && health.Status == "healthy") {
			return nil
		}
		seenRunning = true
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pollInterval):
		}
	}
	return fmt.Errorf("the agent does not answer after %s", r.config.StartTimeout)
}

func instanceOf(labels map[string]string) deployer.Instance {
	return deployer.Instance{Revision: labels[revisionLabel], Access: labels[accessLabel], Endpoint: labels[endpointLabel]}
}

func envList(env map[string]string) []string {
	list := make([]string, 0, len(env))
	for _, key := range slices.Sorted(maps.Keys(env)) {
		list = append(list, key+"="+env[key])
	}
	return list
}
