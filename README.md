# spork-go

Zero-dependency Go SDK for the [Spork API](https://spork.run).

- Standard library only (`go.mod` has zero external dependencies).
- Typed request/response structs and constants generated from `https://api.spork.run/openapi.json`.
- Custom `*http.Client` via `spork.WithHTTPClient(client)`.
- Refuses automatic 3xx redirects by default.
- Safe `429` (`Retry-After`) and `502`/`503` retries on `GET` or idempotent tool calls.
- Bounded-concurrency `spork.Batch` helper and constant-time `spork.VerifyWebhookSignature`.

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

	shot, err := client.Screenshot(context.Background(), spork.ScreenshotWebsiteRequest{
		URL:            spork.Ptr("https://stripe.com"),
		ViewportPreset: spork.Ptr(string(spork.ViewportPresetDesktop)),
		BlockBanners:   spork.Ptr(true),
	}, nil)
	if err != nil {
		panic(err)
	}
	fmt.Println(*shot.URL, shot.CreditsUsed)
}
```

## Live Smoke Test

```bash
SPORK_API_KEY=spork_live_... go run ./examples/smoke
```

## Links

- Docs: https://spork.run/docs/quickstart
- OpenAPI 3.1: https://api.spork.run/openapi.json
- License: MIT
