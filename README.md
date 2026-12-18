# spork-go

Official zero-dependency Go SDK for [Spork API](https://spork.run) — 8 pay-as-you-go web, document, image, audio, and FLUX.2 generation tools on one prepaid credit balance.

- **Zero external dependencies** — Go 1.22+ standard library only.
- **Drop-in `*http.Client`** — pass `spork.WithHTTPClient(client)` for custom proxies, OpenTelemetry transports, or test mocks.
- **Safe retries** — retries `429` (honoring `Retry-After`) and `502`/`503` only on `GET` or calls with an `Idempotency-Key`.
- **Concurrency helper** — `spork.Batch(ctx, items, 8, worker)` preserves slice order under bounded concurrency.
- **Zero-storage binary mode** — stream PDF, PNG, WebP, and AVIF bytes directly with `"store": false`.

## Install

```bash
go get github.com/spork-run/spork-go
```

## Quickstart

```go
package main

import (
	"context"
	"fmt"
	"os"

	spork "github.com/spork-run/spork-go"
)

func main() {
	client, err := spork.NewClient(
		os.Getenv("SPORK_API_KEY"),
		spork.WithAutoIdempotencyKey(true),
	)
	if err != nil {
		panic(err)
	}

	shot, err := client.Screenshot(context.Background(), map[string]any{
		"url":             "https://stripe.com",
		"viewport_preset": "desktop",
		"block_banners":   true,
	}, nil)
	if err != nil {
		panic(err)
	}
	fmt.Println(shot["url"], shot["credits_used"])
}
```

## Links

- Docs & API Reference: https://spork.run/docs/quickstart
- OpenAPI 3.1 Spec: https://api.spork.run/openapi.json
- MCP Server: https://spork.run/mcp
- License: MIT
