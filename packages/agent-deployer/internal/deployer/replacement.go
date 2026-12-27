package deployer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// runLocked keeps a container that already serves the revision, from the deployer's image and with the tools' access the
// IT entered: only its declaration is renewed (groups, tools). Any other one is replaced; when that fails and the agent
// still serves the revision, its declaration is renewed all the same: a group the request withdraws must not keep the
// agent because an image or the vault is out of reach.
func (d *Deployer) runLocked(ctx context.Context, deployment Deployment) error {
	served, found, err := d.runtime.Instance(ctx, deployment.Name)
	if err != nil {
		return err
	}
	access, err := d.secrets.ToolAccess(ctx, deployment.Tools)
	if err == nil && found && d.isUpToDate(served, deployment, access) {
		if err := d.catalog.Declare(ctx, listingOf(deployment, d.servedEndpoint(deployment.Name, served))); err != nil {
			return fmt.Errorf("the agent keeps running as it was, its declaration is not renewed: %w", err)
		}
		return nil
	}
	if err == nil {
		err = d.replace(ctx, deployment, access)
	}
	// A request stopped by a newer one or by a removal no longer says who may see the agent.
	if err == nil || errors.Is(ctx.Err(), context.Canceled) {
		return err
	}
	return errors.Join(err, d.renewIfServed(deployment))
}

func (d *Deployer) isUpToDate(served Instance, deployment Deployment, access ToolAccess) bool {
	return served.Revision == deployment.Revision && served.Access == access.Digest && served.Image == d.config.AgentImage
}

// renewIfServed has its own deadline: the failure it follows may be the end of the request's.
func (d *Deployer) renewIfServed(deployment Deployment) error {
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	served, found, err := d.runtime.Instance(ctx, deployment.Name)
	if err != nil || !found || served.Revision != deployment.Revision {
		return err
	}
	return d.catalog.Declare(ctx, listingOf(deployment, d.servedEndpoint(deployment.Name, served)))
}

// replace touches the agent that runs only once its replacement can start: a missing version or image, a refused LLM key
// or a vault out of reach leaves it as it was. The new token is written last: until then the vault holds the one the
// previous container accepts, which can come back without the vault.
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
	if err := d.startAndOffer(ctx, deployment, workload); err != nil {
		return errors.Join(err, d.restorePrevious(workload, granted.KeyID))
	}
	return d.settle(ctx, workload, granted.KeyID)
}

func (d *Deployer) startAndOffer(ctx context.Context, deployment Deployment, workload Workload) error {
	if err := d.runtime.Start(ctx, workload); err != nil {
		return err
	}
	if err := d.catalog.Declare(ctx, listingOf(deployment, d.imageEndpoint(deployment.Name))); err != nil {
		return err
	}
	// A write stopped halfway would leave unknown which token the vault holds.
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	return d.secrets.StoreToken(writeCtx, workload.Name, workload.Env[tokenVariable])
}

// restorePrevious removes the agent entirely when there is no previous container or it cannot come back: a retry then
// starts from nothing.
func (d *Deployer) restorePrevious(workload Workload, newKeyID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	restored, err := d.runtime.Restore(ctx, workload)
	if err != nil {
		err = fmt.Errorf("the previous agent does not come back: %w", err)
	}
	if !restored {
		return errors.Join(err, d.removeAll(workload.Name))
	}
	return d.secrets.RevokeKey(ctx, newKeyID)
}

// settle no longer goes back: the vault holds the new token, which the previous container does not accept.
func (d *Deployer) settle(ctx context.Context, workload Workload, keyID string) error {
	settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if err := d.runtime.Settle(settleCtx, workload); err != nil {
		return fmt.Errorf("the new agent answers, but the previous one is not removed: %w", err)
	}
	// The agent answers and is offered: a previous key left behind is revoked by the next start or removal.
	if err := d.secrets.RevokeKeysExcept(settleCtx, workload.Name, keyID); err != nil {
		slog.Warn("a previous LLM key of the agent is not revoked", "agent", workload.Name, "error", err)
	}
	return nil
}
