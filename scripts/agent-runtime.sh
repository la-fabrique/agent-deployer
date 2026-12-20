#!/usr/bin/env bash
# Usage: scripts/agent-runtime.sh up | apply | down
#   up     starts the runtime of the published agents (compose.runtime.yml), before the deployer: it creates the
#          networks the deployer and the tests join.
#   apply  declares to the agent registry the External runtime the deployer declares the agents on, once the stack is up.
#   down   stops the runtime, after the stack and its published agents: they hold its networks.
set -euo pipefail
cd "$(dirname "$0")/.."
project=$(docker compose config --format json | jq -r .name)
runtime=(docker compose -p "$project-runtime" -f compose.runtime.yml)
agents="$project-runtime_agents"

# The host port a service of the development stack is published on, as Compose resolves it (shell, .env, default).
published_port() {
  docker compose -f compose.yml -f compose.dev.yml config --format json | jq -r ".services[\"$1\"].ports[0].published"
}

case "${1:-}" in
up)
  docker network inspect "$agents" >/dev/null 2>&1 || docker network create "$agents" >/dev/null
  "${runtime[@]}" up -d --wait --quiet-pull
  ;;
down)
  "${runtime[@]}" down --remove-orphans >/dev/null 2>&1
  docker network rm "$agents" >/dev/null 2>&1 || true
  ;;
apply)
  # Declared as the company's pipelines do: with the service account of the agent-publisher client.
  token=$(curl -fsS "http://localhost:$(published_port keycloak)/realms/agents/protocol/openid-connect/token" \
    -d grant_type=client_credentials -d client_id=agent-publisher -d client_secret=agent-publisher-dev-secret \
    -d scope=agent-registry | jq -r .access_token)
  response=$(curl -fsS -H 'content-type: application/yaml' -H "authorization: Bearer $token" \
    "http://localhost:$(published_port agent-registry)/v0/apply" --data-binary @- <<'YAML'
apiVersion: ar.dev/v1alpha1
kind: Runtime
metadata:
  name: external
spec:
  type: External
YAML
  )
  # The registry answers 200 even when it refuses a document: the refusal is in its results.
  if grep -q '"status":"failed"' <<<"$response"; then
    echo "agent registry refused: $response" >&2
    exit 1
  fi
  ;;
*)
  echo "usage: $0 up | apply | down" >&2
  exit 2
  ;;
esac
