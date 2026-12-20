package deployer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
)

// ToolAccess is what the agent receives of the access the IT entered for its company tools, and nothing of the other
// tools. Its digest tells a running agent whose access the IT has replaced since it started: it is drawn from the
// versions of the access, never from their values, since a runtime may show it more widely than the agent's
// environment.
type ToolAccess struct {
	Env    map[string]string
	Digest string
}

// ToolAccess reads the access at each start: a value the IT replaced reaches the agent at its next publication.
func (s *Secrets) ToolAccess(ctx context.Context, tools []string) (ToolAccess, error) {
	env := map[string]string{}
	owners := map[string]string{}
	versions := map[string]string{}
	for _, tool := range tools {
		access, version, err := s.vault.CompanyToolAccess(ctx, tool)
		if err != nil {
			return ToolAccess{}, fmt.Errorf("the access of the tool %s: %w", tool, err)
		}
		for variable, value := range access {
			if other, taken := owners[variable]; taken && other != tool {
				return ToolAccess{}, fmt.Errorf("%w: the tools %s and %s both need the variable %s", ErrInvalid, other, tool, variable)
			}
			owners[variable] = tool
			env[variable] = value
		}
		if version != "" {
			versions[tool] = version
		}
	}
	return ToolAccess{Env: env, Digest: digestOf(versions)}, nil
}

func digestOf(versions map[string]string) string {
	if len(versions) == 0 {
		return ""
	}
	hash := sha256.New()
	for _, tool := range slices.Sorted(maps.Keys(versions)) {
		fmt.Fprintf(hash, "%s=%s\n", tool, versions[tool])
	}
	return hex.EncodeToString(hash.Sum(nil))
}
