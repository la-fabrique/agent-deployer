package deployer

import (
	"net/url"
	"strconv"
)

const agentProtocol = "AGUI"

func (d *Deployer) imageEndpoint(agent string) Endpoint {
	return Endpoint{Host: d.runtime.Host(agent), Port: agentPort, Path: agentPath, Protocol: agentProtocol}
}

// servedEndpoint can differ from the image's: an earlier deployer started each agent on the port and path its caller
// named, and an agent that keeps running still answers there.
func (d *Deployer) servedEndpoint(agent string, served Instance) Endpoint {
	endpoint := d.imageEndpoint(agent)
	address, err := url.Parse(served.Endpoint)
	if err != nil {
		return endpoint
	}
	port, err := strconv.Atoi(address.Port())
	if err != nil {
		return endpoint
	}
	endpoint.Port, endpoint.Path = port, address.Path
	return endpoint
}
