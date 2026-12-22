package spork

import "fmt"

// APIError represents a non-2xx HTTP response from the Spork API.
// Use errors.As(err, &apiErr) to inspect it.
type APIError struct {
	Status            int
	Code              string
	Message           string
	RequestID         string
	RetryAfterSeconds *int
	Details           map[string]any
	RawBody           string
	// JobID is the job associated with the error, when the API created one (e.g. refunded
	// failures, 409 job_in_progress, or 422 previous_attempt_failed).
	JobID string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("spork api error [%d %s]: %s", e.Status, e.Code, e.Message)
}

// IsRetryable reports whether the error is transient (429 or 5xx) and safe to retry with backoff.
// It also reports true for 409 job_in_progress, which means an earlier request with the same
// Idempotency-Key is still running: retry with the same key to receive its result.
func (e *APIError) IsRetryable() bool {
	if e.Status == 409 && e.Code == errCodeJobInProgress {
		return true
	}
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
	// CreditsRemaining is the spendable balance after this call (X-Credits-Remaining).
	// It is 0 for DownloadJob, which does not report a balance.
	CreditsRemaining int
	// IdempotentReplay is true when the API replayed a stored result for a reused Idempotency-Key.
	IdempotentReplay bool
	// PartialLoad is true when the page was still loading at the wait limit (X-Partial-Load).
	PartialLoad bool
	// RequestID is the X-Request-Id to quote to support.
	RequestID string
}

// RawTextResult contains raw text/SRT/VTT output returned by TranscribeRaw or TranscribeFileRaw.
type RawTextResult struct {
	Text           string
	ContentType    string
	JobID          string
	CreditsCharged int
	// ResultURL is the signed URL of the stored transcript, if stored (X-Result-Url).
	ResultURL string
	// CreditsRemaining is the spendable balance after this call (X-Credits-Remaining).
	CreditsRemaining int
	// IdempotentReplay is true when the API replayed a stored result for a reused Idempotency-Key.
	IdempotentReplay bool
	// RequestID is the X-Request-Id to quote to support.
	RequestID string
}
