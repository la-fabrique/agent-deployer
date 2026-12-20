---
status: accepted
date: 2026-12-19
elements: [dockerDeployer, publishedAgent, vault, llmKeyRegistry, llm, agentChat]
supersedes: null
superseded-by: null
---
# 0003. Each agent gets its own token and LLM key, drawn by the deployer

## Context

Adapted from Agent Factory's ADR 8 (one LLM key per agent) and ADR 19 (the deployer draws the agent's token and key),
merged into the deployer's part.

The chat calls each agent with a token the agent requires. The company's LLM accepts only the keys its LLM key
registry knows. A key shared by all agents could not be revoked for one agent, nor limited to the models of its
definition. Whoever asks for the agent must never hold either secret.

## Options considered

- **A proxy of our own between agents and LLM**: central control, but one more component, and Docker Agent can
  already set the path to the LLM.
- **One key for every agent**: simple, but no per-agent revocation or model limit.
- **One key per published agent, declared in the LLM key registry**: revocable, limited to the agent's models.

## Decision

On each start of an agent, the deployer draws a token and an LLM key. It declares only the key's hash in the LLM key
registry, with the agent's name and the models of its request, and writes the token to the vault, at
`agent-tokens/<agent>`, where the chat reads it. It gives both to the agent, with the LLM's address, in the native
variables of the agent's provider. Once the new agent answers, the agent's previous keys are revoked; removing the
agent revokes its keys and erases its token.

```
deployer ──declare hash, support-rh, [claude-sonnet-4-0]──▶ LLM key registry
deployer ──agent-tokens/support-rh──▶ vault ◀──reads── chat ──token──▶ support-rh
support-rh ──<key>──▶ LLM ──key declared, model allowed?──▶ LLM key registry
```

## Consequences

- A leaked key gives only the models of one agent, and is revoked with it.
- A new revision gets a new token: the chat reads it again from the vault.
- A failed start revokes the key it declared and erases the token it wrote: nothing is left behind.
