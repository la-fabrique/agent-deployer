#!/usr/bin/env bash
# Starts the development stack (deployer, its runtime, Keycloak, agent registry, vault, LLM key registry) and runs the
# integration tests inside its network. Arguments go to go test, e.g. npm run stack:verify -- -run TestTheDeployerRuns.
# The stack stays up: npm run stack:down stops it.
set -euo pipefail
cd "$(dirname "$0")/.."
compose=(docker compose -f compose.yml -f compose.dev.yml -f compose.test.yml)
# The runtime creates the networks the deployer and the tests join.
scripts/agent-runtime.sh up
scripts/docker-agent-build.sh
"${compose[@]}" --profile build --profile test build --quiet dev-agent dev-llm produced-agent
"${compose[@]}" up -d --build --quiet-pull --wait agent-deployer
scripts/agent-runtime.sh apply
"${compose[@]}" run --rm integration-tests go test -tags=integration -count=1 "$@" ./internal/integration/...
