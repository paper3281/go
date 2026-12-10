package paper3281

import (
	"context"
	"os"
	"sync"
)

var defaultMu sync.Mutex
var defaultClient *Client

const DefaultBackendURL = "https://paper3281.onrender.com"

func backendURL() string {
	if value := os.Getenv("BACKEND_URL"); value != "" {
		return value
	}
	return DefaultBackendURL
}

// Configure sets the module-level conversation. URL and token can come from environment.
func Configure(config Config) error {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultClient != nil && defaultClient.IsConfigured() {
		return &Error{Code: "configuration", Message: "close the current client before configuring again"}
	}
	if config.BaseURL == "" {
		config.BaseURL = backendURL()
	}
	if config.Token == "" {
		config.Token = os.Getenv("BACKEND_API_TOKEN")
	}
	client, err := NewClient(config)
	if err != nil {
		return err
	}
	defaultClient = client
	return nil
}

func current() (*Client, error) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultClient != nil && defaultClient.IsConfigured() {
		return defaultClient, nil
	}
	client, err := NewClient(Config{BaseURL: backendURL(), Token: os.Getenv("BACKEND_API_TOKEN")})
	if err != nil {
		return nil, err
	}
	defaultClient = client
	return client, nil
}

// Ask starts a fresh module-level conversation.
func Ask(ctx context.Context, prompt string) (string, error) {
	client, err := current()
	if err != nil {
		return "", err
	}
	return client.Ask(ctx, prompt)
}

func Chat(ctx context.Context, message string) (string, error) {
	client, err := current()
	if err != nil {
		return "", err
	}
	return client.Chat(ctx, message)
}

func ResetChat(ctx context.Context) error {
	client, err := current()
	if err != nil {
		return err
	}
	return client.ResetChat(ctx)
}

func SetModel(ctx context.Context, model string) error {
	client, err := current()
	if err != nil {
		return err
	}
	return client.SetModel(ctx, model)
}

func GetModel(ctx context.Context) (string, error) {
	client, err := current()
	if err != nil {
		return "", err
	}
	return client.GetModel(ctx)
}

func IsConfigured() bool {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	return defaultClient != nil && defaultClient.IsConfigured()
}

func Close(ctx context.Context) error {
	defaultMu.Lock()
	client := defaultClient
	defaultClient = nil
	defaultMu.Unlock()
	if client == nil {
		return nil
	}
	return client.Close(ctx)
}
