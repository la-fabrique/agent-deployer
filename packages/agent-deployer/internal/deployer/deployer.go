// Package deployer is the runtime-neutral core of every agent deployer: it draws the agent's secrets, has the runtime
// run the agent, and declares it in the agent registry once it answers. Only starting and stopping differ by runtime.
package deployer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"
)

type Config struct {
	Guarantees Guarantees
	// The produced-agent image every agent runs from.
	AgentImage string
	// The platform's LLM, which accepts only the keys declared in the LLM key registry.
	LLMBaseURL string
	Telemetry  Telemetry
	// Bounds a whole start: pulling the image, starting the agent and declaring it.
	DeployTimeout time.Duration
}

// What undoes a failed start or removes an agent runs to its end, whatever stopped the request that asked for it:
// the registry alone takes up to a minute to purge a deployment.
const cleanupTimeout = 2 * time.Minute

type Deployer struct {
	runtime  Runtime
	catalog  Catalog
	versions Versions
	secrets  *Secrets
	config   Config
	attempts *attempts
}

// Systems are what the deployer works with, beside the secrets it draws.
type Systems struct {
	Runtime  Runtime
	Catalog  Catalog
	Versions Versions
}

func New(systems Systems, secrets *Secrets, config Config) *Deployer {
	return &Deployer{
		runtime: systems.Runtime, catalog: systems.Catalog, versions: systems.Versions,
		secrets: secrets, config: config, attempts: newAttempts(),
	}
}

func (d *Deployer) Guarantees() Guarantees { return d.config.Guarantees }

// Deploy answers at once; the agent's state then moves from starting to ready or failed. A newer request for the
// same agent replaces the one in progress.
func (d *Deployer) Deploy(ctx context.Context, deployment Deployment) (Status, error) {
	if err := deployment.validate(); err != nil {
		return Status{}, err
	}
	if missing := d.config.Guarantees.missing(deployment.RequiredGuarantees); len(missing) > 0 {
		return Status{}, fmt.Errorf("%w: %v", ErrGuarantee, missing)
	}
	if err := d.checkOurs(ctx, deployment.Name); err != nil {
		return Status{}, err
	}
	served, _, err := d.runtime.Instance(ctx, deployment.Name)
	if err != nil {
		return Status{}, err
	}
	if status, ok := d.attempts.starting(deployment.Name, deployment.Revision); ok {
		return status, nil
	}
	runCtx, cancel := context.WithTimeout(context.Background(), d.config.DeployTimeout)
	started := &attempt{
		revision: deployment.Revision,
		cancel:   cancel,
		status:   Status{Name: deployment.Name, State: Starting, ServedRevision: served.Revision},
	}
	d.attempts.replace(deployment.Name, started)
	go d.run(runCtx, started, deployment)
	return started.status, nil
}

// run does nothing for an attempt replaced while it waited for the agent's lock.
func (d *Deployer) run(ctx context.Context, started *attempt, deployment Deployment) {
	defer started.cancel()
	unlock := d.attempts.lock(deployment.Name)
	defer unlock()
	if !d.attempts.isCurrent(deployment.Name, started) {
		return
	}
	err := d.runLocked(ctx, deployment)
	if err != nil {
		slog.Warn("the agent's deployment failed", "agent", deployment.Name, "error", err)
	}
	d.attempts.finish(deployment.Name, started, err)
}

// runLocked keeps a container that already serves the revision, from the deployer's image and with the tools' access the
// IT entered: only its declaration is renewed (groups, tools). A vault that cannot tell that access keeps it too, even
// on another image: its replacement could not be given the access.
func (d *Deployer) runLocked(ctx context.Context, deployment Deployment) error {
	served, found, err := d.runtime.Instance(ctx, deployment.Name)
	if err != nil {
		return err
	}
	serves := found && served.Revision == deployment.Revision
	access, err := d.secrets.ToolAccess(ctx, deployment.Tools)
	if err != nil && serves {
		// A vault out of reach does not hold back new groups; the failure still tells that the access may be stale.
		err = fmt.Errorf("the agent keeps running with its previous tools' access: %w", err)
		return errors.Join(err, d.catalog.Declare(ctx, listingOf(deployment, d.servedEndpoint(deployment.Name, served))))
	}
	if err != nil {
		return err
	}
	if serves && served.Access == access.Digest && served.Image == d.config.AgentImage {
		if err := d.catalog.Declare(ctx, listingOf(deployment, d.servedEndpoint(deployment.Name, served))); err != nil {
			return fmt.Errorf("the agent keeps running as it was, its declaration is not renewed: %w", err)
		}
		return nil
	}
	return d.replace(ctx, deployment, access)
}

// replace touches the agent that runs only once its replacement can start: a missing version or image, or a
// refused LLM key, leaves it as it was. From the grant on, the vault holds the new token, which the previous container does not
// accept: a failure then removes the agent entirely, and a retry starts from nothing.
func (d *Deployer) replace(ctx context.Context, deployment Deployment, access ToolAccess) error {
	workload, err := d.workloadOf(deployment, access)
	if err != nil {
		return err
	}
	files, err := d.versions.Files(ctx, deployment.Package)
	if err != nil {
		return err
	}
	workload.Workspace, err = d.runtime.Prepare(ctx, workload, files)
	if err != nil {
		return err
	}
	granted, err := d.secrets.Grant(ctx, deployment.Name, deployment.LLM.Models)
	if err != nil {
		return errors.Join(err, d.runtime.Discard(workload.Workspace))
	}
	workload.Env[provider(deployment).key] = granted.LLMKey
	workload.Env[tokenVariable] = granted.Token
	if err := d.runtime.Start(ctx, workload); err != nil {
		return errors.Join(err, d.removeAll(deployment.Name))
	}
	if err := d.catalog.Declare(ctx, listingOf(deployment, d.imageEndpoint(deployment.Name))); err != nil {
		return errors.Join(err, d.removeAll(deployment.Name))
	}
	// The agent answers and is offered: a previous key left behind is revoked by the next start or removal.
	if err := d.secrets.RevokeKeysExcept(ctx, deployment.Name, granted.KeyID); err != nil {
		slog.Warn("a previous LLM key of the agent is not revoked", "agent", deployment.Name, "error", err)
	}
	return nil
}

// The produced-agent image serves AG-UI there, behind this token, which the chat reads in the vault.
const (
	agentPort     = 8084
	agentPath     = "/ag-ui"
	tokenVariable = "AGUI_TOKEN"
)

func provider(deployment Deployment) struct{ key, baseURL string } {
	return providerVariables[deployment.LLM.Provider]
}

// workloadOf is checked before any secret is drawn; its workspace, token and LLM key are added later.
func (d *Deployer) workloadOf(deployment Deployment, access ToolAccess) (Workload, error) {
	llm := provider(deployment)
	platform := []string{"AGENT_NAME", "VERSION_DIGEST", llm.baseURL, llm.key, tokenVariable}
	for _, variable := range slices.Sorted(maps.Keys(access.Env)) {
		if slices.Contains(platform, variable) || d.config.Telemetry.reserves(variable) {
			return Workload{}, fmt.Errorf("%w: a company tool's access names the platform's variable %s", ErrInvalid, variable)
		}
	}
	env := map[string]string{}
	maps.Copy(env, access.Env)
	maps.Copy(env, d.config.Telemetry.env)
	env["AGENT_NAME"] = deployment.Name
	env["VERSION_DIGEST"] = deployment.Package.Digest
	env[llm.baseURL] = d.config.LLMBaseURL
	return Workload{
		Name:     deployment.Name,
		Revision: deployment.Revision,
		Image:    d.config.AgentImage,
		Port:     agentPort,
		Path:     agentPath,
		Env:      env,
		Access:   access.Digest,
	}, nil
}

func listingOf(deployment Deployment, endpoint Endpoint) Listing {
	return Listing{Name: deployment.Name, Groups: deployment.Groups, Tools: deployment.Tools, Endpoint: endpoint}
}

// Status is nil for an agent this deployer neither runs nor starts.
func (d *Deployer) Status(ctx context.Context, name string) (*Status, error) {
	served, found, err := d.runtime.Instance(ctx, name)
	if err != nil {
		return nil, err
	}
	if attempted, ok := d.attempts.statusOf(name); ok {
		attempted.ServedRevision = served.Revision
		return &attempted, nil
	}
	if !found {
		return nil, nil
	}
	status := readyStatus(name, served)
	return &status, nil
}

func (d *Deployer) List(ctx context.Context) ([]Status, error) {
	running, err := d.runtime.Running(ctx)
	if err != nil {
		return nil, err
	}
	attempted := d.attempts.statuses()
	statuses := make([]Status, 0, len(running)+len(attempted))
	for name, status := range attempted {
		status.ServedRevision = running[name].Revision
		statuses = append(statuses, status)
	}
	for name, instance := range running {
		if _, ok := attempted[name]; !ok {
			statuses = append(statuses, readyStatus(name, instance))
		}
	}
	return statuses, nil
}

func readyStatus(name string, instance Instance) Status {
	return Status{Name: name, State: Ready, ServedRevision: instance.Revision, Endpoint: instance.Endpoint}
}

// Remove stops the agent, withdraws it from the chat and erases its secrets; nothing to do when it is not there. A
// start in progress is stopped first, so that it cannot bring the agent back afterwards.
func (d *Deployer) Remove(ctx context.Context, name string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("%w: agent name %q", ErrInvalid, name)
	}
	if err := d.checkOurs(ctx, name); err != nil {
		return err
	}
	d.attempts.forget(name)
	unlock := d.attempts.lock(name)
	defer unlock()
	return d.removeAll(name)
}

// removeAll goes on after a failure: what can be removed is, and the errors say what is left.
func (d *Deployer) removeAll(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	return errors.Join(d.runtime.Remove(ctx, name), d.withdrawDeclaration(ctx, name), d.secrets.Erase(ctx, name))
}

func (d *Deployer) withdrawDeclaration(ctx context.Context, name string) error {
	owner, err := d.catalog.OwnerOf(ctx, name)
	if err != nil || owner != Factory {
		return err
	}
	return d.catalog.Withdraw(ctx, name)
}

func (d *Deployer) checkOurs(ctx context.Context, name string) error {
	owner, err := d.catalog.OwnerOf(ctx, name)
	if err != nil {
		return err
	}
	if owner == Other {
		return ErrNotOurs
	}
	return nil
}
