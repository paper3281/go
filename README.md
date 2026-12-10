# paper3281 Go SDK

A Go client for the paper3281 AI service. The service uses Google's Gemini provider behind an authenticated FastAPI backend. Provider credentials stay on the server; the Go application needs its own authorized `BACKEND_API_TOKEN` in its process environment.

## Install

The canonical module is `github.com/paper3281/go`. This repository is private, so direct installation requires GitHub read access and private Go module authentication:

```sh
go env -w GOPRIVATE=github.com/paper3281/*
go get github.com/paper3281/go@latest
```

The normal Go import is `import p "github.com/paper3281/go"`. The **short import** `import p "paper3281"` is project-local and requires the one-time setup below. Go cannot resolve that name globally without an import host. No domain or paid service is required for the project-local setup.

From a checkout of this repository, run once for each Go application with an existing `go.mod`:

```sh
go run tools/setup_go_short_import.go --project /path/to/myapp
```

The installer copies only the Go source, MIT license, and a local `go.mod` into `myapp/.paper3281-sdk`, then adds `require paper3281 v0.0.0` and `replace paper3281 => ./.paper3281-sdk` to the application's `go.mod`. Commit that snapshot with your application. Running setup again preserves the existing snapshot; run it in a new project to pick up a newer checkout.

## Ask and print

```go
package main

import p "paper3281"

func main() {
	p.Print(`Explain this code and suggest a correction:
func main() {`)
}
```

Set `BACKEND_API_TOKEN` in the trusted process environment before running. `BACKEND_URL` optionally overrides the default `https://paper3281.onrender.com`. Never put the backend token in browser code or source control. `Print` creates a fresh conversation, prints the full response, and closes the session. It returns an `error` if the application needs to handle failures; when ignored, a failure is reported to stderr but does not change the process exit status.

For cancellation, timeouts, chat memory, model selection, and independent user sessions, use `Ask(ctx, prompt)`, `Chat(ctx, message)`, or separate `NewClient` instances. The SDK does not bundle provider credentials. Hosted service access requires an authorized backend token.

## Verify

```sh
go fmt ./...
go vet ./...
go test -race ./...
```

Live hosted requests consume provider quota and are intentionally excluded from CI. The repository contains only the Go SDK, installer, tests, documentation, and the original MIT license notice. This SDK was extracted from the independent `google-ai-multisdk` project, which builds on the [original Google AI project](https://github.com/sanket-jadhav-cse/google-ai). The original `google_ai` Python package and its upstream repository are separate and unchanged.
