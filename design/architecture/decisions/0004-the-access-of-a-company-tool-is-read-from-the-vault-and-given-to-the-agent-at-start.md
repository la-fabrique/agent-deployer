---
status: accepted
date: 2026-12-11
elements: [dockerDeployer, vault, publishedAgent]
supersedes: null
superseded-by: null
---
# 0004. The access of a company tool is read from the vault and given to the agent at start

## Context

Adapted from Agent Factory's ADR 14, reduced to the deployer's part.

A company tool needs values the IT alone knows: a key, an address. Docker Agent reads a value named `${env.NAME}` in a
toolset from the agent's environment when it starts. The IT enters these values in OpenBao, one entry per company
tool; the factory only reads which values exist, to block an incomplete publication.

## Options considered

- **OpenBao, one entry per company tool, entered by the IT in OpenBao itself**: no screen and no write API to build;
  the agent holds the values.
- **The `Secret` kind of the agent registry**: same place as the company tool, but no resource can refer to it.
- **An administration screen of our own**: a brick to build and secure.
- **A gateway or a proxy that adds the secret outside the agent**: the agent never holds it, but a brick to build or
  a product with its own users and teams.

## Decision

The request names the agent's company tools. The deployer reads their values from the key/value mount
`company-tools` (version 2) of the vault, one key per variable, and starts the agent with them as environment
variables, and with nothing of the other company tools. A value may not take the name of a variable the deployer sets
itself. The container keeps the digest of the versions it started with: a request for the same revision restarts the
agent only when the IT changed the access since.

```
IT ──writes company-tools/leave-balances: PAYROLL_KEY_RO, PAYROLL_API_URL──▶ vault
factory ──PUT /agents/conges { tools: [leave-balances] }──▶ deployer ──reads──▶ vault
deployer ──starts conges with PAYROLL_KEY_RO, PAYROLL_API_URL──▶ conges
```

## Consequences

- A published agent holds the secrets of its company tools ([R3](../README.md#accepted-risks)).
- A vault out of reach keeps a running agent as it was, with its previous access, and the deployer tells it.
- A company tool that signs in with OAuth cannot be prepared this way.
