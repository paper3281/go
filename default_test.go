package paper3281

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModuleLevelAsk(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-token" {
			t.Error("missing authorization")
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		switch r.URL.Path {
		case "/chat":
			_ = json.NewEncoder(w).Encode(map[string]string{"answer": body["prompt"], "session_id": "one"})
		case "/session":
			_ = json.NewEncoder(w).Encode(map[string]bool{"closed": true})
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
		}
	}))
	defer server.Close()
	t.Setenv("BACKEND_URL", server.URL)
	t.Setenv("BACKEND_API_TOKEN", "synthetic-token")
	defer Close(context.Background())
	answer, err := Ask(context.Background(), "hello")
	if err != nil || answer != "hello" {
		t.Fatalf("ask: %q %v", answer, err)
	}
	if !IsConfigured() {
		t.Fatal("module client was not configured")
	}
	answer, err = Chat(context.Background(), "again")
	if err != nil || answer != "again" {
		t.Fatalf("chat: %q %v", answer, err)
	}
}

func TestHostedBackendDefault(t *testing.T) {
	t.Setenv("BACKEND_URL", "")
	if backendURL() != "https://paper3281.onrender.com" {
		t.Fatal("unexpected default backend URL")
	}
}

func TestMultilinePromptAndLongAnswer(t *testing.T) {
	prompt := "Correct this code:\n```go\nfunc main() {\n```"
	answer := "Corrected code:\n```go\nfunc main() {}\n```\n" + strings.Repeat("Explanation. ", 10000)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/session" {
			_ = json.NewEncoder(w).Encode(map[string]bool{"closed": true})
			return
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["prompt"] != prompt {
			t.Error("multiline prompt changed")
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"answer": answer, "session_id": "one"})
	}))
	defer server.Close()
	client, err := NewClient(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	got, err := client.Ask(context.Background(), prompt)
	if err != nil || got != answer {
		t.Fatal("long answer was changed")
	}
	if err := client.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}
