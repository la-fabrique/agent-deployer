package deployer

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Deployment is what the factory asks for one agent: names and references only, never a secret's value.
type Deployment struct {
	Name     string
	Revision string
	Image    string
	// The agent's whole workspace, by reference.
	Package Package
	Entry   Entry
	Groups  []string
	LLM     LLM
	// Names of the registry's validated MCP servers the definition uses.
	Tools              []string
	RequiredGuarantees []string
}

type Package struct {
	Reference string
	Digest    string
}

type Entry struct {
	Protocol string
	Port     int
	Path     string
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
	// ErrInvalid: the request cannot be run as it is.
	ErrInvalid = errors.New("invalid deployment")
)

var namePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// The digest names the folder of the published version: it must not lead elsewhere either.
var digestPattern = regexp.MustCompile(`^(sha256:)?[0-9a-f]{64}$`)

// The variables of each LLM provider that Docker Agent reads natively: the agent's key and the LLM's address.
var providerVariables = map[string]struct{ key, baseURL string }{
	"anthropic": {key: "ANTHROPIC_API_KEY", baseURL: "ANTHROPIC_BASE_URL"},
}

func (d Deployment) validate() error {
	switch {
	case !namePattern.MatchString(d.Name):
		return fmt.Errorf("%w: agent name %q", ErrInvalid, d.Name)
	case d.Revision == "" || d.Image == "":
		return fmt.Errorf("%w: revision and engine image are required", ErrInvalid)
	// The Docker deployer reads the version from a folder named after the reference and the digest: neither may leave it.
	case !namePattern.MatchString(d.Package.Reference) || !digestPattern.MatchString(d.Package.Digest):
		return fmt.Errorf("%w: package reference %q and its digest", ErrInvalid, d.Package.Reference)
	case d.Entry.Protocol != "ag-ui" || d.Entry.Port <= 0:
		return fmt.Errorf("%w: only an ag-ui entry with a port is served", ErrInvalid)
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

// The factory freezes each published version of a workspace there, outside every agent's own folder: a new draft
// never reaches the running agent.
func versionFolderOf(p Package) string {
	return path.Join(".versions", p.Reference, strings.TrimPrefix(p.Digest, "sha256:"))
}
