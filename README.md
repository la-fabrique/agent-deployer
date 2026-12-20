# Agent Deployer

**Runs the AI agents your company publishes, on your own runtime, and offers them in the chat.**

> [!CAUTION]
> 🚧 **Under construction.** The contract and the configuration will change.

A company that builds AI agents needs one place that runs them: it holds the access to the runtime, draws each
agent's secrets and tells the chat where the agent answers. Agent Deployer is that place.

> *Paul publishes the HR support agent from Agent Factory. The factory sends the deployer the agent's name, its
> published version and the models it uses, nothing else. The deployer starts the agent in a hardened container,
> gives it its own LLM key and the access of its company tools, writes the token the chat needs in the vault, and
> declares the agent in Agent Registry. A minute later, Marie finds it in the chat.*

## What it does

- **One contract for every runtime.** The caller says what an agent needs, by names and references
  ([OpenAPI](design/architecture/contracts/agent-deployer.openapi.yaml)). Changing the runtime is installing another
  deployer; the first one runs Docker containers.
- **Secrets drawn on its side.** Each agent gets its own inbound token, written to the vault for the chat, and its
  own LLM key, declared by its hash only and limited to the agent's models. The caller never sees either.
- **Hardened containers.** Non-root, read-only root filesystem, no capability, only the agent's published version
  mounted read-only, reached through a Docker proxy that opens nothing but containers and images.
- **The registry kept true.** The agent is declared in [Agent Registry](https://github.com/la-fabrique/agent-registry)
  once it answers, withdrawn when it is removed; an agent the factory did not publish is never touched.
- **Disposable.** The registry lists the published agents: a new deployer gets them all sent again.

Part of the [Agent Factory](https://github.com/la-fabrique/agent-factory) platform, with
[Agent Chat](https://github.com/la-fabrique/agent-chat) and Agent Registry.

## Develop

See [docs/development.md](docs/development.md) and the architecture in [design/architecture/](design/architecture/).

## License

[Apache-2.0](LICENSE)
