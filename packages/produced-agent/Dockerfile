# Agent Factory checks each definition with the Docker Agent it pins itself: move this version with the factory's.
FROM docker/docker-agent:1.174.0@sha256:fff19558c4e77af06e19e3ddef6da13455728983f00495325d8657044749a848 AS docker-agent

# Image of every published agent: the definition is not baked in, the deployer mounts read-only the published version of
# the agent's workspace and names the file to serve in AGENT_NAME.
FROM debian:bookworm-slim
# The deployer refuses an agent that needs another program than these: change its list with this one.
# Node.js, installed below, needs libatomic1.
RUN apt-get update && apt-get install -y --no-install-recommends bash ca-certificates curl git jq libatomic1 python3 \
    && rm -rf /var/lib/apt/lists/*
# Debian's gh is too old for the GitHub API of today.
ARG GH_VERSION=2.108.0
RUN arch="$(dpkg --print-architecture)" && case "$arch" in \
        amd64) sha256=09e70fd99387e52be0194131aafbac111d3404970ccc0a936f77654bba5f691e ;; \
        arm64) sha256=46bb1b078dc84ce817b6a14dc1eeb3e1d7c7e6c16f61a84b73ed8a2f4466df02 ;; \
        *) echo "no gh checksum for $arch" >&2; exit 1 ;; \
    esac \
    && curl -fsSL -o /tmp/gh.tar.gz "https://github.com/cli/cli/releases/download/v$GH_VERSION/gh_${GH_VERSION}_linux_$arch.tar.gz" \
    && echo "$sha256  /tmp/gh.tar.gz" | sha256sum -c - \
    && tar -xzf /tmp/gh.tar.gz -C /usr/local/bin --strip-components=2 --no-same-owner "gh_${GH_VERSION}_linux_$arch/bin/gh" \
    && rm /tmp/gh.tar.gz
# Debian's Node.js is out of support, and its npm brings hundreds of packages.
ARG NODE_VERSION=26.15.1
RUN arch="$(dpkg --print-architecture)" && case "$arch" in \
        amd64) node_arch=x64; sha256=1866b4e5a0116e006cdffd40c32980429760613406df18fa5e8900efd0a662cd ;; \
        arm64) node_arch=arm64; sha256=445cbe20f8dd106dabd470c81bcb0f7758684dac81dc2b68dffcb8af6de927b5 ;; \
        *) echo "no Node.js checksum for $arch" >&2; exit 1 ;; \
    esac \
    && curl -fsSL -o /tmp/node.tar.gz "https://nodejs.org/dist/v$NODE_VERSION/node-v$NODE_VERSION-linux-$node_arch.tar.gz" \
    && echo "$sha256  /tmp/node.tar.gz" | sha256sum -c - \
    && tar -xzf /tmp/node.tar.gz -C /usr/local --strip-components=1 --no-same-owner \
        "node-v$NODE_VERSION-linux-$node_arch/bin" "node-v$NODE_VERSION-linux-$node_arch/lib" \
    && rm /tmp/node.tar.gz
# The agent's user has no home, and the root is read-only: npm would fail to write its cache and its logs, git and gh
# their settings.
ENV NPM_CONFIG_CACHE=/tmp/.npm NPM_CONFIG_UPDATE_NOTIFIER=false GIT_CONFIG_GLOBAL=/tmp/.gitconfig GH_CONFIG_DIR=/tmp/.gh
RUN groupadd -g 1000 docker-agent && useradd -u 1000 -g docker-agent -M -s /usr/sbin/nologin docker-agent
COPY --from=docker-agent /docker-agent /docker-agent
USER docker-agent
ENV TELEMETRY_ENABLED=false
# Docker Agent looks for skills in its working directory and its user's home, not next to the definition. This variable
# makes it read those of the published version, and only those.
ENV DOCKER_AGENT_KIT_DIR=/definitions/.agents
# Docker Agent opens its port before it loads the definition: only an HTTP answer proves that it serves. Every route
# requires the token, so the 401 it gives without one is enough.
HEALTHCHECK --interval=1s --timeout=2s --retries=30 CMD ["bash", "-c", "exec 3<>/dev/tcp/localhost/8084 && printf 'GET / HTTP/1.0\\r\\n\\r\\n' >&3 && read -r <&3"]
# serve ag-ui has no native environment variable for its token, hence the shell and --auth-token; the deployer draws
# AGUI_TOKEN for each container. The container is the isolation, so native tools run without confirmation.
# The endpoint alone exports nothing: Docker Agent sends its OpenTelemetry traces only with --otel.
# It fixes service.name and names the span after the agent's key in the YAML, often "root": only a resource attribute
# tells the agents apart. It comes last, so that it wins over the same key in OTEL_RESOURCE_ATTRIBUTES.
ENTRYPOINT ["/bin/sh", "-c", "export OTEL_RESOURCE_ATTRIBUTES=\"${OTEL_RESOURCE_ATTRIBUTES:+$OTEL_RESOURCE_ATTRIBUTES,}agent_factory.agent.name=$AGENT_NAME\"; exec /docker-agent serve ag-ui \"/definitions/$AGENT_NAME.yaml\" --listen 0.0.0.0:8084 --safety autonomous --auth-token \"$AGUI_TOKEN\" ${OTEL_EXPORTER_OTLP_ENDPOINT:+--otel} --session-db /data/session.db --working-dir /work --data-dir /data --cache-dir /data/cache --config-dir /data/config"]
