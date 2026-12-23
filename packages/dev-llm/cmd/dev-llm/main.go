// Stands in for the company's LLM in the test stack.
package main

import (
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/la-fabrique/agent-deployer/packages/dev-llm/internal/messages"
)

func main() {
	// The runtime image has no shell: the container healthcheck calls the binary itself.
	if len(os.Args) > 2 && os.Args[1] == "healthcheck" {
		if _, err := net.DialTimeout("tcp", os.Args[2], 2*time.Second); err != nil {
			os.Exit(1)
		}
		return
	}
	server := &http.Server{Addr: ":8080", Handler: messages.Handler(), ReadHeaderTimeout: 10 * time.Second}
	if err := server.ListenAndServe(); err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}
