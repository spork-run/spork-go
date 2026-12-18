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

type BinaryResult struct {
	Data           []byte
	ContentType    string
	JobID          string
	CreditsCharged int
	ResultURL      string
}
