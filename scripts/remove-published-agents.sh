#!/usr/bin/env bash
# Removes the agents the deployer started for this Compose project: Docker started them, not Compose, so
# `docker compose down` does not know them and could not remove the network they hold.
set -euo pipefail
cd "$(dirname "$0")/.."
project=$(docker compose config --format json | jq -r .name)
ids=$(docker ps -aq --filter label=ai-build.published-agent --filter "label=ai-build.project=$project")
[ -z "$ids" ] || docker rm -f $ids >/dev/null
