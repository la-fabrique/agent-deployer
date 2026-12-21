---
status: superseded
date: 2026-12-21
elements: [dockerDeployer, publishedAgent, otelCollector]
supersedes: null
superseded-by: "0008"
---
# 0007. The address of the OpenTelemetry Collector is a setting of the deployer

## Context

A published agent can send OpenTelemetry traces, but the deployer builds its whole environment and gave it no collector
address. The agents run outside Compose: the installation cannot add the variable itself. The contract already has an
optional field, `telemetry.otlpEndpoint`, which the deployer ignores.

## Options considered

- **A setting of the deployer, the same for every agent**: the IT sets it once and the callers change nothing; no
  address per agent.
- **The contract's field, per deployment**: an address per agent, but every caller must know the collector and send it
  each time.
- **The setting as default, the field to override it**: covers both, but a caller can send an agent's traces elsewhere.

## Decision

The deployer reads two optional settings and gives each one that is set, unchanged and under the same standard name, to
every agent it starts:

- `OTEL_EXPORTER_OTLP_ENDPOINT`: the collector's address, http or https; the deployer does not start with another value;
- `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT`: whether the traces hold the messages and the tools' content.

A setting left out adds nothing to the agent's environment. A company tool's access may not name a variable the
installation sets. The contract does not change; `telemetry.otlpEndpoint` stays ignored.

```
IT ──OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector:4318──▶ deployer
factory ──PUT /agents/support-rh──▶ deployer ──starts with the same variable──▶ support-rh ──traces──▶ collector
```

## Consequences

- The collector must be reachable from the agents network, and the agent's image must turn its export on.
- A running agent gets a changed setting at its next start: the same revision alone does not restart it.
- With the capture on, the collector holds what people write to the agents
  ([R5](../README.md#accepted-risks)).
