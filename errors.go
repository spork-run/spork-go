package spork

import "fmt"

type APIError struct {
	Status            int
	Code              string
	Message           string
	RequestID         string
	RetryAfterSeconds *int
	Details           map[string]any
}

func (e *APIError) Error() string {
	return fmt.Sprintf("spork api error [%d %s]: %s", e.Status, e.Code, e.Message)
}

func (e *APIError) IsRetryable() bool {
	return e.Status == 429 || e.Status == 502 || e.Status == 503 || e.Status == 504
}

func (e *APIError) IsRateLimited() bool {
	return e.Status == 429
}

func (e *APIError) IsInsufficientCredits() bool {
	return e.Status == 402
}

type BinaryResult struct {
	Data           []byte
	ContentType    string
	JobID          string
	CreditsCharged int
	ResultURL      string
}

type RawTextResult struct {
	Text           string
	ContentType    string
	JobID          string
	CreditsCharged int
}
