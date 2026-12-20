package spork

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Standard Webhooks HTTP header names.
const (
	HeaderWebhookID        = "webhook-id"
	HeaderWebhookTimestamp = "webhook-timestamp"
	HeaderWebhookSignature = "webhook-signature"

	maxWebhookIDLength       = 256
	maxSignatureHeaderLength = 4096
)

func isSafeWebhookID(id string) bool {
	if id == "" || len(id) > maxWebhookIDLength {
		return false
	}
	for i := 0; i < len(id); i++ {
		if id[i] <= 0x20 || id[i] == 0x7f {
			return false
		}
	}
	return true
}

// ErrInvalidWebhookSignature is returned by ParseWebhookEvent when signature verification fails.
var ErrInvalidWebhookSignature = errors.New("spork: invalid or expired Standard Webhooks signature")

// WebhookEvent is a signed Spork webhook in the default "spork" format:
// {"id": "...", "event": "job.succeeded", "timestamp": "...", "data": {...}}.
// Data holds the tool's JSON response. For convenience, ParseWebhookEvent also copies
// data.job_id, tool, status, url, expires_at and credits_used onto the top-level fields.
type WebhookEvent struct {
	ID        string            `json:"id,omitempty"`
	Event     string            `json:"event"`
	Timestamp string            `json:"timestamp,omitempty"`
	Data      *WebhookEventData `json:"data,omitempty"`

	JobID       string  `json:"job_id,omitempty"`
	Tool        string  `json:"tool,omitempty"`
	Status      string  `json:"status,omitempty"`
	URL         *string `json:"url,omitempty"`
	ExpiresAt   *string `json:"expires_at,omitempty"`
	CreditsUsed int64   `json:"credits_used,omitempty"`
}

// WebhookEventData is the event payload (the tool's JSON response for job.succeeded).
type WebhookEventData struct {
	JobID          string          `json:"job_id,omitempty"`
	Tool           string          `json:"tool,omitempty"`
	Status         string          `json:"status,omitempty"`
	URL            *string         `json:"url,omitempty"`
	ExpiresAt      *string         `json:"expires_at,omitempty"`
	CreditsUsed    int64           `json:"credits_used,omitempty"`
	CreditsCharged int64           `json:"credits_charged,omitempty"`
	LatencyMs      int64           `json:"latency_ms,omitempty"`
	Raw            json.RawMessage `json:"-"`
}

func (d *WebhookEventData) UnmarshalJSON(b []byte) error {
	type plain WebhookEventData
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*d = WebhookEventData(p)
	d.Raw = append(json.RawMessage(nil), b...)
	return nil
}

func (e *WebhookEvent) hoistData() {
	d := e.Data
	if d == nil {
		return
	}
	if e.JobID == "" {
		e.JobID = d.JobID
	}
	if e.Tool == "" {
		e.Tool = d.Tool
	}
	if e.Status == "" {
		e.Status = d.Status
	}
	if e.URL == nil {
		e.URL = d.URL
	}
	if e.ExpiresAt == nil {
		e.ExpiresAt = d.ExpiresAt
	}
	if e.CreditsUsed == 0 {
		e.CreditsUsed = d.CreditsUsed
		if e.CreditsUsed == 0 {
			e.CreditsUsed = d.CreditsCharged
		}
	}
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func decodeBase64Strict(s string) ([]byte, bool) {
	if s == "" || len(s)%4 != 0 {
		return nil, false
	}
	b, err := base64.StdEncoding.Strict().DecodeString(s)
	if err != nil || len(b) == 0 {
		return nil, false
	}
	return b, true
}

func decodeWebhookSecret(webhookSecret string) []byte {
	if strings.HasPrefix(webhookSecret, "whsec_") {
		if decoded, ok := decodeBase64Strict(webhookSecret[6:]); ok {
			return decoded
		}
	}
	return []byte(webhookSecret)
}

// VerifyWebhookSignature verifies Standard Webhooks headers (`webhook-id`, `webhook-timestamp`,
// `webhook-signature`) in constant time using HMAC-SHA256 over `${id}.${timestamp}.${rawBody}`.
func VerifyWebhookSignature(rawBody []byte, headers http.Header, webhookSecret string, toleranceSeconds int64, nowUnix ...int64) bool {
	if headers == nil || webhookSecret == "" || toleranceSeconds < 0 {
		return false
	}
	if toleranceSeconds == 0 {
		toleranceSeconds = 300
	}
	webhookID := strings.TrimSpace(headers.Get(HeaderWebhookID))
	webhookTS := strings.TrimSpace(headers.Get(HeaderWebhookTimestamp))
	webhookSig := strings.TrimSpace(headers.Get(HeaderWebhookSignature))
	if !isSafeWebhookID(webhookID) || webhookTS == "" || webhookSig == "" || len(webhookSig) > maxSignatureHeaderLength {
		return false
	}
	if !isASCIIDigits(webhookTS) {
		return false
	}
	ts, err := strconv.ParseInt(webhookTS, 10, 64)
	if err != nil || ts <= 0 {
		return false
	}

	current := time.Now().Unix()
	if len(nowUnix) > 0 {
		current = nowUnix[0]
	}
	var diff uint64
	if current >= ts {
		diff = uint64(current) - uint64(ts)
	} else {
		diff = uint64(ts) - uint64(current)
	}
	if diff > uint64(toleranceSeconds) {
		return false
	}

	var sigs [][]byte
	for _, part := range strings.Fields(webhookSig) {
		ver, b64, ok := strings.Cut(part, ",")
		if !ok || ver != "v1" {
			continue
		}
		if decoded, ok := decodeBase64Strict(b64); ok && len(decoded) == 32 {
			sigs = append(sigs, decoded)
			if len(sigs) >= 5 {
				break
			}
		}
	}
	if len(sigs) == 0 {
		return false
	}

	mac := hmac.New(sha256.New, decodeWebhookSecret(webhookSecret))
	mac.Write([]byte(webhookID + "." + webhookTS + "."))
	mac.Write(rawBody)
	expected := mac.Sum(nil)
	for _, s := range sigs {
		if hmac.Equal(s, expected) {
			return true
		}
	}
	return false
}

// ParseWebhookEvent verifies Standard Webhooks headers and unmarshals the JSON WebhookEvent.
func ParseWebhookEvent(rawBody []byte, headers http.Header, webhookSecret string, toleranceSeconds int64, nowUnix ...int64) (*WebhookEvent, error) {
	if !VerifyWebhookSignature(rawBody, headers, webhookSecret, toleranceSeconds, nowUnix...) {
		return nil, ErrInvalidWebhookSignature
	}
	trimmed := bytes.TrimSpace(rawBody)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("spork: webhook payload must be a JSON object")
	}
	var evt WebhookEvent
	if err := json.Unmarshal(trimmed, &evt); err != nil {
		return nil, err
	}
	evt.hoistData()
	return &evt, nil
}
