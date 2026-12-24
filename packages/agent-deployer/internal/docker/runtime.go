// Package docker runs each published agent in one hardened container, started through the Docker Engine API.
package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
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
	// The deployer's own volume, where it creates the agents' files: an agent mounts only the folder it started from.
	FilesVolume string
	// Where that volume is mounted in the deployer.
	FilesDir     string
	StartTimeout time.Duration
}

type Runtime struct {
	engine     *engine
	workspaces workspaces
	config     Config
}

func New(apiURL string, config Config) (*Runtime, error) {
	base, err := url.Parse(apiURL + "/")
	if err != nil || base.Host == "" {
		return nil, fmt.Errorf("docker engine address %q: %v", apiURL, err)
	}
	return &Runtime{
		engine:     &engine{baseURL: base, client: http.DefaultClient},
		workspaces: workspaces{dir: config.FilesDir},
		config:     config,
	}, nil
}

// Host is the name under which the agent answers on the agents network.
func (r *Runtime) Host(agent string) string { return "agent-" + agent }

func (r *Runtime) containerName(agent string) string {
	if r.config.Project == "" {
		return r.Host(agent)
	}
	return r.config.Project + "-" + r.Host(agent)
}

// The new container keeps this name until it is settled. An agent's name holds no dot: it cannot be another agent's.
func (r *Runtime) nextContainerName(agent string) string { return r.containerName(agent) + ".next" }

// CheckFilesVolume fails unless the deployer writes the agents' files in the volume Docker mounts in the agents. A wrong
// setting found later would already have removed the running agent. Docker names a container's host after its ID.
func (r *Runtime) CheckFilesVolume(ctx context.Context, hostname string) error {
	own, err := r.engine.inspectContainer(ctx, hostname)
	if errors.Is(err, errNotFound) {
		return fmt.Errorf("check the agents' files volume: no container %q on the Docker host: the deployer must run in a container of that host and keep the hostname Docker gives it", hostname)
	}
	if err != nil {
		return fmt.Errorf("check the agents' files volume: %w", err)
	}
	index := slices.IndexFunc(own.Mounts, func(m containerMount) bool { return m.Destination == r.config.FilesDir })
	if index < 0 {
		return fmt.Errorf("no volume is mounted on %s: mount %q there", r.config.FilesDir, r.config.FilesVolume)
	}
	mount := own.Mounts[index]
	if mount.Type != "volume" || mount.Name != r.config.FilesVolume {
		return fmt.Errorf("the agents would mount the volume %q, but %s is the %s %q", r.config.FilesVolume, r.config.FilesDir, mount.Type, mount.Name)
	}
	if !mount.RW {
		return fmt.Errorf("the volume %q is mounted read-only on %s", mount.Name, r.config.FilesDir)
	}
	return r.workspaces.checkWritable()
}

// Prepare pulls the image when the Docker host does not have it, then creates the agent's files.
func (r *Runtime) Prepare(ctx context.Context, w deployer.Workload, files []deployer.File) (string, error) {
	if err := r.engine.ensureImage(ctx, w.Image); err != nil {
		return "", err
	}
	return r.workspaces.create(w.Name, files)
}

func (r *Runtime) Discard(workspace string) error { return r.workspaces.discard(workspace) }

// Start stops the previous container before it starts the new one: both answer to the same host name, which the Docker
// proxy does not let the deployer move from one to the other, and Docker would send the chat to either.
func (r *Runtime) Start(ctx context.Context, w deployer.Workload) error {
	name := r.nextContainerName(w.Name)
	if err := r.engine.removeContainer(ctx, name); err != nil {
		return err
	}
	id, err := r.engine.createContainer(ctx, name, r.specOf(w))
	if err == nil {
		err = r.engine.stopContainer(ctx, r.containerName(w.Name))
	}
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

func (r *Runtime) Settle(ctx context.Context, w deployer.Workload) error {
	name := r.containerName(w.Name)
	if err := r.engine.removeContainer(ctx, name); err != nil {
		return err
	}
	if err := r.engine.renameContainer(ctx, r.nextContainerName(w.Name), name); err != nil {
		return err
	}
	// The agent answers: files left behind are removed by its next start or its removal.
	if err := r.workspaces.removeAllExcept(w.Name, w.Workspace); err != nil {
		slog.Warn("the files of a previous version of the agent are not removed", "agent", w.Name, "error", err)
	}
	return nil
}

func (r *Runtime) Restore(ctx context.Context, w deployer.Workload) (bool, error) {
	if err := r.engine.removeContainer(ctx, r.nextContainerName(w.Name)); err != nil {
		return false, err
	}
	err := r.engine.startContainer(ctx, r.containerName(w.Name))
	if errors.Is(err, errNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// The previous agent runs: files left behind are removed by its next start or its removal.
	if err := r.workspaces.discard(w.Workspace); err != nil {
		slog.Warn("the files of a version that did not start are not removed", "agent", w.Name, "error", err)
	}
	return true, nil
}

// Remove keeps the files of a container that could not be removed: it may still run from them.
func (r *Runtime) Remove(ctx context.Context, agent string) error {
	if err := errors.Join(
		r.engine.removeContainer(ctx, r.nextContainerName(agent)),
		r.engine.removeContainer(ctx, r.containerName(agent)),
	); err != nil {
		return err
	}
	return r.workspaces.removeAll(agent)
}

// Instance is found only while the agent's settled container runs.
func (r *Runtime) Instance(ctx context.Context, agent string) (deployer.Instance, bool, error) {
	inspect, err := r.engine.inspectContainer(ctx, r.containerName(agent))
	if errors.Is(err, errNotFound) {
		return deployer.Instance{}, false, nil
	}
	if err != nil || !inspect.isUp() {
		return deployer.Instance{}, false, err
	}
	instance := instanceOf(inspect.Config.Labels)
	instance.Image = inspect.Config.Image
	return instance, true, nil
}

// Running lists the agents whose settled container runs.
func (r *Runtime) Running(ctx context.Context) (map[string]deployer.Instance, error) {
	filters, err := json.Marshal(map[string][]string{"label": {projectLabel + "=" + r.config.Project, agentLabel}})
	if err != nil {
		return nil, err
	}
	var containers []struct {
		Names  []string
		Labels map[string]string
	}
	if err := r.engine.call(ctx, http.MethodGet, "/containers/json?filters="+url.QueryEscape(string(filters)), nil, &containers); err != nil {
		return nil, err
	}
	running := map[string]deployer.Instance{}
	for _, container := range containers {
		agent := container.Labels[agentLabel]
		// Docker lists the names with a leading slash.
		if slices.Contains(container.Names, "/"+r.containerName(agent)) {
			running[agent] = instanceOf(container.Labels)
		}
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
				"Type": "volume", "Source": r.config.FilesVolume, "Target": "/definitions", "ReadOnly": true,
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
