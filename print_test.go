package paper3281

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func capturePrint(t *testing.T, operation func() error) (string, string, error) {
	t.Helper()
	stdoutRead, stdoutWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderrRead, stderrWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previousStdout, previousStderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = stdoutWrite, stderrWrite
	defer func() { os.Stdout, os.Stderr = previousStdout, previousStderr }()
	stdout := make(chan string, 1)
	stderr := make(chan string, 1)
	go func() { data, _ := io.ReadAll(stdoutRead); stdout <- string(data) }()
	go func() { data, _ := io.ReadAll(stderrRead); stderr <- string(data) }()
	result := operation()
	_ = stdoutWrite.Close()
	_ = stderrWrite.Close()
	output, diagnostic := <-stdout, <-stderr
	_ = stdoutRead.Close()
	_ = stderrRead.Close()
	return output, diagnostic, result
}

func TestPrintMultilineAndCleanup(t *testing.T) {
	prompt := "Correct this code:\n```go\nfunc main() {\n```"
	answer := "Corrected code:\n```go\nfunc main() {}\n```\n" + strings.Repeat("Explanation. ", 500)
	var created, deleted atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-token" {
			t.Error("missing authorization")
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		switch r.URL.Path {
		case "/chat":
			if body["prompt"] != prompt || body["session_id"] != "" {
				t.Error("prompt changed or session reused")
			}
			number := created.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]string{"answer": answer, "session_id": "session-" + strconv.Itoa(int(number))})
		case "/session":
			deleted.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]bool{"closed": true})
		default:
			t.Error("unexpected route")
		}
	}))
	defer server.Close()
	t.Setenv("BACKEND_URL", server.URL)
	t.Setenv("BACKEND_API_TOKEN", "synthetic-token")
	for range 2 {
		output, diagnostic, err := capturePrint(t, func() error { return Print(prompt) })
		if err != nil || output != answer+"\n" || diagnostic != "" {
			t.Fatalf("print changed response: err=%v out length=%d diagnostic=%q", err, len(output), diagnostic)
		}
	}
	if created.Load() != 2 || deleted.Load() != 2 || IsConfigured() {
		t.Fatal("Print did not isolate and release its sessions")
	}
}

func TestPrintSafeErrors(t *testing.T) {
	t.Setenv("BACKEND_API_TOKEN", "")
	output, diagnostic, err := capturePrint(t, func() error { return Print("hello") })
	var apiErr *Error
	if output != "" || !errors.As(err, &apiErr) || apiErr.Code != "configuration" || !strings.Contains(diagnostic, "BACKEND_API_TOKEN") {
		t.Fatal("missing token was not reported safely")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	t.Setenv("BACKEND_URL", server.URL)
	t.Setenv("BACKEND_API_TOKEN", "synthetic-private-token")
	output, diagnostic, err = capturePrint(t, func() error { return Print("hello") })
	if output != "" || !errors.As(err, &apiErr) || apiErr.Code != "authentication" || strings.Contains(diagnostic, "synthetic-private-token") {
		t.Fatal("authentication failure was not reported safely")
	}
}
