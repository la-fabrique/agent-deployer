# Development

The agent deployer runs the agents a company publishes on its runtime: it serves the deployer contract, draws each
agent's token and LLM key, starts the agent and declares it in the agent registry. This repository holds the Docker
deployer. Architecture: `design/architecture/` ([model](../design/architecture/workspace.html),
[decisions](../design/architecture/decisions/), [contract](../design/architecture/contracts/agent-deployer.openapi.yaml)).

## Layout

| Package | Content |
|---|---|
| `packages/agent-deployer` | the deployer (Go module, archetype `go-service`): `cmd/agent-deployer` and `internal/`, detailed below |
| `packages/produced-agent` | the image every published agent runs from: Docker Agent (`serve ag-ui` on port 8084, path `/ag-ui`), at the Docker release pinned in its `Dockerfile`; `test/definitions` holds the agent its test starts |
| `packages/dev-llm` | stands in for the company's LLM (streamed Anthropic Messages API) in the test of `produced-agent`: repeats the message it is sent |
| `packages/dev-agent` | stands in for the produced-agent image in the deployer's integration tests: serves port 8084 behind its token and tells what it was started with; stops when its version holds no definition |
| `packages/dev-registry-llm-key` | stands in for the company's LLM key registry (management API, [contract](../design/architecture/contracts/llm-key-registry.openapi.yaml)); `PUT /scenario` with `dev`, `read-only` or `unreachable` |
| `packages/iam-keycloak` | development Keycloak image and realm `agents` |
| `packages/vault-openbao` | development OpenBao configuration: mounts, policies and tokens |

In `packages/agent-deployer`:

| Path | Content |
|---|---|
| `cmd/agent-deployer/main.go` | reads the configuration and assembles the rest; `agent-deployer healthcheck <host:port>` is the container healthcheck (the image has no shell) |
| `internal/contract` | the HTTP contract and the check of each caller's token |
| `internal/deployer` | the runtime-neutral core: requests, states, secrets, replacement and removal |
| `internal/factory` | reads the published versions in the factory's database and checks their digest |
| `internal/docker` | the Docker runtime, through the Docker Engine API, and the agents' files on the deployer's volume |
| `internal/registry` | declares and withdraws the agents in the agent registry, on its `External` runtime |
| `internal/secrets` | the vault (agent tokens, company tools' access) and the LLM key registry |
| `internal/keycloak` | checks the callers' tokens and gets the deployer's own |
| `internal/integration` | integration tests (build tag `integration`) against the running stack |

## Commands

| Command | Effect |
|---|---|
| `npm run stack:up` | the runtime, then the deployer and the company's systems standing in, all in memory: deployer on http://localhost:12123, registry on http://localhost:12122, Keycloak on http://localhost:8180, OpenBao on http://localhost:8200, LLM key registry on http://localhost:15002 (`AGENT_DEPLOYER_PORT`, `AGENT_REGISTRY_PORT`, `KEYCLOAK_PORT`, `OPENBAO_PORT`, `LLM_KEY_REGISTRY_PORT` move the host ports) |
| `npm run stack:down` | removes the published agents, the stack and the runtime |
| `npm run check [-- <package>]` | for each Go package: gofmt, go vet (integration tests included), unit tests, file layout and size |
| `npm run fix` | gofmt on every file |
| `npm test` | unit tests only |
| `npm run stack:verify [-- -run <regexp>]` | starts the stack if needed, builds `dev-agent`, `dev-llm` and `produced-agent` and runs the integration tests inside its network; the stack stays up |
| `npm run ci:check`, `npm run ci:stack` | what the CI jobs `check` and `integration` run |
| `npm run image:build` | builds the image `ghcr.io/la-fabrique/agent-deployer/agent-deployer:dev` |
| `npm run produced-agent:build` | builds the image `ghcr.io/la-fabrique/agent-deployer/produced-agent:dev`, which a deployer built locally runs |
| `npm run adr:compact [-- --apply]` | ADR compaction (skill `compact-adrs`) |
| `npm run worktree:merge -- <worktree>` | merges a worktree into main (skill `merge-worktree`) |

Requirements: Docker with Compose, Go (version of `packages/agent-deployer/go.mod`), `jq` and `curl`; Node only for
the npm scripts.

### Stack

```
                         control network                agents network
caller ──PUT /agents──▶ agent-deployer ──▶ agent-docker-proxy ──▶ Docker ──▶ agent-<name> ◀── chat, tests
                          │  │  │  └──▶ Keycloak (its token, the callers' tokens)
                          │  │  └─────▶ agent-registry (declares the agent on the External runtime)
                          │  └────────▶ OpenBao (writes agent-tokens/<name>, reads company-tools/<tool>)
                          ├───────────▶ dev-registry-llm-key (declares the key's hash, revokes the previous ones)
                          └───────────▶ postgres, database factory (reads the published versions)
```

- The runtime (`compose.runtime.yml`) is its own Compose project, `<project>-runtime`, started first by
  `scripts/agent-runtime.sh up`: it creates the `agents` and `control` networks. `scripts/agent-runtime.sh apply`
  declares the `external` runtime in the registry once it is up.
- The agents are started by the deployer, not by Compose: `scripts/remove-published-agents.sh` removes them by their
  label `ai-build.project=<project>`, before the stack goes down.
- At each start, the deployer reads the version in `agent_files_v1.published_version_files` of the factory's database and
  creates its files in `<agent>/start-<n>/` of its own volume (`<project>_deployer-agent-files`), which the agent mounts
  read-only. In this repository, `compose.dev.yml` creates that table in place of the factory's view, from the factory's
  [contract](../design/architecture/contracts/agent-files.v1.sql), and the integration tests fill it. The contract is an
  exact copy of the same file in Agent Factory: copy it again when it changes there, never edit it here. A version
  must exist before its agent is deployed. `npm run stack:down` removes the volume.
- The agent can run by its path a file the factory tells `executable` (its content starts with `#!`), and no other. With a
  factory that does not serve this column yet, the agent starts but none of its files can be run by its path.
- `LLM_BASE_URL` defaults to an address that answers nothing: `dev-agent` calls no LLM. To deploy a real agent, set it
  and run `npm run produced-agent:build` first.

The integration tests run in a `golang` container of the Compose network (`compose.test.yml`), on the `agents` network
too: they reach Keycloak at the address the deployer knows, and each agent at the address the chat would use. They
stand in for the factory (`agent-publisher` client), the chat (reads the tokens in the vault) and the IT (enters the
company tools' access). The deployer runs `dev-agent` there; `produced-agent` is tested apart, started by Compose as the
deployer would start it, with `dev-llm` as its LLM.

### Images

A push to main and a `vX.Y.Z` tag publish `produced-agent`, then `agent-deployer`, under the same tags. The deployer's
image is built with the name of the produced-agent image it runs (`RELEASED_AGENT_IMAGE`): `X.Y.Z` for a release,
`sha-<commit>` for main. Agent Factory checks the definitions with the Docker Agent it pins itself: move the
version in `packages/produced-agent/Dockerfile` with the factory's.

### Programs of an agent

The scripts and skills of a published agent may call these programs, beside the basic commands of Debian (`sed`, `grep`,
`tar`…):

| Program | Version |
|---|---|
| `bash`, `curl`, `git`, `jq`, `python3` (standard library only, no `pip`) | those of Debian 12 |
| `gh` | pinned in `packages/produced-agent/Dockerfile`; it reaches GitHub only with a token in the agent's environment |
| `node`, `npm` | Node.js LTS, pinned in `packages/produced-agent/Dockerfile`, with the npm it ships |

`git config --global` and `gh` write their settings in `/tmp`, in memory and lost when the agent restarts. No identity is
set: a script that commits first sets `user.name` and `user.email`.

`npm install` works in `/work` or `/tmp`, in memory and lost when the agent restarts; `npm install -g` fails, the root is
read-only. Nothing in these folders can be run by its path (`noexec`): the commands of an installed package fail, through
`npx` or an npm script too. Call the package from `node`: `node node_modules/<package>/<file>.js`.

A deployment names those its agent calls in `needs.programs`. The deployer refuses (409) a program outside this list, and
its answer names the missing ones and the list. It does not read the definition: without `needs.programs`, nothing is
checked and the agent fails at its first call. Name only programs of the table: a basic command would be refused.

To add a program, change together `packages/produced-agent/Dockerfile`, `AgentPrograms` in
`internal/deployer/deployment.go` and this table; the integration test runs each program of `AgentPrograms`.

## Configuration

| Variable | Meaning |
|---|---|
| `KEYCLOAK_ISSUER` | issuer of the company's Keycloak realm, required |
| `DEPLOYER_AUDIENCE` | audience a caller's token must carry, `agent-deployer` by default; the token must also carry the realm role `agent-publisher` |
| `DEPLOYER_CLIENT_ID`, `DEPLOYER_CLIENT_SECRET` | the deployer's own client, required; its token writes the agent registry |
| `AGENT_REGISTRY_URL` | the agent registry, required |
| `AGENT_REGISTRY_SCOPE` | scope of the deployer's token for the registry, `agent-registry` by default |
| `AGENT_REGISTRY_RUNTIME` | the registry's `External` runtime the agents are declared on, `external` by default |
| `OPENBAO_URL`, `OPENBAO_TOKEN` | the vault and the deployer's token, required: writes `agent-tokens/<agent>` (kv v1), reads `company-tools/<tool>` (kv v2) |
| `LLM_KEY_REGISTRY_URL` | management API of the LLM key registry, required |
| `LLM_BASE_URL` | the LLM the agents call, given to them in the native variable of their provider, required |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | the company's OpenTelemetry Collector, for example `http://otel-collector:4318`, given to every agent; it must be reachable from the agents network. Without it, the agents get no address |
| `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT` | given as it is to every agent: `true` puts the messages and the tools' content in the traces; without it, the agents get no value |
| `DOCKER_API_URL` | the Docker proxy, required |
| `AGENTS_NETWORK` | the network the agents join, required |
| `AGENTS_PROJECT` | prefixes the containers' names and labels them, required |
| `FACTORY_DATABASE_URL` | the factory's PostgreSQL database, required; its role only needs to read `agent_files_v1.published_version_files` |
| `AGENT_FILES_VOLUME` | the Docker name of the volume mounted on `/agent-files` in the deployer, where it creates the agents' files, required. The deployer inspects its own container at startup and stops if another volume is mounted there or if it cannot write in it: do not set `hostname` on its container |
| `AGENT_START_TIMEOUT_SECONDS` | how long an agent may take to answer, 60 by default |
| `PUBLISHED_AGENT_IMAGE` | the image every agent runs from, which must serve AG-UI on port 8084, path `/ag-ui`, and hold the [programs of an agent](#programs-of-an-agent), which the deployer does not check; by default the produced-agent image released with the deployer |
| `DEPLOYER_ADDRESS` | listen address, `:8080` by default |

What other systems read, and must not change without a decision: the contract, the vault paths
`agent-tokens/<agent>` (field `token`) and `company-tools/<tool>`, the registry annotations
`la-fabrique.github.io/published-by`, `groups` and `auth`, the containers' labels `ai-build.*`, and the variables given
to an agent (`AGENT_NAME`, `VERSION_DIGEST`, `AGUI_TOKEN`, `ANTHROPIC_API_KEY`, `ANTHROPIC_BASE_URL`, and,
when the deployer has them, `OTEL_EXPORTER_OTLP_ENDPOINT` and `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT`).

An upgrade of the deployer restarts no agent. An agent moves to the deployer's new image at its next publication, even at
the same revision: the deployer compares the image's name with the one the container was created from, so another image
under the same tag goes unnoticed.

A replaced agent is stopped while the new one starts, as the container `<name>.next`. When the new one does not answer,
the previous one starts again with its token and the deployment fails, to be sent again. While the image cannot be pulled
or the vault is out of reach (`/v1/sys/health`), the agent is not stopped. In all these cases, a request at the revision
that runs still has its groups and tools declared.

A changed OpenTelemetry setting reaches a running agent only at its next start: a new revision, a changed access of its
tools or a new image. The same revision alone does not restart it.

Once `OTEL_EXPORTER_OTLP_ENDPOINT` is set, a deployment fails when the access of one of its tools
(`company-tools/<tool>`) names an `OTEL_EXPORTER_OTLP_*` variable or `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT`.

## Development realm

| Client or user | Role | Use |
|---|---|---|
| `agent-deployer` | `agent-publisher` | the deployer's own client, writes the registry |
| `agent-publisher` | `agent-publisher` | the factory or a company pipeline: calls the deployer, declares the `external` runtime |
| `jean` (client `company-tools-cli`, password `jean`) | `resource-admin` | a person of the IT; the deployer refuses him (403) |

Vault tokens (`packages/vault-openbao/openbao.hcl`): `dev-agent-deployer-vault-token` for the deployer,
`dev-integration-tests-vault-token` for the tests (reads the agents' tokens, writes the company tools' access).
