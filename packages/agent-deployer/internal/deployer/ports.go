package deployer

import "context"

// Runtime starts and stops the agents; one per deployer.
type Runtime interface {
	Host(agent string) string
	// Prepare gets the image and creates the agent's files, without touching the agent that runs; it returns the
	// workspace to start from.
	Prepare(ctx context.Context, w Workload, files []File) (workspace string, err error)
	// Discard removes a prepared workspace that will not start.
	Discard(workspace string) error
	// Start stops the agent that runs, without removing it, and returns once the new one answers; one that does not is
	// removed. Settle or Restore then ends the replacement.
	Start(ctx context.Context, w Workload) error
	// Settle makes the workload the agent's only one: the previous one and its files are removed.
	Settle(ctx context.Context, w Workload) error
	// Restore removes the workload and its files, and brings back the agent it was to replace, if any.
	Restore(ctx context.Context, w Workload) (restored bool, err error)
	// Remove stops the agent, settled or not, and removes its files.
	Remove(ctx context.Context, agent string) error
	// Instance is found only while the agent runs, once settled.
	Instance(ctx context.Context, agent string) (Instance, bool, error)
	Running(ctx context.Context) (map[string]Instance, error)
}

// Versions are the published versions of the agents' workspaces, where the factory keeps them.
type Versions interface {
	// Files are complete and match the digest asked for.
	Files(ctx context.Context, version Package) ([]File, error)
}

// File is one file of a published version, its path relative to the agent's folder.
type File struct {
	Path    string
	Content []byte
	// The agent may run it by its path.
	Executable bool
}

// Workload is one agent at one revision, as the runtime starts it.
type Workload struct {
	Name     string
	Revision string
	Image    string
	// Where Prepare created the files of the published version, in the runtime's own terms.
	Workspace string
	Env       map[string]string
	// Digest of the versions of the company tools' access in Env.
	Access string
	Port   int
	Path   string
}

// Instance is the running agent: the revision it serves, the digest of the tools' access it started with and the
// address it answers at.
type Instance struct {
	Revision string
	Access   string
	Endpoint string
	// The image it was started from, as its Workload named it; Running leaves it empty.
	Image string
}

// Catalog is the agent registry, where the chat finds the agents.
type Catalog interface {
	OwnerOf(ctx context.Context, name string) (Owner, error)
	Declare(ctx context.Context, listing Listing) error
	Withdraw(ctx context.Context, name string) error
}

// Owner tells who declared an agent of that name in the registry.
type Owner int

const (
	NoOne Owner = iota
	Factory
	Other
)

// Listing is what the chat needs to offer an agent and reach it.
type Listing struct {
	Name   string
	Groups []string
	// Names of the registry's MCP servers: the registry refuses an agent that names an unknown one.
	Tools    []string
	Endpoint Endpoint
}

type Endpoint struct {
	Host     string
	Port     int
	Path     string
	Protocol string
}
