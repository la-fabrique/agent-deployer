# Agent Factory checks each definition with the Docker Agent it pins itself: move this version with the factory's.
FROM docker/docker-agent:1.174.0@sha256:fff19558c4e77af06e19e3ddef6da13455728983f00495325d8657044749a848 AS docker-agent

# Image of every published agent: the definition is not baked in, the deployer mounts read-only the published version of
# the agent's workspace and names the file to serve in AGENT_NAME.
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/* \
    && groupadd -g 1000 docker-agent && useradd -u 1000 -g docker-agent -M -s /usr/sbin/nologin docker-agent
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
