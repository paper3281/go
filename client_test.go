package paper3281

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSessionsAndModel(t *testing.T) {
	sessions := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing auth")
		}
		if r.Method == http.MethodGet && r.URL.Path == "/session/model" {
			if r.URL.Query().Get("session_id") == "" {
				t.Error("missing session ID")
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"model": "gemini-test"})
			return
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/chat":
			if payload["session_id"] == "" {
				sessions++
				payload["session_id"] = "session-" + string(rune('0'+sessions))
			}
			if err := json.NewEncoder(w).Encode(map[string]string{"answer": "ok", "session_id": payload["session_id"]}); err != nil {
				t.Fatal(err)
			}
		case "/session/model":
			if err := json.NewEncoder(w).Encode(map[string]string{"model": payload["model"]}); err != nil {
				t.Fatal(err)
			}
		case "/session":
			if err := json.NewEncoder(w).Encode(map[string]bool{"closed": true}); err != nil {
				t.Fatal(err)
			}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	ctx := context.Background()
	a, err := NewClient(Config{BaseURL: server.URL, Token: "test-token"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewClient(Config{BaseURL: server.URL, Token: "test-token"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SetModel(ctx, "gemini-test"); err != nil {
		t.Fatal(err)
	}
	if got, err := a.Ask(ctx, "first"); err != nil || got != "ok" {
		t.Fatalf("first: %q %v", got, err)
	}
	if got, err := a.Chat(ctx, "followup"); err != nil || got != "ok" {
		t.Fatalf("followup: %q %v", got, err)
	}
	if got, err := b.Chat(ctx, "other"); err != nil || got != "ok" {
		t.Fatalf("other: %q %v", got, err)
	}
	if model, err := a.GetModel(ctx); err != nil || model != "gemini-test" {
		t.Fatalf("model: %q %v", model, err)
	}
	if err := a.ResetChat(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := a.Chat(ctx, "new"); err != nil || got != "ok" {
		t.Fatalf("new: %q %v", got, err)
	}
	if sessions != 3 {
		t.Fatalf("want 3 independent sessions, got %d", sessions)
	}
	if err := a.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if a.IsConfigured() {
		t.Fatal("closed client is configured")
	}
}

func TestTypedRateLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(429) }))
	defer server.Close()
	client, err := NewClient(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Ask(context.Background(), "hello")
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != "rate_limit" || apiErr.Status != 429 {
		t.Fatalf("wrong error: %v", err)
	}
}

func TestProviderRateLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"RateLimitError","message":"Gemini API rate limit reached."}`))
	}))
	defer server.Close()
	client, err := NewClient(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Ask(context.Background(), "hello")
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != "rate_limit" || apiErr.Status != 502 {
		t.Fatalf("wrong error: %v", err)
	}
}

func TestModelError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":"ModelError"}`))
	}))
	defer server.Close()
	client, err := NewClient(Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Ask(context.Background(), "hello")
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != "model" || apiErr.Status != 422 {
		t.Fatalf("wrong error: %v", err)
	}
}
