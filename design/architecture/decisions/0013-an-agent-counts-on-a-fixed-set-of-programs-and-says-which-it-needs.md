---
status: accepted
date: 2026-12-30
elements: [dockerDeployer, publishedAgent, agentFactory]
supersedes: null
superseded-by: null
---
# 0013. An agent counts on a fixed set of programs and says which it needs

## Context

An agent's scripts and skills call programs. The `produced-agent` image held only Debian's basic commands, and nothing
let an agent say what it needs: `tests-review`, which calls `git`, `gh` and `python3`, started, answered, and failed at
its first command in front of the person using it.

## Options considered

- **A fixed set in the image, contract unchanged**: simplest, but an agent that needs another program is still accepted
  and fails when it runs.
- **A fixed set, and the deployment names what it needs**: refused when it is published, and current callers keep
  working; nothing is refused until the caller fills the field.
- **One image per need**: also covers `mvn` or `go`, but several images to build, choose and maintain.

## Decision

The `produced-agent` image holds `bash`, `curl`, `gh`, `git`, `jq`, `node`, `npm` and `python3`. In the contract, the optional
`needs.programs` names the programs the agent calls. The deployer answers 409 when one is outside the set, naming the
missing ones and the set. Without the field, nothing is checked.

```
factory ──PUT tests-review, needs.programs: [git, gh, python3]──▶ deployer ──202──▶ the agent starts
factory ──PUT audit-java,   needs.programs: [git, mvn]──────────▶ deployer ──409──▶ mvn is not given
factory ──PUT support-rh,   no needs.programs───────────────────▶ deployer ──202──▶ as before
```

## Consequences

- The factory must send `needs.programs` for an agent to be refused before it runs.
- The tools of the project an agent works on (`mvn`, `go`…) stay out ([P6](../README.md#open-points)).
- An image set with `PUBLISHED_AGENT_IMAGE` must hold the same programs: the deployer does not check it.
- The image is larger, and an agent with `shell` has more programs to reach its network
  ([R4](../README.md#accepted-risks)).
- Removing a program from the set breaks the agents that call it: it takes a decision.
