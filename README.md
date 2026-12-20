# spork-go

[![CI](https://github.com/spork-run/spork-go/actions/workflows/ci.yml/badge.svg)](https://github.com/spork-run/spork-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/spork-run/spork-go.svg)](https://pkg.go.dev/github.com/spork-run/spork-go)
[![Version](https://img.shields.io/github/v/tag/spork-run/spork-go?label=version&color=2557d6)](https://pkg.go.dev/github.com/spork-run/spork-go)
[![Zero Dependencies](https://img.shields.io/badge/dependencies-0%20stdlib-2557d6.svg)](https://spork.run/sdk/go)
[![Go 1.22+](https://img.shields.io/badge/go-1.22%2B%20%C2%B7%20CGO__ENABLED%3D0-141413.svg)](https://spork.run/sdk/go)
[![License: MIT](https://img.shields.io/badge/license-MIT-16a34a.svg)](./LICENSE)

<p>
  <a href="https://spork.run/sdk/go">
    <img src="https://spork.run/og/sdk-go.png" alt="Spork Go SDK (github.com/spork-run/spork-go)" width="720" />
  </a>
</p>

Zero-dependency Go SDK (`stdlib` only, `CGO_ENABLED=0` static binary compatible) for the [Spork API](https://spork.run): **HTML to PDF**, **website screenshots**, **URL to Markdown**, **structured JSON extraction**, **background removal**, **WebP/AVIF image transforms and upscaling**, **Whisper audio transcription (SRT/VTT)**, and **FLUX.2 image generation** on one prepaid credit balance.

No `chromedp`, headless Chrome, `wkhtmltopdf`, or `libvips` C bindings in your service or `scratch`/`distroless` Docker images.

- **Zero external dependencies**: Standard library only (Go 1.22+, zero `require` lines in `go.mod`).
- **Typed API**: Request/response structs and constants generated from `https://api.spork.run/openapi.json`.
- **Drop-in HTTP**: Pass `spork.WithHTTPTransport(rt)` (preserves default timeout and no-redirect safety) or `spork.WithHTTPClient(client)`.
- **Safe retries**: Retries `429` (numeric and HTTP-date `Retry-After` up to 30s), `502`/`503`/`504`, and transport errors with jitter, only on `GET` or calls with an `Idempotency-Key`.
- **Bounded concurrency**: `spork.Batch` (fail-fast with context cancellation) and `spork.BatchSettled` (partial results preserved).

## Install

```bash
go get github.com/spork-run/spork-go
```

Published on [pkg.go.dev](https://pkg.go.dev/github.com/spork-run/spork-go) · Full docs at [spork.run/sdk/go](https://spork.run/sdk/go)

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
	// Pass "" to read SPORK_API_KEY from the environment automatically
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

## Batching, File Uploads & Error Helpers

- **Batching**: `spork.Batch(ctx, items, 8, fn)` cancels remaining work on first error; `spork.BatchSettled(ctx, items, 8, fn)` returns per-item `BatchResult[R]` values.
- **Multipart uploads**: `RemoveBackgroundFile`, `RemoveBackgroundFileBinary`, `ImageTransformFile`, `ImageTransformFileBinary`, `TranscribeFile`, `TranscribeFileRaw`.
- **Second files**: pass `spork.MultipartFile{Data, Filename, ContentType}` as `fields["bg_image_file"]` (background removal) or `fields["watermark_file"]` (image transform).
- **Raw captions**: `TranscribeRaw` and `TranscribeFileRaw` return `*spork.RawTextResult`.
- **Queue-worker error helpers** on `*spork.APIError`: `IsRetryable()` (also true for `409 job_in_progress`: retry with the same Idempotency-Key), `IsRateLimited()`, `IsInsufficientCredits()`, plus `JobID`, `RequestID` and `RawBody`.

## Verify Webhook Signatures

```go
// Verifies Standard Webhooks headers (webhook-id, webhook-timestamp, webhook-signature)
event, err := spork.ParseWebhookEvent(
	rawBody,
	r.Header,
	os.Getenv("SPORK_WEBHOOK_SECRET"),
	0, // default 5-minute replay tolerance
)
```

## Live Smoke Test

```bash
SPORK_API_KEY=spork_live_... go run ./examples/smoke
```

## All 8 Tools & Helpers

| Capability | Methods | Endpoint | Cost |
| :--- | :--- | :--- | :--- |
| Website screenshots | `Screenshot`, `ScreenshotBinary` | `POST /v1/screenshot` | 1 credit ($0.005) |
| URL & document to Markdown (RAG) | `URLToMarkdown` | `POST /v1/markdown` | 1 credit ($0.005) |
| Structured JSON extraction | `URLToJSON` | `POST /v1/extract` | 5 credits ($0.025) |
| HTML / URL to PDF invoices | `HTMLToPDF`, `HTMLToPDFBinary` | `POST /v1/pdf` | 1 credit ($0.005) |
| Background removal (BiRefNet) | `RemoveBackground`, `RemoveBackgroundBinary`, `RemoveBackgroundFile`, `RemoveBackgroundFileBinary` | `POST /v1/bg-remove` | 1 credit ($0.005) |
| Image transform, WebP/AVIF & 2x upscale | `ImageTransform`, `ImageTransformBinary`, `ImageTransformFile`, `ImageTransformFileBinary` | `POST /v1/image` | 1 credit ($0.005) |
| Audio transcription (Whisper, SRT/VTT) | `Transcribe`, `TranscribeRaw`, `TranscribeFile`, `TranscribeFileRaw` | `POST /v1/transcribe` | 1 credit/min ($0.30/hr) |
| FLUX.2 image generation & editing | `GenerateImage`, `GenerateImageBinary` | `POST /v1/image-generate` | from 2 credits ($0.01) |

Account, jobs & webhooks (0 credits): `GetBalance`, `EstimateCost`, `ListJobs`, `GetJob`, `DeleteJob`, `DownloadJob`, `GetUsage`, `GetBillingPacks`, `GetWebhookSecret`, `RotateWebhookSecret`, `TestWebhook`, `ListWebhookDeliveries`.

## Security & Supply Chain

- **Zero third-party dependencies**: `go.mod` has no external `require` entries; plain, auditable Go source with no telemetry.
- **Safe defaults**: Refuses automatic `3xx` redirects so `Authorization` headers never leak cross-origin; constant-time HMAC-SHA256 webhook verification. See [SECURITY.md](https://github.com/spork-run/.github/blob/main/SECURITY.md).

## Links

- Go SDK Guide: https://spork.run/sdk/go
- Go Reference (pkg.go.dev): https://pkg.go.dev/github.com/spork-run/spork-go
- Docs & Quickstart: https://spork.run/docs/quickstart
- Pricing: https://spork.run/pricing
- OpenAPI 3.1 Spec: https://api.spork.run/openapi.json
- MCP Server for AI Agents: https://spork.run/mcp
- License: MIT
