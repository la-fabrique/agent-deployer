---
status: accepted
date: 2026-12-03
elements: [dockerDeployer, publishedAgent, dockerEngine]
supersedes: null
superseded-by: null
---
# 0005. Each agent runs in a hardened container

## Context

Adapted from Agent Factory's ADR 7, reduced to the agents the deployer runs.

Docker Agent's native tools (`shell`, `filesystem`…) make agents useful; they also let an agent run any command where
it runs. Docker Agent's `serve` does not run in Docker Sandboxes yet.

## Options considered

- **No native tools**: safe, but much weaker agents.
- **Native tools on the host**: simplest, but an agent can reach anything the host can.
- **Native tools in a hardened container**: the tools stay, their reach is the container.

## Decision

Every agent runs in its own container: image user (non-root), read-only root filesystem, writable tmpfs only, no
capability, `no-new-privileges`, no host mount. It mounts only its published version, read-only, and joins only the
runtime's agents network, under the name `agent-<name>`. Docker restarts it after a crash or a host restart.

## Consequences

- An agent's commands stay inside its container, which isolates less than a VM ([R2](../README.md#accepted-risks)).
- With `shell`, an agent reaches anything on its network ([R4](../README.md#accepted-risks)).
- Moving to Docker Sandboxes when `serve` supports them is open ([P1](../README.md#open-points)).
