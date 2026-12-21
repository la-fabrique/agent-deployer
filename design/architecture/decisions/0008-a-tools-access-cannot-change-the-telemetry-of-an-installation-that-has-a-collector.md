---
status: accepted
date: 2026-12-21
elements: [dockerDeployer, publishedAgent, otelCollector]
supersedes: "0007"
superseded-by: null
---
# 0008. A tool's access cannot change the telemetry of an installation that has a collector

## Context

The address of the OpenTelemetry Collector is a setting of the deployer. A company tool's access could not name a
variable the installation sets, but could name the others. Two gaps followed:

- `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` wins over `OTEL_EXPORTER_OTLP_ENDPOINT` in the OpenTelemetry specification: a
  tool's access could send an agent's traces to another collector;
- with the capture of messages left unset, a tool's access could turn it on, although it is meant to be off by default.

## Options considered

- **Refuse only the variables the installation sets**: the simplest rule, but it leaves both gaps.
- **Refuse the exporter's variables and the capture once the installation has a collector**: closes both gaps; a tool
  that brings its own exporter settings no longer starts on such an installation.

## Decision

The deployer reads two optional settings and gives each one that is set, unchanged and under the same standard name, to
every agent it starts:

- `OTEL_EXPORTER_OTLP_ENDPOINT`: the collector's address, http or https; the deployer does not start with another value;
- `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT`: whether the traces hold the messages and the tools' content.

A setting left out adds nothing to the agent's environment. A company tool's access may not name a variable the
installation sets. Once the collector's address is set, it may not name any `OTEL_EXPORTER_OTLP_*` variable nor the
capture either, set or not: the deployment fails and names the variable. The contract does not change;
`telemetry.otlpEndpoint` stays ignored.

```
IT ──OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector:4318──▶ deployer
vault, tool rh-documents ──OTEL_EXPORTER_OTLP_TRACES_ENDPOINT=http://elsewhere:4318/v1/traces──▶ deployer
factory ──PUT /agents/support-rh──▶ deployer ──▶ failed: the access names OTEL_EXPORTER_OTLP_TRACES_ENDPOINT
```

## Consequences

- The collector must be reachable from the agents network, and the agent's image must turn its export on.
- A running agent gets a changed setting at its next start: the same revision alone does not restart it.
- With the capture on, the collector holds what people write to the agents
  ([R5](../README.md#accepted-risks)).
- Without a collector's address, a tool's access may still bring its own telemetry variables.
