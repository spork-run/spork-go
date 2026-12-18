// Package spork provides the official zero-dependency Go SDK for the Spork API (https://spork.run).
//
// Create a client with NewClient (passing "" reads SPORK_API_KEY from the environment):
//
//	client, err := spork.NewClient("", spork.WithAutoIdempotencyKey(true))
//
// By default the client refuses automatic 3xx redirects, retries GET and idempotent POST
// calls on 429/502/503/504 while honoring Retry-After, and supports custom transports via
// WithHTTPTransport without losing timeout or redirect protection.
package spork
