// Stands in for the image of a published agent in the test stack: the deployer runs it like any agent.
package main

import (
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/la-fabrique/agent-deployer/packages/dev-agent/internal/agent"
)

func main() {
	// The runtime image has no shell: the container healthcheck calls the binary itself.
	if len(os.Args) > 2 && os.Args[1] == "healthcheck" {
		if _, err := net.DialTimeout("tcp", os.Args[2], 2*time.Second); err != nil {
			os.Exit(1)
		}
		return
	}
	received, token, err := agent.Load("/definitions", os.Environ())
	if err != nil {
		slog.Error("the agent does not start", "error", err)
		os.Exit(1)
	}
	server := &http.Server{Addr: ":8084", Handler: agent.Handler(received, token), ReadHeaderTimeout: 10 * time.Second}
	if err := server.ListenAndServe(); err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}
