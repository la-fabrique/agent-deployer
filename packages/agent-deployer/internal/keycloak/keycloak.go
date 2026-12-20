// Package keycloak holds the deployer's two uses of the company's Keycloak: checking the token of whoever asks it to
// run an agent, and getting its own token to declare the agents in the agent registry.
package keycloak

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

// PublisherRole is the realm role of whoever may publish agents: the factory, or a company pipeline.
const PublisherRole = "agent-publisher"

var ErrUnauthenticated = errors.New("no valid token")
var ErrForbidden = errors.New("the token does not carry the agent-publisher role")

// Callers checks the token of each call: signature against Keycloak's keys, issuer, audience, expiry and role.
type Callers struct {
	verifier *oidc.IDTokenVerifier
}

// NewCallers reads Keycloak's keys when the first token arrives, so that the deployer starts without waiting for it.
func NewCallers(ctx context.Context, issuer, audience string) *Callers {
	keys := oidc.NewRemoteKeySet(ctx, strings.TrimSuffix(issuer, "/")+"/protocol/openid-connect/certs")
	return &Callers{verifier: oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: audience})}
}

func (c *Callers) Check(ctx context.Context, authorization string) error {
	token, found := strings.CutPrefix(authorization, "Bearer ")
	if !found || strings.TrimSpace(token) == "" {
		return ErrUnauthenticated
	}
	verified, err := c.verifier.Verify(ctx, strings.TrimSpace(token))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnauthenticated, err)
	}
	var claims struct {
		RealmAccess struct {
			Roles []string `json:"roles"`
		} `json:"realm_access"`
	}
	if err := verified.Claims(&claims); err != nil {
		return fmt.Errorf("%w: claims unreadable: %v", ErrUnauthenticated, err)
	}
	if !slices.Contains(claims.RealmAccess.Roles, PublisherRole) {
		return ErrForbidden
	}
	return nil
}

// ClientCredentials gets the deployer's own token, and reuses it until shortly before it expires.
type ClientCredentials struct {
	tokenURL string
	form     url.Values
	client   *http.Client

	mu      sync.Mutex
	token   string
	expires time.Time
}

func NewClientCredentials(issuer, clientID, secret, scope string) *ClientCredentials {
	return &ClientCredentials{
		tokenURL: strings.TrimSuffix(issuer, "/") + "/protocol/openid-connect/token",
		form:     url.Values{"grant_type": {"client_credentials"}, "client_id": {clientID}, "client_secret": {secret}, "scope": {scope}},
		client:   http.DefaultClient,
	}
}

// A token used within this margin of its expiry could expire on its way.
const expiryMargin = 30 * time.Second

func (c *ClientCredentials) Token(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.expires) {
		return c.token, nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL, strings.NewReader(c.form.Encode()))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := c.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("keycloak unreachable: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		detail, _ := io.ReadAll(io.LimitReader(response.Body, 512))
		return "", fmt.Errorf("keycloak refused the deployer's token (HTTP %d): %s", response.StatusCode, strings.TrimSpace(string(detail)))
	}
	var grant struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(response.Body).Decode(&grant); err != nil || grant.AccessToken == "" {
		return "", fmt.Errorf("keycloak: unreadable token answer: %v", err)
	}
	c.token = grant.AccessToken
	c.expires = time.Now().Add(time.Duration(grant.ExpiresIn)*time.Second - expiryMargin)
	return c.token, nil
}
