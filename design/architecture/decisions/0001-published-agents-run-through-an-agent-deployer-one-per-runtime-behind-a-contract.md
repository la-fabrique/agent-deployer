---
status: accepted
date: 2026-12-19
elements: [agentDeployer, dockerDeployer, agentFactory, agentRegistry, dockerProxy, dockerEngine, publishedAgent, imageRegistry, vault, llmKeyRegistry, definitionsVolume]
supersedes: null
superseded-by: null
---
# 0001. Published agents run through an agent deployer, one per runtime, behind a contract

## Context

Adapted from Agent Factory's ADR 19 (which replaced its ADR 6), written when the deployer was one of its packages:
reduced to the deployer's part, the factory's side (copying the versions, the ready mark) stays there.

Publishing runs a ready agent and offers it in the chat. The company's agent registry lists the agents the chat
offers. Whoever starts containers holds the Docker API, which is as good as root on the host. Companies will run the
platform on several runtimes: Docker containers, Docker Sandboxes micro-VMs, Kubernetes. A company chooses one runtime
for its installation and runs only on it. Running an agent mixes runtime-neutral work (agent token, LLM key,
revisions) with what belongs to one runtime (volume, subpath, tmpfs, environment).

A creator changes an agent they published while their colleagues keep talking with the published version: a new draft
must never reach the running agent, not even when it starts again (crash, host restart).

## Options considered

- **The factory runs the agents, through a runtime port**: one service, but the factory holds the runtime's
  credentials; building and running are not apart.
- **The registry runs them, one adapter per runtime**: one place knows what runs, but every runtime is code in the
  registry, and the catalog the chat reads also holds the runtime's credentials.
- **A deployer per runtime, behind a contract**: one more service; the runtime changes by installing another deployer,
  and the factory knows only the contract.
- **Kubernetes as the only runtime**: standard tools, but neither micro-VMs nor plain containers, and a cluster for a
  few dozen agents ([H1](../README.md#hypotheses-to-confirm)).

## Decision

An agent deployer, apart from the factory and the registry, runs the published agents. Its callers use an OpenAPI
contract ([agent-deployer.openapi.yaml](../contracts/agent-deployer.openapi.yaml)) that every deployer serves: names
and references only, no secret value, no path, no runtime detail. Changing the runtime is installing another
deployer; the first one runs Docker containers.

The deployer:

1. reads the agent's request (`PUT /agents/{name}`, idempotent per revision) and starts the agent its way; a new
   revision replaces the agent once the new one answers;
2. declares the agent in the registry on its `External` runtime, with the address it answers at and its groups, and
   keeps that declaration true: ready, down, removed; it never replaces nor removes an agent the factory did not
   publish;
3. tells, once per installation, which guarantees it keeps (secret outside the agent, limited egress); the caller
   refuses an agent whose required guarantees are missing.

The factory freezes each published version of an agent's workspace into `.versions/<reference>/<digest>/`, `<digest>`
being the fingerprint of all its files; the request's package names that version. The Docker deployer, through a
proxy that opens only the Docker API's container and image endpoints:

1. pulls the agent's image when it is missing, at the pinned tag;
2. starts one hardened container per agent ([ADR 5](0005-each-agent-runs-in-a-hardened-container.md)), with that
   version of the agent's workspace read-only, and nothing else from the volume.

```
factory ──PUT /agents/support-rh { package: support-rh, <digest> }──▶ deployer ──▶ runtime: support-rh
deployer ──token──▶ vault        deployer ──key hash──▶ LLM key registry
deployer ──"support-rh answers at <address>"──▶ agent registry ◀──reads── chat
Docker deployer ──containers, images──▶ docker-proxy ──▶ Docker ──pull──▶ image registry
Docker deployer ──mounts .versions/support-rh/<digest>/ read-only──▶ support-rh
```

## Consequences

- Only the deployer has access to the runtime ([R1](../README.md#accepted-risks)).
- The registry is a catalog: it runs nothing.
- The deployer writes the registry with a Keycloak token of its own client.
- What runs is always the published version, even after a restart.
- The agent's workspace should travel as one package by reference and digest; until that package exists, the Docker
  deployer reads the published version from the definitions volume ([H2](../README.md#hypotheses-to-confirm)).
- The registry's catalog is the list of published agents: when the company replaces its deployer, the factory sends
  each one again to the new deployer. The deployer keeps no record of its own.
- Deployers are written in Go ([ADR 2](0002-agent-deployers-are-written-in-go-in-one-shared-codebase.md)).
- A private image registry needs credentials on the deployer's side ([P2](../README.md#open-points)).
