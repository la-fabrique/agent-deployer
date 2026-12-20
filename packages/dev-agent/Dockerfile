FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd cmd
COPY internal internal
RUN CGO_ENABLED=0 go build -trimpath -o /dev-agent ./cmd/dev-agent

# Chainguard publishes only "latest" for free: pinned by digest instead.
FROM cgr.dev/chainguard/static@sha256:599c3cd7597b84aa149c4282beecc8c6d4e1cb5c95dc8d982e70cd0a2a9147a2
COPY --from=build /dev-agent /dev-agent
# The user of the produced agents, who owns the tmpfs folders the deployer mounts.
USER 1000:1000
HEALTHCHECK --interval=1s --timeout=2s --retries=30 CMD ["/dev-agent", "healthcheck", "localhost:8084"]
ENTRYPOINT ["/dev-agent"]
