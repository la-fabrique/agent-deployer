package deployer

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
)

// Vault keeps the token each agent requires from its callers, which the chat reads there, and the access the IT
// entered for each company tool.
type Vault interface {
	CheckReachable(ctx context.Context) error
	WriteAgentToken(ctx context.Context, agent, token string) error
	DeleteAgentToken(ctx context.Context, agent string) error
	// The version changes at each write of the tool's access; it is empty for a tool that has none.
	CompanyToolAccess(ctx context.Context, tool string) (access map[string]string, version string, err error)
}

// LLMKeys tells the LLM which keys to accept, and for which models.
type LLMKeys interface {
	Declare(ctx context.Context, agent, keyHash string, models []string) (string, error)
	IDsOf(ctx context.Context, agent string) ([]string, error)
	Revoke(ctx context.Context, id string) error
}

// Secrets draws each agent's token and LLM key. Drawn per start, they live only in the agent, in the vault (the
// token) and as a hash in the LLM key registry (the key): whoever asks for the agent never sees them.
type Secrets struct {
	vault   Vault
	llmKeys LLMKeys
}

func NewSecrets(vault Vault, llmKeys LLMKeys) *Secrets {
	return &Secrets{vault: vault, llmKeys: llmKeys}
}

// Grant is what a new start of the agent receives.
type Grant struct {
	Token  string
	LLMKey string
	KeyID  string
}

// Grant leaves the token to StoreToken, but fails when the vault could not take it: the agent that runs would be stopped
// for nothing.
func (s *Secrets) Grant(ctx context.Context, agent string, models []string) (Grant, error) {
	if err := s.vault.CheckReachable(ctx); err != nil {
		return Grant{}, fmt.Errorf("the vault cannot store the token: %w", err)
	}
	key := drawSecret()
	id, err := s.llmKeys.Declare(ctx, agent, hashOfKey(key), models)
	if err != nil {
		return Grant{}, fmt.Errorf("declare the LLM key: %w", err)
	}
	return Grant{LLMKey: key, KeyID: id, Token: drawSecret()}, nil
}

// StoreToken is called once the agent that requires this token answers: the chat reads it from then on.
func (s *Secrets) StoreToken(ctx context.Context, agent, token string) error {
	if err := s.vault.WriteAgentToken(ctx, agent, token); err != nil {
		return fmt.Errorf("store the token: %w", err)
	}
	return nil
}

func (s *Secrets) RevokeKey(ctx context.Context, id string) error {
	if err := s.llmKeys.Revoke(ctx, id); err != nil {
		return fmt.Errorf("revoke the new LLM key: %w", err)
	}
	return nil
}

// RevokeKeysExcept is called once the agent holding the kept key answers: until then, the previous start still
// served with its own key.
func (s *Secrets) RevokeKeysExcept(ctx context.Context, agent, kept string) error {
	ids, err := s.llmKeys.IDsOf(ctx, agent)
	if err != nil {
		return fmt.Errorf("list the LLM keys of %s: %w", agent, err)
	}
	for _, id := range ids {
		if id == kept {
			continue
		}
		if err := s.llmKeys.Revoke(ctx, id); err != nil {
			return fmt.Errorf("revoke a previous LLM key of %s: %w", agent, err)
		}
	}
	return nil
}

// Erase removes every secret of a removed agent.
func (s *Secrets) Erase(ctx context.Context, agent string) error {
	return errors.Join(s.RevokeKeysExcept(ctx, agent, ""), s.vault.DeleteAgentToken(ctx, agent))
}

// 32 random bytes, base64url without padding: safe in a variable, a header and a URL.
func drawSecret() string {
	secret := make([]byte, 32)
	// crypto/rand.Read never fails: it crashes the program instead of returning weak bytes.
	_, _ = rand.Read(secret)
	return base64.RawURLEncoding.EncodeToString(secret)
}

// The LLM key registry identifies a key by this hash, never by the key itself.
func hashOfKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return "sha256:" + hex.EncodeToString(sum[:])
}
