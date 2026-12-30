# Architecture

Overview, hypotheses, out of scope, accepted risks, open points and glossary of the agent deployer.
Model: `workspace.json`, rendered in [workspace.html](workspace.html). Decisions: `decisions/`. Contracts:
`contracts/`. Explorations: `explorations/`.
Hypotheses (H), out of scope (X), risks (R) and open points (P) are numbered continuously per category.

## Overview

The agent deployer runs the agents a company publishes on its runtime and offers them in the chat. Agent Factory, or a
company pipeline, says which agent to run through the deployer contract; the deployer draws the agent's secrets,
starts it, and declares it in Agent Registry, where Agent Chat finds it. Diagrams:
[context](workspace.html#context), [containers](workspace.html#containers),
[publish an agent](workspace.html#publishAnAgent).

### Principles

- One deployer per runtime, behind one contract; the first runs Docker containers through a proxy that opens only
  containers and images; an agent reads only its published version
  ([ADR 1](decisions/0001-published-agents-run-through-an-agent-deployer-one-per-runtime-behind-a-contract.md)).
- The Docker deployer reads each published version in the factory's database, checks it, and creates the agent's files on
  a volume of its own
  ([ADR 10](decisions/0010-the-deployer-reads-the-published-versions-in-the-factorys-database.md)).
- Go, one codebase: a runtime-neutral core and one adapter per runtime
  ([ADR 2](decisions/0002-agent-deployers-are-written-in-go-in-one-shared-codebase.md)).
- Each start draws the agent's own token, written to the vault for the chat, and its own LLM key, declared by its hash
  and limited to its models ([ADR 3](decisions/0003-each-agent-gets-its-own-token-and-llm-key-drawn-by-the-deployer.md)).
- The access of the agent's company tools is read from the vault and given at start, nothing of the other tools
  ([ADR 4](decisions/0004-the-access-of-a-company-tool-is-read-from-the-vault-and-given-to-the-agent-at-start.md)).
- Each agent runs in a hardened container ([ADR 5](decisions/0005-each-agent-runs-in-a-hardened-container.md)).
- Only a token with the `agent-publisher` role calls the deployer
  ([ADR 6](decisions/0006-only-a-token-with-the-agent-publisher-role-calls-the-deployer.md)).
- The address of the company's OpenTelemetry Collector is a setting of the deployer, given to every agent;
  a tool's access cannot change it ([ADR 8](decisions/0008-a-tools-access-cannot-change-the-telemetry-of-an-installation-that-has-a-collector.md)).
- The deployer keeps the image every agent runs from, and each release runs the image released with it
  ([ADR 14](decisions/0014-the-contract-no-longer-names-the-image-nor-its-entry.md)); a running agent moves to it at its next
  publication, even unchanged
  ([ADR 11](decisions/0011-an-agent-published-again-moves-to-the-deployers-image.md)).
- An agent may count on a fixed set of programs; one that says it needs another is refused when it is published
  ([ADR 13](decisions/0013-an-agent-counts-on-a-fixed-set-of-programs-and-says-which-it-needs.md)).
- A replaced agent is kept, stopped, until the new one answers, and comes back when it does not
  ([ADR 12](decisions/0012-the-previous-agent-comes-back-when-its-replacement-does-not-start.md)).

Exploration of the other runtimes: [runtime abstraction](explorations/runtime-abstraction.md).

## Hypotheses to confirm

- **H1.** A few dozen published agents after one year: a single Docker host and one volume are enough.
- **H2.** The agent's whole workspace (definition, `AGENTS.md`, skills) travels as one OCI artifact, which every
  deployer pulls; until then the Docker deployer reads the published version in the factory's database
  ([ADR 10](decisions/0010-the-deployer-reads-the-published-versions-in-the-factorys-database.md)).

## Out of scope

- **X1.** Building, checking and evaluating an agent: Agent Factory.
- **X2.** Keeping the conversations with an agent: Agent Chat.
- **X3.** A runtime other than Docker (micro-VMs, Kubernetes), and moving the agents to it.

## Accepted risks

- **R1.** The deployer reaches the Docker API's container and image endpoints through the Docker proxy
  ([ADR 1](decisions/0001-published-agents-run-through-an-agent-deployer-one-per-runtime-behind-a-contract.md)): a
  deployer flaw can create a container that mounts the host, pull any image or remove images.
- **R2.** A container isolates less than a VM ([ADR 5](decisions/0005-each-agent-runs-in-a-hardened-container.md)): a
  kernel or Docker flaw reaches the host.
- **R3.** An agent holds the secrets of its tools
  ([ADR 4](decisions/0004-the-access-of-a-company-tool-is-read-from-the-vault-and-given-to-the-agent-at-start.md)): a
  program it starts, such as `shell`, reads every value given at start. The deployer tells it: `secretOutsideAgent` is
  false.
- **R4.** With `shell`, an agent reaches anything on the agents network, beyond the tools of its definition
  ([ADR 5](decisions/0005-each-agent-runs-in-a-hardened-container.md)). The deployer tells it: `limitedEgress` is
  false.
- **R5.** When the installation turns the capture of messages on
  ([ADR 8](decisions/0008-a-tools-access-cannot-change-the-telemetry-of-an-installation-that-has-a-collector.md)), the collector
  holds what people write to the agents and the tools' content. It is off by default.

## Open points

- **P1.** Move to Docker Sandboxes when Docker Agent's `serve` supports them
  ([ADR 5](decisions/0005-each-agent-runs-in-a-hardened-container.md)).
- **P2.** Pulling an agent's image from a private image registry: how the deployer gets the credentials
  ([ADR 1](decisions/0001-published-agents-run-through-an-agent-deployer-one-per-runtime-behind-a-contract.md))?
- **P3.** Any service with the `agent-publisher` role may run or remove any agent the factory published: should the
  deployer know which caller published which agent
  ([ADR 6](decisions/0006-only-a-token-with-the-agent-publisher-role-calls-the-deployer.md))?
- **P4.** Closed: a request at the same revision also replaces an agent that runs from another image
  ([ADR 11](decisions/0011-an-agent-published-again-moves-to-the-deployers-image.md)).
- **P5.** How the factory, which checks the definitions, and the deployer, which runs them, stay on compatible versions
  of Docker Agent: today each pins its own, kept in step by hand
  ([ADR 14](decisions/0014-the-contract-no-longer-names-the-image-nor-its-entry.md)).

- **P6.** How an agent that works on a project gets that project's tools (`mvn`, `go`…), which the fixed set does not hold
  ([ADR 13](decisions/0013-an-agent-counts-on-a-fixed-set-of-programs-and-says-which-it-needs.md))?

## Glossary

- **Published agent**: an agent the factory, or a company pipeline, asked the deployer to run; the registry marks it
  `la-fabrique.github.io/published-by: factory`.
- **Revision**: the caller's name for what it asks to run; it changes with the published version or the names of the
  agent's settings, never with a value.
- **Published version**: the files of an agent's workspace as they were published, named by the agent and their digest;
  the factory's database keeps them and they never change.
- **Produced-agent image**: the image every published agent runs from, Docker Agent at a pinned release and the programs
  an agent may count on; it holds nothing of the agent.
- **Company tool**: a tool the IT prepared for the company's agents, whose access is kept in the vault.
- **Guarantees**: what a deployer keeps for every agent of its installation (secret outside the agent, limited
  egress, isolation).
- **Runtime**: where the agents run (Docker containers, micro-VMs, Kubernetes); one per installation.
