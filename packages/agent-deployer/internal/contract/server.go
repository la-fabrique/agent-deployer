// Package contract serves the agent deployer contract, the same for every deployer: the factory says which agent to
// run, by names and references, and reads its state.
package contract

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/deployer"
	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/keycloak"
)

// Callers checks the token of each call.
type Callers interface {
	Check(ctx context.Context, authorization string) error
}

func Handler(core *deployer.Deployer, callers Callers) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	api := http.NewServeMux()
	api.HandleFunc("GET /guarantees", func(w http.ResponseWriter, _ *http.Request) {
		write(w, http.StatusOK, guaranteesOf(core.Guarantees()))
	})
	api.HandleFunc("GET /agents", func(w http.ResponseWriter, r *http.Request) {
		statuses, err := core.List(r.Context())
		if err != nil {
			fail(w, err)
			return
		}
		list := make([]agentStatus, 0, len(statuses))
		for _, status := range statuses {
			list = append(list, statusOf(status))
		}
		write(w, http.StatusOK, map[string]any{"agents": list})
	})
	api.HandleFunc("PUT /agents/{name}", func(w http.ResponseWriter, r *http.Request) {
		var request agentDeployment
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			write(w, http.StatusBadRequest, problem{Title: "unreadable deployment", Detail: err.Error()})
			return
		}
		status, err := core.Deploy(r.Context(), request.toDeployment(r.PathValue("name")))
		if err != nil {
			fail(w, err)
			return
		}
		write(w, http.StatusAccepted, statusOf(status))
	})
	api.HandleFunc("GET /agents/{name}", func(w http.ResponseWriter, r *http.Request) {
		status, err := core.Status(r.Context(), r.PathValue("name"))
		switch {
		case err != nil:
			fail(w, err)
		case status == nil:
			write(w, http.StatusNotFound, problem{Title: "not run by this deployer"})
		default:
			write(w, http.StatusOK, statusOf(*status))
		}
	})
	api.HandleFunc("DELETE /agents/{name}", func(w http.ResponseWriter, r *http.Request) {
		if err := core.Remove(r.Context(), r.PathValue("name")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("/", authenticated(callers, api))
	return mux
}

func authenticated(callers Callers, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := callers.Check(r.Context(), r.Header.Get("Authorization"))
		switch {
		case errors.Is(err, keycloak.ErrForbidden):
			write(w, http.StatusForbidden, problem{Title: err.Error()})
		case err != nil:
			write(w, http.StatusUnauthorized, problem{Title: "a Keycloak token is required"})
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// The detail is read by the agent creator: it says why, never a secret's value.
func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, deployer.ErrNotOurs), errors.Is(err, deployer.ErrGuarantee), errors.Is(err, deployer.ErrProgram):
		write(w, http.StatusConflict, problem{Title: err.Error()})
	case errors.Is(err, deployer.ErrInvalid):
		write(w, http.StatusUnprocessableEntity, problem{Title: err.Error()})
	default:
		slog.Error("deployer call failed", "error", err)
		write(w, http.StatusBadGateway, problem{Title: "the runtime or a platform service did not answer", Detail: err.Error()})
	}
}

func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("answer not sent", "error", err)
	}
}
