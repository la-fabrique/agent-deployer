package deployer

import (
	"fmt"
	"maps"
	"net/url"
)

// The standard OpenTelemetry variables, which the agents read natively.
const (
	OTLPEndpointVariable          = "OTEL_EXPORTER_OTLP_ENDPOINT"
	CaptureMessageContentVariable = "OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT"
)

// Telemetry is where the agents send their traces and whether these hold the messages, the same for every agent of the
// installation.
type Telemetry struct{ env map[string]string }

// NewTelemetry leaves out an empty setting: the agents then get no variable for it.
func NewTelemetry(otlpEndpoint, captureMessageContent string) (Telemetry, error) {
	env := map[string]string{OTLPEndpointVariable: otlpEndpoint, CaptureMessageContentVariable: captureMessageContent}
	maps.DeleteFunc(env, func(_, value string) bool { return value == "" })
	if otlpEndpoint == "" {
		return Telemetry{env: env}, nil
	}
	address, err := url.Parse(otlpEndpoint)
	if err != nil || address.Host == "" || (address.Scheme != "http" && address.Scheme != "https") {
		return Telemetry{}, fmt.Errorf("%s must be an http or https address", OTLPEndpointVariable)
	}
	return Telemetry{env: env}, nil
}
