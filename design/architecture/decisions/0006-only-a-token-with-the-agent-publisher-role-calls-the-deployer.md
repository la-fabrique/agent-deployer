---
status: accepted
date: 2026-12-12
elements: [dockerDeployer, keycloak, agentFactory]
supersedes: null
superseded-by: null
---
# 0006. Only a token with the agent-publisher role calls the deployer

## Context

Recorded when the deployer left Agent Factory: the rule was set in its code and configuration, following Agent
Factory's ADR 18 (a realm role gives a right on the platform, a group names a team; a service holds a role of its
own), without an ADR of its own. Calling the deployer runs code on the company's runtime.

## Options considered

No alternative was weighed: the platform's services already authenticate with Keycloak tokens and service roles.

## Decision

Every call but `/health` carries a Keycloak token, signed by the realm, for the audience `agent-deployer`, with the
realm role `agent-publisher`. Without a valid token the deployer answers 401; without the role, 403. The role is held
by services only: the factory, a company pipeline, and the deployer itself to write the registry.

```
factory (agent-publisher) ──token, aud agent-deployer──▶ deployer ──▶ 202
Jean (resource-admin) ──token, aud agent-deployer──▶ deployer ──▶ 403
```

## Consequences

- The deployer reads Keycloak's keys at the first call: it starts without waiting for Keycloak.
- Any service with the role may run any agent: owning an agent is not checked ([P3](../README.md#open-points)).
