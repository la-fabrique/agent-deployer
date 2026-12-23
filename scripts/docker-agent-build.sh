#!/usr/bin/env bash
# Usage: scripts/docker-agent-build.sh
# Builds the Docker Agent image the produced-agent image takes its binary from, at the pinned commit of la-fabrique's
# fork: its AG-UI server forwards the person's token to the MCP toolsets (${headers.NAME}) and accepts the chat's
# attachments, which no Docker release offers yet. Built once per commit, then reused from the local image store.
# Agent Factory checks each definition with the Docker Agent it pins itself: move this commit with the factory's.
set -euo pipefail
repository=https://github.com/la-fabrique/docker-agent.git
commit=1e1ebb6e50533a5b29e871fa4fc9944643b25e44
image=ai-build-docker-agent:dev

built=$(docker image inspect --format '{{ index .Config.Labels "ai-build.docker-agent.commit" }}' "$image" 2>/dev/null || true)
[ "$built" = "$commit" ] && exit 0
echo "==> Docker Agent ${commit:0:12} (built once per commit)"
docker build --quiet --build-arg GIT_COMMIT="$commit" --build-arg GIT_TAG="main-${commit:0:12}" \
  --label "ai-build.docker-agent.commit=$commit" -t "$image" "$repository#$commit" >/dev/null
