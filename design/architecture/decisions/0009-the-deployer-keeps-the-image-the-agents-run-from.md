---
status: superseded
date: 2026-12-23
elements: [dockerDeployer, publishedAgent, agentFactory, imageRegistry]
supersedes: null
superseded-by: "0014"
---
# 0009. The deployer keeps the image the agents run from

## Context

Every published agent runs from the same image, `produced-agent`: Docker Agent and nothing of the agent. The factory
kept it, built it and named it in each request, with the port and path it serves. Running an agent is the deployer's
work, and the factory in service still sends these fields.

## Options considered

- **The factory keeps the image and names it in each request**: nothing changes, but the caller decides a detail of the
  runtime and must keep it in step with the deployer.
- **The deployer keeps the image, and refuses a request that names one**: a single form of the request, but the factory
  in service stops publishing on the day the deployer is updated.
- **The deployer keeps the image, and ignores the one a request names**: both forms work; a caller that names another
  image is not told that it is ignored.

## Decision

This repository keeps, builds, tests and releases `produced-agent`, with Docker Agent at a pinned commit. Each release
of the deployer runs the image released with it, under the same version, and reaches it on port 8084, path `/ag-ui`.
An optional setting, `PUBLISHED_AGENT_IMAGE`, replaces that image for the whole installation, for example with a
company's mirror or the test agent.

In the contract, `engine` and `entry` are optional and ignored, whatever they hold.

```
before  factory ──PUT /agents/support-rh { package, engine, entry, … }──▶ deployer ──▶ support-rh, image of the request
now     factory ──PUT /agents/support-rh { package, … }──▶ deployer 0.2.0 ──▶ support-rh, produced-agent:0.2.0
```

## Consequences

- A caller no longer knows Docker Agent's image, port or path.
- The image is published before the deployer that names it, and must be public: the deployer pulls without credentials
  ([P2](../README.md#open-points)).
- The same revision still restarts nothing: a running agent gets the new image at its next start
  ([P4](../README.md#open-points)).
- The factory checks the definitions with its own Docker Agent: the two pinned commits are kept equal by hand
  ([P5](../README.md#open-points)).
