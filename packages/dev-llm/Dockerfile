FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd cmd
COPY internal internal
RUN CGO_ENABLED=0 go build -trimpath -o /dev-llm ./cmd/dev-llm

# Chainguard publishes only "latest" for free: pinned by digest instead.
FROM cgr.dev/chainguard/static@sha256:599c3cd7597b84aa149c4282beecc8c6d4e1cb5c95dc8d982e70cd0a2a9147a2
COPY --from=build /dev-llm /dev-llm
EXPOSE 8080
ENTRYPOINT ["/dev-llm"]
