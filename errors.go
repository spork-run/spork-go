package spork

import "fmt"

// APIError represents a non-2xx HTTP response from the Spork API.
type APIError struct {
	Status            int
	Code              string
	Message           string
	RequestID         string
	RetryAfterSeconds *int
	Details           map[string]any
	RawBody           string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("spork api error [%d %s]: %s", e.Status, e.Code, e.Message)
}

// IsRetryable reports whether the error is transient (429 or 5xx) and safe to retry with backoff.
func (e *APIError) IsRetryable() bool {
	return e.Status == 429 || e.Status == 500 || e.Status == 502 || e.Status == 503 || e.Status == 504
}

// IsRateLimited reports whether rate or concurrency limits were hit (HTTP 429).
func (e *APIError) IsRateLimited() bool {
	return e.Status == 429
}

// IsInsufficientCredits reports whether the workspace ran out of credits (HTTP 402).
func (e *APIError) IsInsufficientCredits() bool {
	return e.Status == 402
}

// BinaryResult contains raw binary bytes returned by *Binary or DownloadJob endpoints.
type BinaryResult struct {
	Data           []byte
	ContentType    string
	JobID          string
	CreditsCharged int
	ResultURL      string
}

// RawTextResult contains raw text/SRT/VTT output returned by TranscribeRaw or TranscribeFileRaw.
type RawTextResult struct {
	Text           string
	ContentType    string
	JobID          string
	CreditsCharged int
}
