// Package registry declares the agents the deployer runs in the company's agent registry, where the chat finds them:
// each one on the registry's External runtime, with the address it answers at. The registry starts nothing.
package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/deployer"
)

const (
	prefix      = "la-fabrique.github.io/"
	publishedBy = prefix + "published-by"
	// The chat offers the agent only to the members of these groups, comma-separated; without it, to everyone.
	groupsAnnotation = prefix + "groups"
	// The chat reads the agent's token in the vault, at agent-tokens/<agent>.
	authAnnotation = prefix + "auth"
	factory        = "factory"
	pollInterval   = 500 * time.Millisecond
)

type Client struct {
	baseURL *url.URL
	token   func(context.Context) (string, error)
	// The registry's Runtime of type External the agents are declared on.
	runtime string
	timeout time.Duration
	client  *http.Client
}

func New(baseURL, runtime string, token func(context.Context) (string, error), timeout time.Duration) (*Client, error) {
	parsed, err := url.ParseRequestURI(baseURL)
	if err != nil {
		return nil, fmt.Errorf("agent registry address: %w", err)
	}
	return &Client{baseURL: parsed, token: token, runtime: runtime, timeout: timeout, client: http.DefaultClient}, nil
}

type resource struct {
	Metadata struct {
		Name        string            `json:"name"`
		Annotations map[string]string `json:"annotations"`
	} `json:"metadata"`
	Status struct {
		Conditions []struct {
			Type   string `json:"type"`
			Status string `json:"status"`
		} `json:"conditions"`
	} `json:"status"`
}

func (c *Client) OwnerOf(ctx context.Context, name string) (deployer.Owner, error) {
	var agent resource
	found, err := c.call(ctx, http.MethodGet, "v0/agents/"+url.PathEscape(name), nil, &agent)
	switch {
	case err != nil:
		return deployer.NoOne, err
	case !found:
		return deployer.NoOne, nil
	case agent.Metadata.Annotations[publishedBy] == factory:
		return deployer.Factory, nil
	default:
		return deployer.Other, nil
	}
}

// Declare returns once the registry offers the agent: before, the chat would not list it yet.
func (c *Client) Declare(ctx context.Context, agent deployer.Listing) error {
	if err := c.apply(ctx, c.agentOf(agent)); err != nil {
		return err
	}
	if err := c.apply(ctx, c.deploymentOf(agent)); err != nil {
		return err
	}
	return c.until(ctx, func() (bool, error) {
		var deployment resource
		found, err := c.call(ctx, http.MethodGet, "v0/deployments/"+url.PathEscape(agent.Name), nil, &deployment)
		return found && isReady(deployment), err
	}, "the agent registry does not offer the agent")
}

// Withdraw is done when the agent is not declared. The deployment keeps its name until the registry purges it, and
// the agent's declaration goes only after: until then, declaring that name again is refused.
func (c *Client) Withdraw(ctx context.Context, name string) error {
	if _, err := c.call(ctx, http.MethodDelete, "v0/deployments/"+url.PathEscape(name), nil, nil); err != nil {
		return err
	}
	if err := c.until(ctx, func() (bool, error) { return c.purged(ctx, name) }, "the agent registry keeps the deployment"); err != nil {
		return err
	}
	_, err := c.call(ctx, http.MethodDelete, "v0/agents/"+url.PathEscape(name)+"/latest", nil, nil)
	return err
}

func (c *Client) purged(ctx context.Context, name string) (bool, error) {
	cursor := ""
	for {
		query := url.Values{"includeTerminating": {"true"}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		var page struct {
			Items      []resource `json:"items"`
			NextCursor string     `json:"nextCursor"`
		}
		if _, err := c.call(ctx, http.MethodGet, "v0/deployments?"+query.Encode(), nil, &page); err != nil {
			return false, err
		}
		for _, item := range page.Items {
			if item.Metadata.Name == name {
				return false, nil
			}
		}
		if page.NextCursor == "" {
			return true, nil
		}
		cursor = page.NextCursor
	}
}

func (c *Client) agentOf(agent deployer.Listing) map[string]any {
	annotations := map[string]string{authAnnotation: "static", publishedBy: factory}
	if len(agent.Groups) > 0 {
		annotations[groupsAnnotation] = strings.Join(agent.Groups, ",")
	}
	endpoint := map[string]any{"protocol": agent.Endpoint.Protocol, "port": agent.Endpoint.Port, "path": agent.Endpoint.Path}
	return map[string]any{
		"apiVersion": "ar.dev/v1alpha1",
		"kind":       "Agent",
		"metadata":   map[string]any{"name": agent.Name, "annotations": annotations},
		"spec":       map[string]any{"source": map[string]any{"endpoints": []any{endpoint}}},
	}
}

func (c *Client) deploymentOf(agent deployer.Listing) map[string]any {
	return map[string]any{
		"apiVersion": "ar.dev/v1alpha1",
		"kind":       "Deployment",
		"metadata":   map[string]any{"name": agent.Name},
		"spec": map[string]any{
			"targetRef":     map[string]string{"kind": "Agent", "name": agent.Name},
			"runtimeRef":    map[string]string{"kind": "Runtime", "name": c.runtime},
			"runtimeConfig": map[string]string{"host": agent.Endpoint.Host},
		},
	}
}

// The registry answers 200 even when it refuses a document: the refusal is in its results.
func (c *Client) apply(ctx context.Context, document map[string]any) error {
	var answer struct {
		Results []struct {
			Status string `json:"status"`
			Error  string `json:"error"`
		} `json:"results"`
	}
	if _, err := c.call(ctx, http.MethodPost, "v0/apply", document, &answer); err != nil {
		return err
	}
	for _, result := range answer.Results {
		if result.Status == "failed" {
			return fmt.Errorf("the agent registry refused the %s: %s", document["kind"], result.Error)
		}
	}
	return nil
}

func (c *Client) until(ctx context.Context, done func() (bool, error), failure string) error {
	deadline := time.Now().Add(c.timeout)
	for time.Now().Before(deadline) {
		ok, err := done()
		if err != nil || ok {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pollInterval):
		}
	}
	return fmt.Errorf("%s after %s", failure, c.timeout)
}

var errStatus = errors.New("the agent registry refused the call")

// found is false on a 404, which is not an error.
func (c *Client) call(ctx context.Context, method, path string, in, out any) (found bool, err error) {
	var body io.Reader
	if in != nil {
		encoded, err := json.Marshal(in)
		if err != nil {
			return false, fmt.Errorf("encode %s: %w", path, err)
		}
		body = bytes.NewReader(encoded)
	}
	target, err := c.baseURL.Parse(path)
	if err != nil {
		return false, err
	}
	request, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return false, err
	}
	token, err := c.token(ctx)
	if err != nil {
		return false, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	if in != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.client.Do(request)
	if err != nil {
		return false, fmt.Errorf("agent registry unreachable: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if response.StatusCode/100 != 2 {
		detail, _ := io.ReadAll(io.LimitReader(response.Body, 512))
		return false, fmt.Errorf("%w: %s %s, HTTP %d: %s", errStatus, method, path, response.StatusCode, bytes.TrimSpace(detail))
	}
	if out == nil {
		return true, nil
	}
	if err := json.NewDecoder(response.Body).Decode(out); err != nil {
		return true, fmt.Errorf("agent registry: unreadable answer to %s %s: %w", method, path, err)
	}
	return true, nil
}

func isReady(deployment resource) bool {
	for _, condition := range deployment.Status.Conditions {
		if condition.Type == "Ready" && condition.Status == "True" {
			return true
		}
	}
	return false
}
