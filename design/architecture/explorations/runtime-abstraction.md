# Exploration: one deployment contract, one deployer per runtime

Status: settled by [ADR 1](../decisions/0001-published-agents-run-through-an-agent-deployer-one-per-runtime-behind-a-contract.md); contract in
[agent-deployer.openapi.yaml](../contracts/agent-deployer.openapi.yaml). Kept for the reasoning. Written in Agent Factory,
when the deployer was one of its packages: its file paths, ADR numbers and H/P points are those of
[Agent Factory's architecture](https://github.com/la-fabrique/agent-factory/blob/main/design/architecture/README.md).

## Question

Published agents will run on hardened containers (today), Docker Sandboxes micro-VMs (`sbx`) or Kubernetes. What
must the factory push to the brick that runs them and read back from it, so that changing the runtime changes no
other brick (factory, assistant, chat, vault, LLM key registry)?

## Direction taken

- **One runtime per installation.** A company installs the platform for one runtime and runs only on it. No mix of
  runtimes in one installation.
- **An agent deployer, apart from factory-api.** It alone runs the published agents and holds the runtime's
  credentials. It is replaced as a whole when the runtime changes: first a Docker deployer, in the image of today's
  publication; later an `sbx` deployer, a Kubernetes deployer.
- **An OpenAPI contract between factory-api and the deployer**, versioned, in `contracts/`. Every deployer serves
  the same contract.

Paul republishes `support-rh`:

```
Paul ──▶ assistant ──▶ factory-api ──PUT /agents/support-rh──▶ agent deployer
                         (build)        (contract)              (run)
                                                                  │ starts the agent its way:
                                                                  │ container, micro-VM or pod
                                                                  ▼
                                                          support-rh answers in AG-UI
```

The company moves from containers to micro-VMs: it installs the `sbx` deployer in place of the Docker one. The
factory pushes every published agent again (`PUT`, same contract); nothing else changes.

## Today

| Where | What binds to Docker |
| :-- | :-- |
| `factory-api/.../registry-agent-deployments.ts:120-127` | The factory writes Docker details: volume, subpath, tmpfs, plain `env`. |
| `factory-api/.../llm-access.ts:52` | The factory picks the provider's variable names (`ANTHROPIC_BASE_URL`). |
| `factory-api/.../docker-agent-eval.ts:56-60` | The factory starts the evaluation containers itself (ADR 14). |
| `agent-registry/internal/docker/` | The registry runs the agents: token, vault, LLM key, revisions and containers mixed in one adapter. |
| `compose.runtime.yml`, `scripts/remove-published-agents.sh` | Test and dev tooling bound to Docker. |

The registry can become a catalog only: its `External` runtime (`internal/external/adapter.go`) starts nothing and
publishes the address it is given. The chat keeps reading the registry.

## The contract

The factory says **what** an agent needs, by names and references; the deployer decides **how**. No value of a
secret, no path, no volume, no provider-specific variable crosses it.

### Pushed: the deployment request (one per agent)

| # | Item | Content | Today |
| :-- | :-- | :-- | :-- |
| 1 | Identity | Agent name, revision. The revision covers the definition and the names of 9-10, not their values. | yes |
| 2 | Engine | Docker Agent version, pinned, and where to pull it from ([P10](https://github.com/la-fabrique/agent-factory/blob/main/design/architecture/README.md#open-points)). | image tag |
| 3 | Definition | A reference to the agent's whole workspace (definition, `AGENTS.md`, skills), by digest: a package of our own, since `docker agent share push` carries the YAML only ([H3](https://github.com/la-fabrique/agent-factory/blob/main/design/architecture/README.md#hypotheses-to-confirm)). | volume mount |
| 4 | Entry | Protocol (AG-UI), port and path. | yes |
| 5 | Inbound auth | `static` (the deployer draws a token and writes it to the vault for the chat) or `oidc` (audience). | yes |
| 6 | Audience | Groups that see the agent in the chat. | yes (annotation) |
| 7 | LLM access | Provider and models; the deployer draws the key, declares it to the LLM key registry. | partly (env names) |
| 8 | Tools | Validated MCP servers by name, as in the registry. | yes |
| 9 | Variables | Company variables by name, agent variables as name and value. | plain `env` |
| 10 | Secrets | Company secrets by name; each has its destination in the company settings. | no |
| 11 | Egress | Allowed destinations: tools, secret destinations, LLM. | no (open network) |
| 12 | Needs | Native tools used (`shell`, `filesystem`), scratch space, CPU and memory, start timeout. | tmpfs, timeout |
| 13 | Required guarantees | Secret never in the agent, egress limited to 11, isolation level. | no |
| 14 | Telemetry | Where to export traces. | registry `Runtime` |

### Read back

| # | Item | Content | Today |
| :-- | :-- | :-- | :-- |
| 15 | State | Starting, ready, degraded, failed, with a reason Paul can read. | yes |
| 16 | Served revision | Which revision answers now. | yes |
| 17 | Endpoint | The AG-UI address the chat can reach (https outside development, [P9](https://github.com/la-fabrique/agent-factory/blob/main/design/architecture/README.md#open-points)). | yes |
| 18 | Guarantees | Once per installation: which of 13 the deployer keeps. | no |
| 19 | Logs | The agent's logs. | no |
| 20 | Removal | Confirmed teardown: token erased, LLM key revoked. | yes |
| 21 | Short runs | One example run for an evaluation: input, transcript, result, then teardown. | factory-api |

### Operations

| Operation | Use |
| :-- | :-- |
| `GET /guarantees` | Item 18; the factory refuses to publish an agent whose required guarantees are missing. |
| `PUT /agents/{name}` | Items 1-14, idempotent: same revision, nothing restarts. Also how a new deployer gets every agent. |
| `GET /agents`, `GET /agents/{name}` | Items 15-17; the list lets the factory push what a new deployer lacks. |
| `DELETE /agents/{name}` | Item 20. |
| `GET /agents/{name}/logs` | Item 19. |
| `POST /runs` | Item 21, for evaluations. |

The deployer is disposable: the desired state (which agents are published, at which revision) lives in the registry's
catalog, outside it.

### How three deployers keep it

| Item | Docker deployer | `sbx` deployer | Kubernetes deployer |
| :-- | :-- | :-- | :-- |
| 3 Definition | pull the package or mount it | `docker agent --sandbox` stages kits | init container pulls the package |
| 10 Secrets | an egress proxy injects them (to build) | native credential proxy (`sbx secret set-custom`, experimental) | an egress proxy injects them (to build) |
| 11 Egress | proxy-only network (to build) | native deny-by-default policy | `NetworkPolicy` plus egress proxy |
| 17 Endpoint | container on the agents network | `sbx port publish` | `Service` (plus `Ingress`) |
| 21 Short runs | `docker run` | a short-lived sandbox (to confirm) | `Job` |

### Third party: the company settings store

The deployer, not the factory, turns names into values:

```
factory-api ──names──▶ agent deployer ──value of?──▶ settings store (IT, vault)
                           │ variable: value given to the agent
                           └ secret: value given only to the egress proxy or sbx,
                             with its destination
```

- The store holds each setting's value and, for a secret, its destination. The IT writes it; nothing else does.
- A new value: the injecting brick reads it again (`sbx` applies it live); the agent restarts only for a variable.
  This is why the revision (item 1) does not cover values.

## Settled and open points

- **Who tells the chat**: the deployer declares the agent in the registry and keeps it true (ready, down, removed).
- **Neutral work**: assumed in the deployer (agent token, LLM key); the settings store gives values.
- **Published list at swap time**: the registry's catalog; the factory reads it and sends every agent again.
- **The first deployer**: [P17](https://github.com/la-fabrique/agent-factory/blob/main/design/architecture/README.md#open-points).
- **Required guarantees**: [P16](https://github.com/la-fabrique/agent-factory/blob/main/design/architecture/README.md#open-points).
- **Evaluations**: move to `POST /runs` in a later decision.

## Specs

- Sheets that name the runtime under their decisions or scope: `publish-an-agent` ("hardened container",
  "definition from the volume") and `describe-an-agent` ("hardened container"). Their scenarios do not; the
  decision moves to the ADR.
- The scenarios name no runtime: they replay unchanged on each deployer.
- Test tooling bound to Docker (`remove-published-agents.sh`, the definitions volume read by the steps) moves behind
  the contract.
- Missing need, to add to the roadmap with the user's agreement: "When the company changes runtime, Marie's agents
  keep answering in the chat."

## Hypotheses

- [H2](https://github.com/la-fabrique/agent-factory/blob/main/design/architecture/README.md#hypotheses-to-confirm): `sbx` hosts a long-lived AG-UI agent on a Linux server.
- [H3](https://github.com/la-fabrique/agent-factory/blob/main/design/architecture/README.md#hypotheses-to-confirm): the agent's workspace travels as one OCI artifact of our own.
