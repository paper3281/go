package paper3281

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

// Print asks a fresh question, prints the full answer, and releases its session.
// It reads BACKEND_API_TOKEN from the trusted process environment. Callers may
// ignore the returned error for the shortest syntax; errors are also reported
// to stderr without including credentials or provider response bodies.
func Print(prompt string) error {
	token := os.Getenv("BACKEND_API_TOKEN")
	if token == "" {
		return reportPrintError(&Error{Code: "configuration", Message: "BACKEND_API_TOKEN is required in the server environment"})
	}
	client, err := NewClient(Config{BaseURL: backendURL(), Token: token})
	if err != nil {
		return reportPrintError(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 130*time.Second)
	defer cancel()
	answer, askErr := client.Ask(ctx, prompt)
	cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelCleanup()
	cleanupErr := client.Close(cleanupCtx)
	if askErr != nil {
		return reportPrintError(askErr)
	}
	if _, err := fmt.Fprintln(os.Stdout, answer); err != nil {
		return reportPrintError(err)
	}
	if cleanupErr != nil {
		return reportPrintError(cleanupErr)
	}
	return nil
}

func reportPrintError(err error) error {
	var apiErr *Error
	if errors.As(err, &apiErr) {
		_, _ = fmt.Fprintln(os.Stderr, "paper3281:", apiErr.Message)
	} else {
		_, _ = fmt.Fprintln(os.Stderr, "paper3281: could not print response")
	}
	return err
}
