---
status: accepted
date: 2026-12-24
elements: [dockerDeployer, dockerProxy, publishedAgent, vault]
supersedes: null
superseded-by: null
---
# 0012. The previous agent comes back when its replacement does not start

## Context

A replacement removed the running container, then started the new one; when that one did not answer, the agent, its
declaration and its secrets were removed. Since [ADR 11](0011-an-agent-published-again-moves-to-the-deployers-image.md),
publishing every agent again after an upgrade could remove them all because of one faulty image.

Two containers cannot answer at once: both carry the host name the registry gives the chat, and Docker would send the
chat to either. Moving that name needs the Docker API's network endpoints, which the proxy keeps closed
([docker-socket-proxy](https://github.com/Tecnativa/docker-socket-proxy/tree/v0.4.1), `NETWORKS`).

## Options considered

- **Remove, then start**: simple, but a faulty image or version removes a healthy agent.
- **Run both, then move the host name**: no interruption, but opens the network endpoints to the deployer, which widens
  [R1](../README.md#accepted-risks).
- **Stop the previous container, keep it until the new one is in place**: the agent is interrupted while the new one
  starts, but comes back; needs only the container endpoints already open.

## Decision

The deployer creates the new container as `<container>.next`, stops the previous one and starts the new one. Once it
answers, the deployer declares it, writes its token to the vault, removes the previous container and gives its name to
the new one ([Docker Engine API](https://docs.docker.com/reference/api/engine/version/v1.51.yaml), `ContainerStop`,
`ContainerRename`). On a failure before the token is written, it removes the new container, its files and its LLM key,
and starts the previous one again.

The token is written last, so that the vault still holds the one the previous container accepts. Before stopping
anything, the deployer checks that the vault is ready
([OpenBao `/sys/health`](https://openbao.org/api-docs/system/health/)).

```
support-rh (0.1.0) ──stop──▶ kept ── support-rh.next (0.2.0) answers? ──yes──▶ token, remove 0.1.0, rename
                              ▲                                  └──no──▶ remove 0.2.0 ─┐
                              └───────────────────── start again ───────────────────────┘
```

## Consequences

- An agent is removed after a failure only at its first start, or when its previous container cannot start again.
- [ADR 3](0003-each-agent-gets-its-own-token-and-llm-key-drawn-by-the-deployer.md) holds for a first start; a failed
  replacement leaves the previous agent's token and key instead of nothing.
- The agent does not answer while its replacement starts, up to `AGENT_START_TIMEOUT_SECONDS`.
- A deployer stopped in the middle of a replacement leaves the agent stopped or not yet settled: publishing it again
  repairs it.
- A vault that is ready but refuses the token interrupts the agent at each attempt. At a new revision, the registry then
  keeps the groups and tools of that revision, already declared: the deployer does not know the previous ones.
- The vault's `/sys/health` must be reachable from the deployer.
