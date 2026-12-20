package deployer

import "context"

// Runtime starts and stops the agents; one per deployer.
type Runtime interface {
	Host(agent string) string
	// Prepare gets what a start of this image needs, without touching the agent that runs.
	Prepare(ctx context.Context, image string) error
	// Start replaces the agent that runs and returns once the new one answers.
	Start(ctx context.Context, w Workload) error
	Remove(ctx context.Context, agent string) error
	// Instance is found only while the agent runs.
	Instance(ctx context.Context, agent string) (Instance, bool, error)
	Running(ctx context.Context) (map[string]Instance, error)
}

// Workload is one agent at one revision, as the runtime starts it.
type Workload struct {
	Name     string
	Revision string
	Image    string
	// The folder of the published version of the agent's workspace, relative to the definitions volume.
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
