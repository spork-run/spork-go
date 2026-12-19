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

// WebhookEvent represents a signed Spork webhook JSON payload.
type WebhookEvent struct {
	Event       string  `json:"event"`
	JobID       string  `json:"job_id,omitempty"`
	Tool        string  `json:"tool,omitempty"`
	Status      string  `json:"status,omitempty"`
	URL         *string `json:"url,omitempty"`
	ExpiresAt   *string `json:"expires_at,omitempty"`
	CreditsUsed int64   `json:"credits_used,omitempty"`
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
	return &evt, nil
}
