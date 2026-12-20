package contract

import "github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/deployer"

// The contract's JSON documents; the fields the deployer does not act on yet (settings, needs, telemetry) are ignored.
type agentDeployment struct {
	Revision string `json:"revision"`
	Engine   struct {
		Image string `json:"image"`
	} `json:"engine"`
	Package struct {
		Reference string `json:"reference"`
		Digest    string `json:"digest"`
	} `json:"package"`
	Entry struct {
		Protocol string `json:"protocol"`
		Port     int    `json:"port"`
		Path     string `json:"path"`
	} `json:"entry"`
	Groups []string `json:"groups"`
	LLM    struct {
		Provider string   `json:"provider"`
		Models   []string `json:"models"`
	} `json:"llm"`
	Tools              []string `json:"tools"`
	RequiredGuarantees []string `json:"requiredGuarantees"`
}

func (a agentDeployment) toDeployment(name string) deployer.Deployment {
	return deployer.Deployment{
		Name:               name,
		Revision:           a.Revision,
		Image:              a.Engine.Image,
		Package:            deployer.Package{Reference: a.Package.Reference, Digest: a.Package.Digest},
		Entry:              deployer.Entry{Protocol: a.Entry.Protocol, Port: a.Entry.Port, Path: a.Entry.Path},
		Groups:             a.Groups,
		LLM:                deployer.LLM{Provider: a.LLM.Provider, Models: a.LLM.Models},
		Tools:              a.Tools,
		RequiredGuarantees: a.RequiredGuarantees,
	}
}

type endpoint struct {
	Protocol string `json:"protocol"`
	URL      string `json:"url"`
}

type agentStatus struct {
	Name           string    `json:"name"`
	State          string    `json:"state"`
	Reason         string    `json:"reason,omitempty"`
	ServedRevision string    `json:"servedRevision,omitempty"`
	Endpoint       *endpoint `json:"endpoint,omitempty"`
}

func statusOf(s deployer.Status) agentStatus {
	status := agentStatus{Name: s.Name, State: s.State, Reason: s.Reason, ServedRevision: s.ServedRevision}
	if s.Endpoint != "" {
		status.Endpoint = &endpoint{Protocol: "ag-ui", URL: s.Endpoint}
	}
	return status
}

type guarantees struct {
	Runtime            string `json:"runtime"`
	SecretOutsideAgent bool   `json:"secretOutsideAgent"`
	LimitedEgress      bool   `json:"limitedEgress"`
	Isolation          string `json:"isolation"`
}

func guaranteesOf(g deployer.Guarantees) guarantees {
	return guarantees{Runtime: g.Runtime, SecretOutsideAgent: g.SecretOutsideAgent, LimitedEgress: g.LimitedEgress, Isolation: g.Isolation}
}

type problem struct {
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
}
