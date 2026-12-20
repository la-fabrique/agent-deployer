package agent

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func definitions(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "support-rh.yaml"), []byte("agents: {}"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestTheAgentAnswersOnlyWithItsToken(t *testing.T) {
	received, token, err := Load(definitions(t), []string{"AGENT_NAME=support-rh", "AGUI_TOKEN=secret", "ANTHROPIC_API_KEY=k", "PAYROLL_URL=http://payroll"})
	if err != nil {
		t.Fatal(err)
	}
	handler := Handler(received, token)
	refused := httptest.NewRecorder()
	handler.ServeHTTP(refused, httptest.NewRequest(http.MethodGet, "/ag-ui", nil))
	if refused.Code != http.StatusUnauthorized {
		t.Fatalf("without the token: HTTP %d", refused.Code)
	}
	request := httptest.NewRequest(http.MethodGet, "/ag-ui", nil)
	request.Header.Set("Authorization", "Bearer secret")
	answered := httptest.NewRecorder()
	handler.ServeHTTP(answered, request)
	body := answered.Body.String()
	if answered.Code != http.StatusOK || !strings.Contains(body, `"PAYROLL_URL":"http://payroll"`) || strings.Contains(body, `"k"`) {
		t.Fatalf("HTTP %d %s", answered.Code, body)
	}
}

func TestTheAgentDoesNotStartWithoutItsDefinition(t *testing.T) {
	if _, _, err := Load(t.TempDir(), []string{"AGENT_NAME=support-rh", "AGUI_TOKEN=secret"}); err == nil {
		t.Fatal("started without a definition")
	}
}
