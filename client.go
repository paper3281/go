// Package paper3281 connects Go applications to the paper3281 service.
package paper3281

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Error identifies a backend, timeout, or transport failure without exposing credentials.
type Error struct {
	Code    string
	Status  int
	Message string
	Cause   error
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.Cause }

// Config holds the service connection settings. Token must be kept server-side.
type Config struct {
	BaseURL    string
	Token      string
	Timeout    time.Duration
	HTTPClient *http.Client
}

// Client owns one conversation. Use a separate Client for each user or chat.
type Client struct {
	mu         sync.Mutex
	baseURL    string
	token      string
	httpClient *http.Client
	sessionID  string
	model      string
	closed     bool
}

// NewClient constructs a client for a configured backend URL.
func NewClient(config Config) (*Client, error) {
	parsed, err := url.Parse(config.BaseURL)
	if err != nil || parsed == nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, &Error{Code: "configuration", Message: "invalid backend URL"}
	}
	if config.Timeout < 0 {
		return nil, &Error{Code: "configuration", Message: "timeout must be non-negative"}
	}
	client := config.HTTPClient
	if client == nil {
		timeout := config.Timeout
		if timeout == 0 {
			timeout = 130 * time.Second
		}
		client = &http.Client{Timeout: timeout}
	}
	return &Client{baseURL: strings.TrimRight(config.BaseURL, "/"), token: config.Token, httpClient: client}, nil
}

func (c *Client) IsConfigured() bool { c.mu.Lock(); defer c.mu.Unlock(); return !c.closed }

// Ask starts a fresh conversation that later Chat calls can continue.
func (c *Client) Ask(ctx context.Context, prompt string) (string, error) {
	if strings.TrimSpace(prompt) == "" {
		return "", &Error{Code: "configuration", Message: "prompt must be non-empty text"}
	}
	if utf8.RuneCountInString(prompt) > 8000 {
		return "", &Error{Code: "configuration", Message: "prompt exceeds 8000 characters"}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return "", &Error{Code: "closed", Message: "client is closed"}
	}
	if err := c.reset(ctx); err != nil {
		return "", err
	}
	var response struct {
		Answer    string `json:"answer"`
		SessionID string `json:"session_id"`
	}
	request := map[string]string{"prompt": prompt}
	if c.model != "" {
		request["model"] = c.model
	}
	if err := c.request(ctx, http.MethodPost, "/chat", request, &response); err != nil {
		return "", err
	}
	if response.SessionID == "" {
		return "", &Error{Code: "backend", Message: "backend response has no session ID"}
	}
	c.sessionID = response.SessionID
	return response.Answer, nil
}

// Chat sends a turn in this client's current conversation.
func (c *Client) Chat(ctx context.Context, message string) (string, error) {
	if strings.TrimSpace(message) == "" {
		return "", &Error{Code: "configuration", Message: "message must be non-empty text"}
	}
	if utf8.RuneCountInString(message) > 8000 {
		return "", &Error{Code: "configuration", Message: "message exceeds 8000 characters"}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return "", &Error{Code: "closed", Message: "client is closed"}
	}
	request := map[string]string{"prompt": message}
	if c.sessionID != "" {
		request["session_id"] = c.sessionID
	} else if c.model != "" {
		request["model"] = c.model
	}
	var response struct {
		Answer    string `json:"answer"`
		SessionID string `json:"session_id"`
	}
	if err := c.request(ctx, http.MethodPost, "/chat", request, &response); err != nil {
		return "", err
	}
	if response.SessionID == "" {
		return "", &Error{Code: "backend", Message: "backend response has no session ID"}
	}
	c.sessionID = response.SessionID
	return response.Answer, nil
}

// ResetChat deletes the current backend session. A later Chat starts a new one.
func (c *Client) ResetChat(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return &Error{Code: "closed", Message: "client is closed"}
	}
	return c.reset(ctx)
}

func (c *Client) reset(ctx context.Context) error {
	if c.sessionID == "" {
		return nil
	}
	id := c.sessionID
	c.sessionID = ""
	err := c.request(ctx, http.MethodDelete, "/session", map[string]string{"session_id": id}, nil)
	var apiErr *Error
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
		return nil
	}
	return err
}

// SetModel applies to future Ask requests and resets an existing chat's history.
func (c *Client) SetModel(ctx context.Context, model string) error {
	model = strings.TrimSpace(model)
	if model == "" {
		return &Error{Code: "configuration", Message: "model must be non-empty text"}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return &Error{Code: "closed", Message: "client is closed"}
	}
	if c.sessionID != "" {
		var response struct {
			Model string `json:"model"`
		}
		if err := c.request(ctx, http.MethodPut, "/session/model", map[string]string{"session_id": c.sessionID, "model": model}, &response); err != nil {
			return err
		}
	}
	c.model = model
	return nil
}

// GetModel reads the active session's model, or the locally selected model before a chat.
// An empty string means no model has been selected locally yet.
func (c *Client) GetModel(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return "", &Error{Code: "closed", Message: "client is closed"}
	}
	if c.sessionID == "" {
		return c.model, nil
	}
	var response struct {
		Model string `json:"model"`
	}
	path := "/session/model?session_id=" + url.QueryEscape(c.sessionID)
	if err := c.request(ctx, http.MethodGet, path, nil, &response); err != nil {
		return "", err
	}
	c.model = response.Model
	return response.Model, nil
}

// Close releases the backend session and prevents later requests.
func (c *Client) Close(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	err := c.reset(ctx)
	c.closed = true
	return err
}

func (c *Client) request(ctx context.Context, method, path string, payload any, out any) error {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return &Error{Code: "configuration", Message: "invalid request", Cause: err}
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return &Error{Code: "configuration", Message: "could not prepare request", Cause: err}
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	response, err := c.httpClient.Do(req)
	if err != nil {
		code := "network"
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			code = "timeout"
		}
		if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
			code = "cancelled"
		}
		return &Error{Code: code, Message: "backend request failed", Cause: err}
	}
	defer response.Body.Close()
	const maxResponseBytes = 8 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return &Error{Code: "network", Message: "could not read backend response", Cause: err}
	}
	if len(data) > maxResponseBytes {
		return &Error{Code: "backend", Status: response.StatusCode, Message: "backend response is too large"}
	}
	if response.StatusCode >= 400 {
		code := "http"
		var backendError struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &backendError)
		switch response.StatusCode {
		case 401:
			code = "authentication"
		case 404:
			code = "not_found"
		case 429:
			code = "rate_limit"
		default:
			if response.StatusCode >= 500 {
				code = "backend"
			}
		}
		switch backendError.Error {
		case "RateLimitError":
			code = "rate_limit"
		case "AuthenticationError":
			code = "authentication"
		case "NetworkError":
			code = "network"
		case "ModelError":
			code = "model"
		}
		return &Error{Code: code, Status: response.StatusCode, Message: fmt.Sprintf("backend request failed (HTTP %d)", response.StatusCode)}
	}
	if out != nil && json.Unmarshal(data, out) != nil {
		return &Error{Code: "backend", Status: response.StatusCode, Message: "invalid backend response"}
	}
	return nil
}
