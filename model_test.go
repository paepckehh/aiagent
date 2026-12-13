package aiagent

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testServer(t *testing.T, status int, body string) (server *httptest.Server, got chan chatRequest, gotAuth chan string) {
	t.Helper()
	got, gotAuth = make(chan chatRequest, 1), make(chan string, 1)
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s, want /v1/chat/completions", r.URL.Path)
		}
		var request chatRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("request is not JSON: %v", err)
		}
		got <- request
		gotAuth <- r.Header.Get("Authorization")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server, got, gotAuth
}

func completion(content string) string {
	return `{"choices":[{"message":{"role":"assistant","content":` + jsonQuoted(content) + `}}],"usage":{"prompt_tokens":12,"completion_tokens":3,"cost":0.00004}}`
}

func jsonQuoted(text string) string {
	encoded, _ := json.Marshal(text)
	return string(encoded)
}

var thinkStart = "<" + thinkEnd[2:len(thinkEnd)-1] + ">"

func TestModelDecide(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		cancel  bool
		wantErr bool
	}{
		{"strict json", `{"cancel": true, "confidence": 0.93, "reason": "clear cancel request"}`, true, false},
		{"fenced json", "```json\n{\"cancel\": false, \"confidence\": 0.4, \"reason\": \"only a question\"}\n```", false, false},
		{"reasoning prefix", thinkStart + "weighing options" + thinkEnd + `{"cancel": true, "confidence": 0.9, "reason": "x"}`, true, false},
		{"prose", "The customer wants to cancel.", false, true},
		{"empty", "", false, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(completion(test.content)))
			}))
			defer server.Close()
			model := NewModel(server.URL+"/v1/", "vendor/model", "secret")
			decision, err := model.Decide(t.Context(), "Please cancel")
			if (err != nil) != test.wantErr {
				t.Fatalf("Decide() error = %v, want error %v", err, test.wantErr)
			}
			if test.wantErr {
				return
			}
			if decision.Cancel != test.cancel || decision.Usage != (Usage{PromptTokens: 12, CompletionTokens: 3, Cost: 0.00004}) {
				t.Errorf("decision = %+v", decision)
			}
		})
	}
}

func TestModelReplyErrors(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()
	if _, err := NewModel(server.URL, "m", "").Reply(t.Context(), "Please cancel", "German"); err == nil {
		t.Error("Reply() error = nil, want the endpoint error")
	}
}

func TestModelRequest(t *testing.T) {
	t.Parallel()
	server, got, gotAuth := testServer(t, http.StatusOK, completion(`{"cancel": false, "confidence": 0.1, "reason": "spam"}`))
	model := NewModel(server.URL+"/v1", "vendor/model", "secret")
	if _, err := model.Decide(t.Context(), "Please cancel"); err != nil {
		t.Fatal(err)
	}
	request, auth := <-got, <-gotAuth
	if request.Model != "vendor/model" || auth != "Bearer secret" {
		t.Errorf("model = %q, auth = %q", request.Model, auth)
	}
	if request.Messages[0].Role != "system" || request.Messages[1].Content != "Please cancel" {
		t.Errorf("messages = %+v", request.Messages)
	}
	format, ok := request.ResponseFormat.(map[string]any)
	if !ok || format["type"] != "json_schema" {
		t.Errorf("response_format = %#v, want a json_schema", request.ResponseFormat)
	}
	_, _ = model.Reply(t.Context(), "Please cancel", "German")
	request = <-got
	if request.ResponseFormat != nil || request.Messages[0].Content != replySystem+"German" || !strings.Contains(request.Messages[1].Content, "Please cancel") {
		t.Errorf("reply request = %+v", request)
	}
}

func TestModelSendsNoAuthHeaderWithoutKey(t *testing.T) {
	t.Parallel()
	server, _, gotAuth := testServer(t, http.StatusOK, completion(`{"cancel": false, "confidence": 0.1, "reason": "spam"}`))
	if _, err := NewModel(server.URL+"/v1", "local", "").Decide(t.Context(), "Please cancel"); err != nil {
		t.Fatal(err)
	}
	if auth := <-gotAuth; auth != "" {
		t.Errorf("auth header = %q, want none", auth)
	}
}

func TestModelErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"endpoint error", http.StatusUnauthorized, `{"error":{"message":"Invalid API key"}}`, "Invalid API key"},
		{"not json", http.StatusBadGateway, "<html>Bad Gateway</html>", "Bad Gateway"},
		{"no choices", http.StatusOK, `{"choices":[]}`, "no choices"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			_, err := NewModel(server.URL, "m", "").Decide(t.Context(), "Please cancel")
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("Decide() error = %v, want it to contain %q", err, test.want)
			}
		})
	}
}

func TestModelStopsOnCancelledContext(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := NewModel(server.URL, "m", "").Decide(ctx, "Please cancel"); !errors.Is(err, context.Canceled) {
		t.Errorf("Decide() error = %v, want context.Canceled", err)
	}
}

func TestFromEnv(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		base     string
		decision string
		reply    string
		key      string
	}{
		{"local by default", nil, localURL, "gpt-oss:20b", "gpt-oss:20b", ""},
		{"openrouter with key", map[string]string{"OPENROUTER_API_KEY": "k"}, openRouterURL, "anthropic/claude-haiku-4.5", "anthropic/claude-sonnet-4.6", "k"},
		{"custom local server", map[string]string{"AIAGENT_BASE_URL": "http://localhost:8000/v1/", "AIAGENT_DECISION_MODEL": "qwen3"}, "http://localhost:8000/v1", "qwen3", "qwen3", ""},
		{"custom cloud models", map[string]string{"OPENROUTER_API_KEY": "k", "AIAGENT_DECISION_MODEL": "a/b", "AIAGENT_REPLY_MODEL": "c/d"}, openRouterURL, "a/b", "c/d", "k"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for key := range test.env {
				t.Setenv(key, test.env[key])
			}
			for _, key := range []string{"OPENROUTER_API_KEY", "AIAGENT_BASE_URL", "AIAGENT_DECISION_MODEL", "AIAGENT_REPLY_MODEL"} {
				if _, set := test.env[key]; !set {
					t.Setenv(key, "")
				}
			}
			got := FromEnv()
			for _, model := range []*Model{got.Decision, got.Reply} {
				if model.baseURL != test.base || model.apiKey != test.key {
					t.Errorf("model = %+v", model)
				}
			}
			if got.Decision.ID != test.decision || got.Reply.ID != test.reply {
				t.Errorf("decision model = %q, reply model = %q", got.Decision.ID, got.Reply.ID)
			}
		})
	}
}
