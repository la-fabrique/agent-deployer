package messages

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func ask(key, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
	if key != "" {
		request.Header.Set("X-Api-Key", key)
	}
	recorder := httptest.NewRecorder()
	Handler().ServeHTTP(recorder, request)
	return recorder
}

func TestTheLastMessageIsRepeatedWhateverTheFormOfItsContent(t *testing.T) {
	for _, content := range []string{`"hello"`, `[{"type":"text","text":"hel"},{"type":"text","text":"lo"}]`} {
		got := ask("key", `{"model":"m","stream":true,"messages":[{"role":"user","content":"first"},{"role":"user","content":`+content+`}]}`)

		if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"text":"You said: hello"`) {
			t.Errorf("%s: HTTP %d %s", content, got.Code, got.Body)
		}
		if !strings.HasSuffix(got.Body.String(), "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n") {
			t.Errorf("%s: the stream does not end: %s", content, got.Body)
		}
	}
}

func TestAToolIsCalledOnlyWhenItIsOffered(t *testing.T) {
	const messages = `"stream":true,"messages":[{"role":"user","content":"call read_skill {\"name\":\"leave\"}"}]`

	offered := ask("key", `{`+messages+`,"tools":[{"name":"read_skill"}]}`).Body.String()
	if !strings.Contains(offered, `"name":"read_skill"`) || !strings.Contains(offered, `"partial_json":"{\"name\":\"leave\"}"`) ||
		!strings.Contains(offered, `"stop_reason":"tool_use"`) {
		t.Errorf("the tool is not called: %s", offered)
	}
	if got := ask("key", `{`+messages+`}`).Body.String(); !strings.Contains(got, "You said: call read_skill") {
		t.Errorf("a tool that is not offered is called: %s", got)
	}
}

func TestTheResultOfAToolIsRepeated(t *testing.T) {
	got := ask("key", `{"stream":true,"messages":[{"role":"user","content":[
		{"type":"tool_result","tool_use_id":"toolu_dev","content":[{"type":"text","text":"Leave rules"}]}]}]}`)

	if !strings.Contains(got.Body.String(), "You said: Leave rules") {
		t.Fatalf("the result is not repeated: %s", got.Body)
	}
}

func TestACallWithoutAKeyIsRefused(t *testing.T) {
	if got := ask("", `{"stream":true,"messages":[{"role":"user","content":"hello"}]}`); got.Code != http.StatusUnauthorized {
		t.Fatalf("HTTP %d", got.Code)
	}
}
