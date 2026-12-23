FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY cmd cmd
COPY internal internal
# The image the deployer runs the agents from: a release passes the one it publishes with it, a development build runs
# the one of npm run produced-agent:build.
ARG RELEASED_AGENT_IMAGE=ghcr.io/la-fabrique/agent-deployer/produced-agent:dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-X main.releasedAgentImage=$RELEASED_AGENT_IMAGE" -o /agent-deployer ./cmd/agent-deployer
RUN mkdir /agent-files

# Chainguard publishes only "latest" for free: pinned by digest instead.
FROM cgr.dev/chainguard/static@sha256:599c3cd7597b84aa149c4282beecc8c6d4e1cb5c95dc8d982e70cd0a2a9147a2
COPY --from=build /agent-deployer /agent-deployer
# The volume mounted there takes this owner: the deployer creates the agents' files without being root.
COPY --from=build --chown=65532:65532 /agent-files /agent-files
ENTRYPOINT ["/agent-deployer"]
