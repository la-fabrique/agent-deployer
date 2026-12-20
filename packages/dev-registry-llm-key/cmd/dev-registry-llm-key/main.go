// Stands in for the company's LLM key registry in the development and test stacks.
package main

import (
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/la-fabrique/agent-deployer/packages/dev-registry-llm-key/internal/keys"
)

func main() {
	// The runtime image has no shell nor wget: the container healthcheck calls the binary itself.
	if len(os.Args) > 2 && os.Args[1] == "healthcheck" {
		if _, err := net.DialTimeout("tcp", os.Args[2], 2*time.Second); err != nil {
			os.Exit(1)
		}
		return
	}
	address := ":15000"
	if port := os.Getenv("ADMIN_PORT"); port != "" {
		address = ":" + port
	}
	server := &http.Server{Addr: address, Handler: keys.New().Handler(), ReadHeaderTimeout: 10 * time.Second}
	slog.Info("LLM key registry stand-in listening", "address", address)
	if err := server.ListenAndServe(); err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}
