package deployer

import (
	"testing"
)

const collector = "http://otel-collector:4318"

func telemetryOf(t *testing.T, otlpEndpoint, captureMessageContent string) Telemetry {
	t.Helper()
	telemetry, err := NewTelemetry(otlpEndpoint, captureMessageContent)
	if err != nil {
		t.Fatalf("NewTelemetry: %v", err)
	}
	return telemetry
}

func TestEveryAgentIsGivenTheTelemetryOfTheInstallation(t *testing.T) {
	f := newFixture()
	f.deployer.config.Telemetry = telemetryOf(t, collector, "true")

	f.deployAndWait(t, supportRh("r1"))

	env := f.runtime.started[0].Env
	if env["OTEL_EXPORTER_OTLP_ENDPOINT"] != collector || env["OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT"] != "true" {
		t.Errorf("env = %v, want the collector's address and the capture of the messages", env)
	}
}

func TestWithoutTelemetryTheAgentIsGivenNoVariableOfIt(t *testing.T) {
	f := newFixture()
	f.deployer.config.Telemetry = telemetryOf(t, "", "")

	f.deployAndWait(t, supportRh("r1"))

	for _, variable := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT"} {
		if value, given := f.runtime.started[0].Env[variable]; given {
			t.Errorf("%s = %q, want it absent", variable, value)
		}
	}
}

func TestAToolsAccessLeavesTheTelemetryToAnInstallationThatHasACollector(t *testing.T) {
	for _, variable := range []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
		"OTEL_EXPORTER_OTLP_HEADERS",
		"OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT",
	} {
		for _, c := range []struct{ endpoint, state string }{{collector, Failed}, {"", Ready}} {
			f := newFixture()
			f.deployer.config.Telemetry = telemetryOf(t, c.endpoint, "")
			f.vault.access["rh-documents"] = map[string]string{variable: "from-the-tool"}

			if status := f.deployAndWait(t, supportRh("r1")); status.State != c.state {
				t.Errorf("%s with collector %q: status = %+v, want %s", variable, c.endpoint, status, c.state)
			}
		}
	}
}

func TestAToolsAccessDoesNotChangeTheCaptureTheInstallationSets(t *testing.T) {
	f := newFixture()
	f.deployer.config.Telemetry = telemetryOf(t, "", "false")
	f.vault.access["rh-documents"] = map[string]string{"OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT": "true"}

	if status := f.deployAndWait(t, supportRh("r1")); status.State != Failed {
		t.Errorf("status = %+v, want %s", status, Failed)
	}
}

func TestARunningAgentIsNotRestartedForANewCollector(t *testing.T) {
	f := newFixture()
	f.deployAndWait(t, supportRh("r1"))
	f.deployer.config.Telemetry = telemetryOf(t, collector, "")

	f.deployAndWait(t, supportRh("r1"))
	if len(f.runtime.started) != 1 {
		t.Fatalf("started %d times, want the running agent kept", len(f.runtime.started))
	}
	f.deployAndWait(t, supportRh("r2"))
	if got := f.runtime.started[1].Env["OTEL_EXPORTER_OTLP_ENDPOINT"]; got != collector {
		t.Errorf("collector = %q at the next revision, want %q", got, collector)
	}
}

func TestRefusesACollectorAddressTheAgentsCannotUse(t *testing.T) {
	for _, address := range []string{"otel-collector:4318", "otel-collector", "ftp://otel-collector", "http://"} {
		if _, err := NewTelemetry(address, ""); err == nil {
			t.Errorf("%q is accepted", address)
		}
	}
}
