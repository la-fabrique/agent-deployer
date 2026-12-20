package secrets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

const keysPath = "api/config/resources/llm.apiKey"

// LLMKeys is the LLM key registry's management API: the collection PUT declares a key and gives it its id; the
// agent's name in the metadata is what finds its keys again. The registry keeps only the hash of a key.
type LLMKeys struct {
	baseURL *url.URL
	client  *http.Client
}

type keyResource struct {
	ID    string   `json:"id,omitempty"`
	Value keyValue `json:"value"`
}

type keyValue struct {
	KeyHash       string            `json:"keyHash,omitempty"`
	AllowedModels []string          `json:"allowedModels,omitempty"`
	Metadata      map[string]string `json:"metadata,omitempty"`
}

type keyResources struct {
	Resources []keyResource `json:"resources"`
}

func NewLLMKeys(baseURL string) (*LLMKeys, error) {
	parsed, err := url.ParseRequestURI(baseURL)
	if err != nil {
		return nil, fmt.Errorf("LLM key registry address: %w", err)
	}
	return &LLMKeys{baseURL: parsed, client: http.DefaultClient}, nil
}

// Declare resolves to the id the registry gives the key.
func (k *LLMKeys) Declare(ctx context.Context, agent, keyHash string, models []string) (string, error) {
	declared := keyResources{Resources: []keyResource{{Value: keyValue{KeyHash: keyHash, AllowedModels: models, Metadata: map[string]string{"agent": agent}}}}}
	body, err := json.Marshal(declared)
	if err != nil {
		return "", fmt.Errorf("encode the LLM key of %s: %w", agent, err)
	}
	var answer keyResources
	if err := k.call(ctx, http.MethodPut, k.baseURL.JoinPath(keysPath), body, &answer); err != nil {
		return "", err
	}
	if len(answer.Resources) != 1 || answer.Resources[0].ID == "" {
		return "", fmt.Errorf("LLM key registry: unreadable answer, the id of the declared key is missing")
	}
	return answer.Resources[0].ID, nil
}

func (k *LLMKeys) IDsOf(ctx context.Context, agent string) ([]string, error) {
	var answer keyResources
	if err := k.call(ctx, http.MethodGet, k.baseURL.JoinPath(keysPath), nil, &answer); err != nil {
		return nil, err
	}
	var ids []string
	for _, resource := range answer.Resources {
		if resource.Value.Metadata["agent"] == agent {
			ids = append(ids, resource.ID)
		}
	}
	return ids, nil
}

// Revoking a key the registry no longer knows succeeds.
func (k *LLMKeys) Revoke(ctx context.Context, id string) error {
	err := k.call(ctx, http.MethodDelete, k.baseURL.JoinPath(keysPath, id), nil, nil)
	if errorStatus(err) == http.StatusNotFound {
		return nil
	}
	return err
}

type statusError struct {
	status int
	detail string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("LLM key registry refused the call (HTTP %d): %s", e.status, e.detail)
}

func errorStatus(err error) int {
	var status *statusError
	if errors.As(err, &status) {
		return status.status
	}
	return 0
}

func (k *LLMKeys) call(ctx context.Context, method string, target *url.URL, body []byte, answer any) error {
	request, err := http.NewRequestWithContext(ctx, method, target.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := k.client.Do(request)
	if err != nil {
		return fmt.Errorf("LLM key registry unreachable: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		detail, _ := io.ReadAll(io.LimitReader(response.Body, 512))
		return &statusError{status: response.StatusCode, detail: string(bytes.TrimSpace(detail))}
	}
	if answer == nil {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(answer); err != nil {
		return fmt.Errorf("LLM key registry: unreadable answer: %w", err)
	}
	return nil
}
