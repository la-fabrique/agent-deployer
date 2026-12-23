#!/usr/bin/env bash
# Stops the stack in the order its parts hold each other: the published agents, the stack, then the runtime, whose
# networks they all join.
set -euo pipefail
cd "$(dirname "$0")/.."
scripts/remove-published-agents.sh
docker compose -f compose.yml -f compose.dev.yml -f compose.test.yml --profile test down --remove-orphans
# The published agents are gone and the deployer will not remove their files: the next start begins empty.
docker volume rm -f "$(docker compose config --format json | jq -r .name)_deployer-agent-files" >/dev/null
scripts/agent-runtime.sh down
