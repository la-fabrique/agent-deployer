// The Docker agent deployer: serves the deployer contract and runs each published agent in a Docker container.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/contract"
	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/deployer"
	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/docker"
	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/factory"
	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/keycloak"
	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/registry"
	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/secrets"
)

// The image creates this folder with the deployer's user as owner, which the volume mounted there takes.
const agentFilesDir = "/agent-files"

const startupCheckTimeout = 10 * time.Second

// Set when the binary is built: each release of the deployer runs the produced-agent image released with it.
var releasedAgentImage string

func main() {
	// The runtime image has no shell nor curl: the container healthcheck calls the binary itself.
	if len(os.Args) > 2 && os.Args[1] == "healthcheck" {
		if _, err := net.DialTimeout("tcp", os.Args[2], 2*time.Second); err != nil {
			slog.Error("healthcheck failed", "error", err)
			os.Exit(1)
		}
		return
	}
	if err := run(context.Background()); err != nil {
		slog.Error("failed to start the agent deployer", "error", err)
		os.Exit(1)
	}
}

// No default for an address, a path or a credential: a forgotten variable stops the start instead of pointing
// elsewhere.
type environment struct{ missing []string }

func (e *environment) required(name string) string {
	value := os.Getenv(name)
	if value == "" {
		e.missing = append(e.missing, name)
	}
	return value
}

func optional(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func run(ctx context.Context) error {
	env := &environment{}
	issuer := env.required("KEYCLOAK_ISSUER")
	clientID, clientSecret := env.required("DEPLOYER_CLIENT_ID"), env.required("DEPLOYER_CLIENT_SECRET")
	registryURL, vaultURL := env.required("AGENT_REGISTRY_URL"), env.required("OPENBAO_URL")
	vaultToken, keysURL := env.required("OPENBAO_TOKEN"), env.required("LLM_KEY_REGISTRY_URL")
	llmBaseURL, dockerURL := env.required("LLM_BASE_URL"), env.required("DOCKER_API_URL")
	factoryDatabaseURL := env.required("FACTORY_DATABASE_URL")
	runtimeConfig := docker.Config{
		Network:     env.required("AGENTS_NETWORK"),
		Project:     env.required("AGENTS_PROJECT"),
		FilesVolume: env.required("AGENT_FILES_VOLUME"),
		FilesDir:    agentFilesDir,
	}
	agentImage := optional("PUBLISHED_AGENT_IMAGE", releasedAgentImage)
	if agentImage == "" {
		env.missing = append(env.missing, "PUBLISHED_AGENT_IMAGE")
	}
	if len(env.missing) > 0 {
		return fmt.Errorf("missing variables: %s", strings.Join(env.missing, ", "))
	}
	startTimeout, err := seconds("AGENT_START_TIMEOUT_SECONDS", 60)
	if err != nil {
		return err
	}
	runtimeConfig.StartTimeout = startTimeout
	telemetry, err := deployer.NewTelemetry(
		optional(deployer.OTLPEndpointVariable, ""), optional(deployer.CaptureMessageContentVariable, ""))
	if err != nil {
		return err
	}

	runtime, err := docker.New(dockerURL, runtimeConfig)
	if err != nil {
		return err
	}
	hostname, err := os.Hostname()
	if err != nil {
		return err
	}
	checkCtx, cancel := context.WithTimeout(ctx, startupCheckTimeout)
	defer cancel()
	if err := runtime.CheckFilesVolume(checkCtx, hostname); err != nil {
		return err
	}
	ownToken := keycloak.NewClientCredentials(issuer, clientID, clientSecret, optional("AGENT_REGISTRY_SCOPE", "agent-registry"))
	catalog, err := registry.New(registryURL, optional("AGENT_REGISTRY_RUNTIME", "external"), ownToken.Token, 60*time.Second)
	if err != nil {
		return err
	}
	vault, err := secrets.NewVault(vaultURL, vaultToken)
	if err != nil {
		return err
	}
	llmKeys, err := secrets.NewLLMKeys(keysURL)
	if err != nil {
		return err
	}
	versions, err := factory.NewVersions(factoryDatabaseURL)
	if err != nil {
		return err
	}
	systems := deployer.Systems{Runtime: runtime, Catalog: catalog, Versions: versions}
	core := deployer.New(systems, deployer.NewSecrets(vault, llmKeys), deployer.Config{
		// Plain containers: the secrets are in the agent's environment and its egress is open.
		Guarantees: deployer.Guarantees{Runtime: "docker", Isolation: "container"},
		AgentImage: agentImage,
		LLMBaseURL: llmBaseURL,
		Telemetry:  telemetry,
		// The pull of the image on a first start, the start itself, then the declaration.
		DeployTimeout: startTimeout + 5*time.Minute,
	})
	callers := keycloak.NewCallers(ctx, issuer, optional("DEPLOYER_AUDIENCE", "agent-deployer"))
	server := &http.Server{
		Addr:              optional("DEPLOYER_ADDRESS", ":8080"),
		Handler:           contract.Handler(core, callers),
		ReadHeaderTimeout: 10 * time.Second,
	}
	slog.Info("agent deployer listening", "address", server.Addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func seconds(name string, fallback int) (time.Duration, error) {
	value, err := strconv.Atoi(optional(name, strconv.Itoa(fallback)))
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s must be a positive number of seconds", name)
	}
	return time.Duration(value) * time.Second, nil
}
