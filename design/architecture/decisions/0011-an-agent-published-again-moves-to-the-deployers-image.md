---
status: accepted
date: 2026-12-24
elements: [dockerDeployer, publishedAgent]
supersedes: null
superseded-by: null
---
# 0011. An agent published again moves to the deployer's image

## Context

[ADR 9](0009-the-deployer-keeps-the-image-the-agents-run-from.md) has the deployer keep the image, so the caller's
revision no longer tells that it changed. After an upgrade that fixes a flaw in Docker Agent, an agent published again
unchanged was answered `ready` and kept the flawed image. This closes [P4](../README.md#open-points); the rest of ADR 9
holds.

## Options considered

- **Wait for a new revision or a changed access**: nothing restarts unasked, but an agent that never changes keeps a
  flawed image and nobody is told.
- **Compare the image at each request, from a label on the container**: works, but adds a label for what Docker already
  keeps, and the containers already running do not carry it.
- **Compare the image at each request, from the name Docker keeps**: no label, and it holds for the containers already
  running; only the name is compared.

## Decision

A request at the same revision keeps the container only if it also runs from the deployer's image; otherwise the agent
is replaced as for a new revision. The deployer reads the image in `Config.Image` of the inspected container, the name it
was created from ([Docker Engine API](https://docs.docker.com/reference/api/engine/version/v1.51.yaml), `ContainerConfig`).

When the agent cannot be replaced (vault out of reach, image not pulled, new container that does not answer), it stays on
its image, its declaration is renewed with the request's groups and tools, and the deployment fails with its reason.

```
support-rh runs produced-agent:0.1.0 ── deployer upgraded to 0.2.0 ──▶ nothing restarts
factory ──PUT /agents/support-rh, same revision──▶ deployer ──0.1.0 ≠ 0.2.0──▶ support-rh, produced-agent:0.2.0
```

## Consequences

- Publishing every agent again after an upgrade moves them all to the new image.
- Such a request draws a new token and a new LLM key, as any start. An image that does not start costs an interruption,
  not the agent ([ADR 12](0012-the-previous-agent-comes-back-when-its-replacement-does-not-start.md)).
- An image rebuilt under the same tag goes unnoticed: the installation names its image by a tag that does not move.
