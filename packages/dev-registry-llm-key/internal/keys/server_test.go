package keys

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const hash = "sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"

func call(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, httptest.NewRequest(method, path, strings.NewReader(body)))
	return recorder
}

func TestADeclaredKeyIsListedThenRevoked(t *testing.T) {
	h := New().Handler()
	declared := call(t, h, http.MethodPut, keysPath, `{"resources":[{"value":{"keyHash":"`+hash+`","metadata":{"agent":"support-rh"}}}]}`)
	if declared.Code != http.StatusOK {
		t.Fatalf("declare: HTTP %d %s", declared.Code, declared.Body)
	}
	id := strings.Split(strings.Split(declared.Body.String(), `"id":"`)[1], `"`)[0]
	if listed := call(t, h, http.MethodGet, keysPath, ""); !strings.Contains(listed.Body.String(), hash) {
		t.Fatalf("the declared key is not listed: %s", listed.Body)
	}
	if revoked := call(t, h, http.MethodDelete, keysPath+"/"+id, ""); revoked.Code != http.StatusOK {
		t.Fatalf("revoke: HTTP %d", revoked.Code)
	}
	if again := call(t, h, http.MethodDelete, keysPath+"/"+id, ""); again.Code != http.StatusNotFound {
		t.Fatalf("a revoked key is still known: HTTP %d", again.Code)
	}
}

func TestAKeyWithBothAValueAndAHashIsRefused(t *testing.T) {
	h := New().Handler()
	if r := call(t, h, http.MethodPut, keysPath, `{"resources":[{"value":{"keyHash":"`+hash+`","key":"k"}}]}`); r.Code != http.StatusBadRequest {
		t.Fatalf("HTTP %d", r.Code)
	}
}

func TestAReadOnlyRegistryRefusesWritesAndAnUnreachableOneEverything(t *testing.T) {
	h := New().Handler()
	call(t, h, http.MethodPut, "/scenario", `{"name":"read-only"}`)
	if r := call(t, h, http.MethodPut, keysPath, `{"resources":[{"value":{"keyHash":"`+hash+`"}}]}`); r.Code != http.StatusForbidden {
		t.Fatalf("read-only: HTTP %d", r.Code)
	}
	call(t, h, http.MethodPut, "/scenario", `{"name":"unreachable"}`)
	if r := call(t, h, http.MethodGet, keysPath, ""); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("unreachable: HTTP %d", r.Code)
	}
}
