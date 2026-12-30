---
status: accepted
date: 2026-12-30
elements: [dockerDeployer, publishedAgent, agentFactory, imageRegistry]
supersedes: "0009"
superseded-by: null
---
# 0014. The contract no longer names the image nor its entry

## Context

[ADR 9](0009-the-deployer-keeps-the-image-the-agents-run-from.md) gave the image to the deployer, but kept `engine` and
`entry` in the contract, ignored, for the factory in service. The deployer also kept offering a running agent on the
port and path an earlier deployer had started it with. Nothing is in production yet: a breaking change costs nothing.

## Options considered

- **Keep both compatibilities**: earlier callers and agents keep working, but code, tests and contract carry forms
  nobody needs.
- **Remove them**: one form of the request and one address; an agent started on another address must be removed and
  deployed again.

## Decision

`engine` and `entry` leave the contract. Every agent is declared on port 8084, path `/ag-ui`.

The rest of ADR 9 stands: this repository keeps, builds, tests and releases `produced-agent`, with Docker Agent at a
pinned version. Each release of the deployer runs the image released with it, under the same version. An optional
setting, `PUBLISHED_AGENT_IMAGE`, replaces that image for the whole installation.

```
before  factory ──PUT /agents/support-rh { package, engine, entry, … }──▶ deployer ──▶ engine and entry ignored
now     factory ──PUT /agents/support-rh { package, … }──▶ deployer ──▶ support-rh, port 8084, /ag-ui
```

## Consequences

- A caller that still sends these fields is not refused: like any field outside the contract, they have no effect.
- An image set with `PUBLISHED_AGENT_IMAGE` must serve AG-UI on port 8084, path `/ag-ui`.
- The image is published before the deployer that names it, and must be public: the deployer pulls without credentials
  ([P2](../README.md#open-points)).
- The factory checks the definitions with its own Docker Agent: the two pinned versions are kept equal by hand
  ([P5](../README.md#open-points)).
