#!/usr/bin/env bash
# Stops the stack in the order its parts hold each other: the published agents, the stack, then the runtime, whose
# networks they all join.
set -euo pipefail
cd "$(dirname "$0")/.."
scripts/remove-published-agents.sh
docker compose -f compose.yml -f compose.dev.yml -f compose.test.yml --profile test down --remove-orphans
scripts/agent-runtime.sh down
