// Package spork provides the official zero-dependency Go SDK for the Spork API (https://spork.run):
// website screenshots, HTML to PDF, URL to Markdown, structured JSON extraction, background removal,
// WebP/AVIF image transforms and upscaling, Whisper audio transcription (SRT/VTT), and FLUX.2 image generation.
//
// It uses the Go 1.22+ standard library only (CGO_ENABLED=0 compatible, no chromedp, headless Chrome,
// or libvips C bindings). Create a client with NewClient (passing "" reads SPORK_API_KEY from the environment):
//
//	client, err := spork.NewClient("", spork.WithAutoIdempotencyKey(true))
//
// By default the client refuses automatic 3xx redirects, retries GET and idempotent POST
// calls on 429/502/503/504 while honoring Retry-After, and supports custom transports via
// WithHTTPTransport without losing timeout or redirect protection.
package spork
