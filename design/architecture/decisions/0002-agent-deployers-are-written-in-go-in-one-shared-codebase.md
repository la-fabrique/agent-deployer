---
status: accepted
date: 2026-12-11
elements: [dockerDeployer]
supersedes: null
superseded-by: null
---
# 0002. Agent deployers are written in Go, in one shared codebase

## Context

Adapted from Agent Factory's ADR 13, reduced to the deployer's part.

There is one agent deployer per runtime ([ADR 1](0001-published-agents-run-through-an-agent-deployer-one-per-runtime-behind-a-contract.md)).
The first one runs Docker containers; Docker Sandboxes micro-VMs and Kubernetes come later. Every deployer does the
same runtime-neutral work: serve the contract, draw the agent's token and write it to the vault, declare the LLM key's
hash, declare the agent in the registry. Only starting and stopping the agent differs. The rest of the platform's
backend is TypeScript.

## Options considered

- **TypeScript**: the platform's default; each runtime has an official TypeScript client, but no mature library to
  pull an OCI artifact.
- **Go**: the reference library of each runtime is Go (`docker/sandbox-sdk`, client-go, oras-go for the workspace
  artifact); one codebase shares the runtime-neutral work across every deployer.
- **Rust**: good clients (kube-rs, oci-client), but a third language and nothing to reuse.

## Decision

The agent deployers are written in Go, in one codebase: a runtime-neutral core (contract, token, vault, LLM key,
registry declaration) and one runtime adapter per deployer, the Docker one first. Each installation still runs a
single deployer, built for its runtime.

## Consequences

- A new runtime is a new adapter in the same codebase, with its reference Go library; the core is not written again.
- Nothing is shared with the factory: Keycloak access and the contract's types are written in Go.
- The deployers follow the `go-service` archetype.
