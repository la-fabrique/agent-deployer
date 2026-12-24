// Package secrets holds the clients of the company's systems that keep a running agent's secrets: the vault where
// whoever calls the agent reads its token and where the IT enters the access of the company tools, and the LLM key
// registry that tells the LLM which keys to accept.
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
	"strconv"
)

// Vault writes agent tokens to OpenBao, under the kv v1 mount agent-tokens: agent-tokens/<agent>, field "token". It
// reads the access of a company tool under the kv v2 mount company-tools: one field per variable of the tool.
type Vault struct {
	baseURL *url.URL
	token   string
	client  *http.Client
}

func NewVault(baseURL, token string) (*Vault, error) {
	parsed, err := url.ParseRequestURI(baseURL)
	if err != nil {
		return nil, fmt.Errorf("vault address: %w", err)
	}
	return &Vault{baseURL: parsed, token: token, client: http.DefaultClient}, nil
}

// CheckReachable fails on a sealed vault too, which answers but stores nothing. A standby node forwards the writes.
func (v *Vault) CheckReachable(ctx context.Context) error {
	target := v.baseURL.JoinPath("v1", "sys", "health")
	target.RawQuery = url.Values{"standbyok": {"true"}}.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return err
	}
	response, err := v.client.Do(request)
	if err != nil {
		return fmt.Errorf("vault unreachable: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the vault is not ready (HTTP %d)", response.StatusCode)
	}
	return nil
}

func (v *Vault) WriteAgentToken(ctx context.Context, agent, token string) error {
	body, err := json.Marshal(map[string]string{"token": token})
	if err != nil {
		return fmt.Errorf("encode the token of %s: %w", agent, err)
	}
	response, err := v.call(ctx, http.MethodPut, body, "agent-tokens", agent)
	if err != nil {
		return err
	}
	return response.Body.Close()
}

// Deleting a token that does not exist succeeds: kv v1 answers 204 either way.
func (v *Vault) DeleteAgentToken(ctx context.Context, agent string) error {
	response, err := v.call(ctx, http.MethodDelete, nil, "agent-tokens", agent)
	if err != nil {
		return err
	}
	return response.Body.Close()
}

// CompanyToolAccess is the latest version the IT entered, and the stamp of that version: any new write, even of the
// same values, changes it. A tool that needs no access, or whose access the IT deleted, has none, as the factory reads
// it: the factory has already refused an agent whose tool lacks the access it needs.
func (v *Vault) CompanyToolAccess(ctx context.Context, tool string) (map[string]string, string, error) {
	response, err := v.call(ctx, http.MethodGet, nil, "company-tools", "data", tool)
	var missing notFoundError
	if errors.As(err, &missing) {
		// OpenBao answers 404 as well when the mount is missing, and then names the missing route.
		var answer struct {
			Errors []string `json:"errors"`
		}
		if json.Unmarshal(missing.body, &answer) == nil && len(answer.Errors) == 0 {
			return map[string]string{}, "", nil
		}
		return nil, "", fmt.Errorf("the vault cannot read the company tools' access: %s", bytes.TrimSpace(missing.body))
	}
	if err != nil {
		return nil, "", err
	}
	defer response.Body.Close()
	var secret struct {
		Data struct {
			Data     map[string]any `json:"data"`
			Metadata struct {
				Version     int    `json:"version"`
				CreatedTime string `json:"created_time"`
			} `json:"metadata"`
		} `json:"data"`
	}
	decoder := json.NewDecoder(response.Body)
	// A large number entered by the IT keeps its digits instead of becoming 1.2e+10.
	decoder.UseNumber()
	if err := decoder.Decode(&secret); err != nil {
		return nil, "", fmt.Errorf("read the access of the tool %s: %w", tool, err)
	}
	access := make(map[string]string, len(secret.Data.Data))
	for variable, value := range secret.Data.Data {
		switch value := value.(type) {
		case string:
			access[variable] = value
		case json.Number:
			access[variable] = value.String()
		case bool:
			access[variable] = strconv.FormatBool(value)
		default:
			return nil, "", fmt.Errorf("the field %s of the access of the tool %s is not a text, a number or a boolean", variable, tool)
		}
	}
	// created_time tells apart a version 1 written again after the IT deleted the whole secret.
	return access, fmt.Sprintf("%d@%s", secret.Data.Metadata.Version, secret.Data.Metadata.CreatedTime), nil
}

type notFoundError struct{ body []byte }

func (notFoundError) Error() string { return "not in the vault" }

// call leaves the body of a successful answer to the caller.
func (v *Vault) call(ctx context.Context, method string, body []byte, path ...string) (*http.Response, error) {
	target := v.baseURL.JoinPath(append([]string{"v1"}, path...)...)
	request, err := http.NewRequestWithContext(ctx, method, target.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("X-Vault-Token", v.token)
	request.Header.Set("Content-Type", "application/json")
	response, err := v.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("vault unreachable: %w", err)
	}
	if response.StatusCode == http.StatusNotFound && method == http.MethodGet {
		defer response.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return nil, notFoundError{body: body}
	}
	if response.StatusCode/100 != 2 {
		defer response.Body.Close()
		detail, _ := io.ReadAll(io.LimitReader(response.Body, 512))
		return nil, fmt.Errorf("vault refused %s %s (HTTP %d): %s", method, target.Path, response.StatusCode, bytes.TrimSpace(detail))
	}
	return response, nil
}
