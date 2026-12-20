// Package keys stands in for the management API of the company's LLM key registry: it lists, declares and revokes the
// keys the LLM accepts. No key is declared before the deployer runs an agent.
package keys

import (
	"errors"
	"regexp"
)

// Scenario is how the registry behaves; one is active at a time.
type Scenario struct {
	// Unreachable answers 503, as a registry that is down.
	Unreachable bool
	// ReadOnly refuses the writes with 403, as the registry does when its UI is configured read-only.
	ReadOnly bool
}

const DefaultScenario = "dev"

var Scenarios = map[string]Scenario{
	"dev":         {},
	"read-only":   {ReadOnly: true},
	"unreachable": {Unreachable: true},
}

// Key is the value of a llm.apiKey resource.
type Key struct {
	KeyHash       string         `json:"keyHash,omitempty"`
	Key           string         `json:"key,omitempty"`
	AllowedModels []string       `json:"allowedModels,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
}

var keyHashPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// validate accepts the shape of the contract: exactly one of keyHash or key.
func (k Key) validate() error {
	switch {
	case (k.KeyHash == "") == (k.Key == ""):
		return errors.New("llm.apiKey requires exactly one of key or keyHash")
	case k.KeyHash != "" && !keyHashPattern.MatchString(k.KeyHash):
		return errors.New("keyHash must be sha256:<hex>")
	}
	return nil
}
