---
status: accepted
date: 2026-12-23
elements: [dockerDeployer, agentFactory, definitionsVolume, publishedAgent]
supersedes: null
superseded-by: null
---
# 0010. The deployer reads the published versions in the factory's database

## Context

[ADR 1](0001-published-agents-run-through-an-agent-deployer-one-per-runtime-behind-a-contract.md) has the factory freeze
each published version on a volume it shares with the deployer, which mounts the version's folder in the agent. The
factory now keeps the agents in PostgreSQL and no longer writes on a volume: it opens to the deployer a view of the
published versions, `agent_files_v1.published_version_files`, one row per file. This changes where the Docker deployer
finds a version; the rest of ADR 1 holds.

The agent still needs files to mount, and Docker must be able to start it again without the deployer or the database.
The deployer has a read-only root and reaches only the container and image endpoints of Docker.

## Options considered

- **A volume of the deployer, one folder per start, mounted by subpath**: the Docker proxy opens nothing more and an
  agent restarts alone; the deployer has to remove the folders itself.
- **The files copied into the container through the Docker API**: no volume, but Docker refuses to copy into a container
  whose root is read-only, which is part of the hardening ([ADR 5](0005-each-agent-runs-in-a-hardened-container.md)).
- **One volume per agent**: removed with its agent, but the proxy would have to open the volume endpoints, and a helper
  container would have to fill it.
- **The agent reads the database itself when it starts**: no copy, but every agent would hold an access to the versions of
  the others and would not restart while the database is down.

## Decision

At each start, before it touches the running agent, the deployer:

1. reads all the files of the version in one `SELECT`, with a role that only reads that view (`FACTORY_DATABASE_URL`);
2. checks each path and the digest of the whole, computed as the factory does;
3. creates the files in a new folder of its own volume (`AGENT_FILES_VOLUME`), which the agent mounts read-only by subpath.

A failure up to there ends the deployment with its reason and leaves the running agent as it is. Once the new container
answers, the agent's other folders are removed; removing the agent removes them all.

```
factory ──writes version 7f60…──▶ its database
factory ──PUT /agents/support-rh { support-rh, 7f60… }──▶ deployer ──SELECT──▶ factory's database
deployer ──creates support-rh/start-123/──▶ its volume ◀──mounts support-rh/start-123/ read-only── support-rh
```

`DEFINITIONS_VOLUME` disappears. An agent started from the shared volume by an earlier deployer is not taken over:
installations start from scratch.

## Consequences

- The deployer needs the database only to start an agent: it lists, keeps and removes the agents without it.
- Two starts never share a folder, even for the same version.
- The deployer depends on a view of the factory, versioned by its schema: an incompatible change is a new schema.
- A company pipeline that calls the deployer without the factory must publish its version in that view too.
- The volume holds a copy of what runs: losing it stops the agents at their next restart, until they are deployed again.
