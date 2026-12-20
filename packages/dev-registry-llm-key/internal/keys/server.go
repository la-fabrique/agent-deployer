package keys

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

const keysPath = "/api/config/resources/llm.apiKey"

type resource struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Value  Key    `json:"value"`
	Source string `json:"source"`
}

// Registry keeps the declared keys, as the registry keeps them in its database. A scenario change clears them, so that
// a test never sees a key another test declared.
type Registry struct {
	mu       sync.Mutex
	scenario string
	keys     map[string]Key
	order    []string
}

func New() *Registry { return &Registry{scenario: DefaultScenario, keys: map[string]Key{}} }

func (r *Registry) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		send(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("PUT /scenario", r.selectScenario)
	mux.HandleFunc("GET "+keysPath, r.whenReachable(r.list))
	mux.HandleFunc("PUT "+keysPath, r.whenWritable(r.declare))
	mux.HandleFunc("DELETE "+keysPath+"/{id}", r.whenWritable(r.revoke))
	return mux
}

func (r *Registry) current() Scenario {
	r.mu.Lock()
	defer r.mu.Unlock()
	return Scenarios[r.scenario]
}

func (r *Registry) whenReachable(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if r.current().Unreachable {
			send(w, http.StatusServiceUnavailable, map[string]string{"error": "LLM key registry unreachable (test scenario)"})
			return
		}
		next(w, req)
	}
}

func (r *Registry) whenWritable(next http.HandlerFunc) http.HandlerFunc {
	return r.whenReachable(func(w http.ResponseWriter, req *http.Request) {
		if r.current().ReadOnly {
			http.Error(w, "UI is configured as read-only", http.StatusForbidden)
			return
		}
		next(w, req)
	})
}

func (r *Registry) list(w http.ResponseWriter, _ *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	resources := make([]resource, 0, len(r.order))
	for _, id := range r.order {
		resources = append(resources, resourceOf(id, r.keys[id]))
	}
	send(w, http.StatusOK, map[string]any{"resources": resources})
}

func (r *Registry) declare(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Resources []struct {
			Value *Key `json:"value"`
		} `json:"resources"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || len(body.Resources) == 0 {
		http.Error(w, "resources must not be empty", http.StatusBadRequest)
		return
	}
	for _, item := range body.Resources {
		if item.Value == nil {
			http.Error(w, "missing value", http.StatusBadRequest)
			return
		}
		if err := item.Value.validate(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	declared := make([]resource, 0, len(body.Resources))
	for _, item := range body.Resources {
		id := newID()
		r.keys[id] = *item.Value
		r.order = append(r.order, id)
		declared = append(declared, resourceOf(id, *item.Value))
	}
	send(w, http.StatusOK, map[string]any{"resources": declared})
}

func (r *Registry) revoke(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, found := r.keys[id]; !found {
		http.Error(w, "config resource not found: llm.apiKey/"+id, http.StatusNotFound)
		return
	}
	delete(r.keys, id)
	r.order = removed(r.order, id)
	send(w, http.StatusOK, map[string]string{"status": "success", "message": "Configuration resource deleted successfully"})
}

func (r *Registry) selectScenario(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(req.Body).Decode(&body)
	if _, known := Scenarios[body.Name]; !known {
		send(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("unknown scenario: %q", body.Name)})
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.scenario = body.Name
	r.keys = map[string]Key{}
	r.order = nil
	send(w, http.StatusOK, map[string]string{"scenario": body.Name})
}

func resourceOf(id string, key Key) resource {
	return resource{Kind: "llm.apiKey", ID: id, Value: key, Source: "database"}
}

func removed(ids []string, id string) []string {
	kept := ids[:0]
	for _, other := range ids {
		if other != id {
			kept = append(kept, other)
		}
	}
	return kept
}

func newID() string { return strings.ToLower(rand.Text()) }

func send(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
