package secrets

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type recorded struct {
	method, path, vaultToken, body string
}

func recordingServer(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) (*httptest.Server, *[]recorded) {
	var calls []recorded
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		calls = append(calls, recorded{r.Method, r.URL.Path, r.Header.Get("X-Vault-Token"), string(body)})
		answer(w, r)
	}))
	t.Cleanup(server.Close)
	return server, &calls
}

func TestWritesTheTokenUnderTheAgentsNameWithTheVaultCredential(t *testing.T) {
	server, calls := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	vault, _ := NewVault(server.URL, "registry-credential")

	if err := vault.WriteAgentToken(context.Background(), "leave", "t1"); err != nil {
		t.Fatalf("WriteAgentToken: %v", err)
	}
	want := recorded{http.MethodPut, "/v1/agent-tokens/leave", "registry-credential", `{"token":"t1"}`}
	if (*calls)[0] != want {
		t.Errorf("call = %+v, want %+v", (*calls)[0], want)
	}
}

func TestReportsAVaultRefusal(t *testing.T) {
	server, _ := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) })
	vault, _ := NewVault(server.URL, "wrong")

	if err := vault.DeleteAgentToken(context.Background(), "leave"); err == nil {
		t.Error("DeleteAgentToken succeeded, want the refusal")
	}
}

func TestDeclaresTheKeyHashForTheAgentAndItsModels(t *testing.T) {
	server, calls := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"resources":[{"id":"key-1","value":{}}]}`))
	})
	keys, _ := NewLLMKeys(server.URL)

	id, err := keys.Declare(context.Background(), "leave", "sha256:abc", []string{"claude-haiku-5-5"})
	if err != nil || id != "key-1" {
		t.Fatalf("Declare = %q, %v; want key-1", id, err)
	}
	var sent keyResources
	_ = json.Unmarshal([]byte((*calls)[0].body), &sent)
	value := sent.Resources[0].Value
	if (*calls)[0].path != "/api/config/resources/llm.apiKey" || value.KeyHash != "sha256:abc" || value.Metadata["agent"] != "leave" || value.AllowedModels[0] != "claude-haiku-5-5" {
		t.Errorf("sent %s to %s", (*calls)[0].body, (*calls)[0].path)
	}
}

func TestFindsOnlyTheKeysOfTheAgent(t *testing.T) {
	server, _ := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"resources":[{"id":"a","value":{"metadata":{"agent":"leave"}}},{"id":"b","value":{"metadata":{"agent":"other"}}}]}`))
	})
	keys, _ := NewLLMKeys(server.URL)

	ids, err := keys.IDsOf(context.Background(), "leave")
	if err != nil || len(ids) != 1 || ids[0] != "a" {
		t.Errorf("IDsOf = %v, %v; want [a]", ids, err)
	}
}

func TestRevokingAnUnknownKeySucceeds(t *testing.T) {
	server, _ := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	keys, _ := NewLLMKeys(server.URL)

	if err := keys.Revoke(context.Background(), "gone"); err != nil {
		t.Errorf("Revoke: %v, want nil", err)
	}
}

func TestReadsTheLatestAccessOfACompanyTool(t *testing.T) {
	server, calls := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"data":{"PAYROLL_KEY_RO":"k1"},"metadata":{"version":2,"created_time":"2026-12-01T10:00:00Z"}}}`))
	})
	vault, _ := NewVault(server.URL, "deployer-credential")

	access, version, err := vault.CompanyToolAccess(context.Background(), "leave-balances")
	if err != nil || access["PAYROLL_KEY_RO"] != "k1" || len(access) != 1 {
		t.Fatalf("CompanyToolAccess = %v, %v; want PAYROLL_KEY_RO=k1", access, err)
	}
	if version != "2@2026-12-01T10:00:00Z" {
		t.Errorf("version = %q, want the version and its creation time", version)
	}
	if got := (*calls)[0]; got.method != http.MethodGet || got.path != "/v1/company-tools/data/leave-balances" || got.vaultToken != "deployer-credential" {
		t.Errorf("call = %+v", got)
	}
}

func TestACompanyToolThatNeedsNoAccessHasNone(t *testing.T) {
	server, _ := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"errors":[]}`))
	})
	vault, _ := NewVault(server.URL, "deployer-credential")

	access, version, err := vault.CompanyToolAccess(context.Background(), "rh-documents")
	if err != nil || len(access) != 0 || version != "" {
		t.Errorf("CompanyToolAccess = %v, %q, %v; want no access", access, version, err)
	}
}

func TestACompanyToolWhoseAccessTheITDeletedHasNone(t *testing.T) {
	server, _ := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"data":{"data":null,"metadata":{"version":3,"deletion_time":"2026-12-02T10:00:00Z"}}}`))
	})
	vault, _ := NewVault(server.URL, "deployer-credential")

	access, _, err := vault.CompanyToolAccess(context.Background(), "leave-balances")
	if err != nil || len(access) != 0 {
		t.Errorf("CompanyToolAccess = %v, %v; want no access, as the factory reads it", access, err)
	}
}

func TestReportsAVaultWithoutTheCompanyToolsMount(t *testing.T) {
	server, _ := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"errors":["no handler for route \"company-tools/data/leave-balances\". route entry not found."]}`))
	})
	vault, _ := NewVault(server.URL, "deployer-credential")

	if _, _, err := vault.CompanyToolAccess(context.Background(), "leave-balances"); err == nil {
		t.Error("CompanyToolAccess succeeded, want the missing mount reported")
	}
}

func TestReadsANumberOrABooleanOfTheAccessAsText(t *testing.T) {
	server, _ := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"data":{"PAYROLL_PORT":12345678901,"PAYROLL_TLS":true},"metadata":{"version":1}}}`))
	})
	vault, _ := NewVault(server.URL, "deployer-credential")

	access, _, err := vault.CompanyToolAccess(context.Background(), "leave-balances")
	if err != nil || access["PAYROLL_PORT"] != "12345678901" || access["PAYROLL_TLS"] != "true" {
		t.Errorf("CompanyToolAccess = %v, %v; want the values as text", access, err)
	}
}

func TestReportsAFieldOfTheAccessThatIsNotAValue(t *testing.T) {
	server, _ := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"data":{"PAYROLL":{"key":"k1"}},"metadata":{"version":1}}}`))
	})
	vault, _ := NewVault(server.URL, "deployer-credential")

	_, _, err := vault.CompanyToolAccess(context.Background(), "leave-balances")
	if err == nil || strings.Contains(err.Error(), "k1") {
		t.Errorf("err = %v, want the field named without its value", err)
	}
}

func TestReportsAVaultThatRefusesToGiveTheAccess(t *testing.T) {
	server, _ := recordingServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) })
	vault, _ := NewVault(server.URL, "wrong")

	if _, _, err := vault.CompanyToolAccess(context.Background(), "leave-balances"); err == nil {
		t.Error("CompanyToolAccess succeeded, want the refusal")
	}
}

func TestASealedVaultIsNotReady(t *testing.T) {
	for status, ready := range map[int]bool{http.StatusOK: true, http.StatusServiceUnavailable: false} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/sys/health" || r.URL.Query().Get("standbyok") != "true" {
				t.Errorf("called %s", r.URL)
			}
			w.WriteHeader(status)
		}))
		vault, err := NewVault(server.URL, "deployer-token")
		if err != nil {
			t.Fatal(err)
		}
		if err := vault.CheckReachable(context.Background()); (err == nil) != ready {
			t.Errorf("HTTP %d: err = %v, want ready %v", status, err, ready)
		}
		server.Close()
	}
}
