package deployer

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
)

// Deployment is what the factory asks for one agent: names and references only, never a secret's value.
type Deployment struct {
	Name     string
	Revision string
	// The agent's whole workspace, by reference.
	Package Package
	Groups  []string
	LLM     LLM
	// Names of the registry's validated MCP servers the definition uses.
	Tools []string
	// Programs the agent's scripts and skills call.
	Programs           []string
	RequiredGuarantees []string
}

type Package struct {
	Reference string
	Digest    string
}

type LLM struct {
	Provider string
	Models   []string
}

// Status is the agent's state as the factory reads it.
type Status struct {
	Name           string
	State          string
	Reason         string
	ServedRevision string
	Endpoint       string
}

const (
	Starting = "starting"
	Ready    = "ready"
	Failed   = "failed"
)

// Guarantees are what this deployer keeps for every agent of the installation.
type Guarantees struct {
	Runtime            string
	SecretOutsideAgent bool
	LimitedEgress      bool
	Isolation          string
}

var (
	// ErrNotOurs: the registry holds an agent of this name that the factory did not publish.
	ErrNotOurs = errors.New("the agent registry holds an agent of this name that the factory did not publish")
	// ErrGuarantee: the agent requires a guarantee this deployer does not keep.
	ErrGuarantee = errors.New("the agent requires a guarantee this deployer does not keep")
	// ErrProgram: the agent needs a program that is not where this deployer runs it.
	ErrProgram = errors.New("the agent needs a program this deployer does not give")
	// ErrInvalid: the request cannot be run as it is.
	ErrInvalid = errors.New("invalid deployment")
)

var namePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

var digestPattern = regexp.MustCompile(`^(sha256:)?[0-9a-f]{64}$`)

// The variables of each LLM provider that Docker Agent reads natively: the agent's key and the LLM's address.
var providerVariables = map[string]struct{ key, baseURL string }{
	"anthropic": {key: "ANTHROPIC_API_KEY", baseURL: "ANTHROPIC_BASE_URL"},
}

func (d Deployment) validate() error {
	switch {
	case !namePattern.MatchString(d.Name):
		return fmt.Errorf("%w: agent name %q", ErrInvalid, d.Name)
	case d.Revision == "":
		return fmt.Errorf("%w: a revision is required", ErrInvalid)
	case !namePattern.MatchString(d.Package.Reference) || !digestPattern.MatchString(d.Package.Digest):
		return fmt.Errorf("%w: package reference %q and its digest", ErrInvalid, d.Package.Reference)
	case len(d.LLM.Models) == 0:
		return fmt.Errorf("%w: the agent names no LLM model", ErrInvalid)
	}
	// A tool's name leads to its access in the vault: it must not lead elsewhere.
	for _, tool := range d.Tools {
		if !namePattern.MatchString(tool) {
			return fmt.Errorf("%w: company tool name %q", ErrInvalid, tool)
		}
	}
	if _, known := providerVariables[d.LLM.Provider]; !known {
		return fmt.Errorf("%w: LLM provider %q is not served by the platform's LLM", ErrInvalid, d.LLM.Provider)
	}
	return nil
}

// AgentPrograms are those of the produced-agent image, installed by its Dockerfile. An image that replaces it must hold
// them too.
var AgentPrograms = []string{"bash", "curl", "gh", "git", "jq", "node", "npm", "python3"}

func missingPrograms(needed []string) []string {
	return slices.DeleteFunc(slices.Clone(needed), func(program string) bool { return slices.Contains(AgentPrograms, program) })
}

func (g Guarantees) missing(required []string) []string {
	kept := map[string]bool{"secretOutsideAgent": g.SecretOutsideAgent, "limitedEgress": g.LimitedEgress}
	var missing []string
	for _, guarantee := range required {
		if !kept[guarantee] && !slices.Contains(missing, guarantee) {
			missing = append(missing, guarantee)
		}
	}
	return missing
}
