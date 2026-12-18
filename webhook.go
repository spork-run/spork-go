package spork

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
)

// HeaderWebhookSignature is the HTTP header carrying Spork's HMAC signature.
const HeaderWebhookSignature = "X-Spork-Signature"

// ErrInvalidWebhookSignature is returned by ParseWebhookEvent when signature verification fails.
var ErrInvalidWebhookSignature = errors.New("spork: invalid or expired X-Spork-Signature header")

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

// VerifyWebhookSignature verifies an X-Spork-Signature header (`t=<unix>,v1=<hex>`) in constant time.
func VerifyWebhookSignature(rawBody []byte, signatureHeader, webhookSecret string, toleranceSeconds int64, nowUnix ...int64) bool {
	if signatureHeader == "" || webhookSecret == "" || toleranceSeconds < 0 {
		return false
	}
	if toleranceSeconds == 0 {
		toleranceSeconds = 300
	}
	var ts int64
	hasTS := false
	var sigs []string
	for _, part := range strings.Split(signatureHeader, ",") {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k == "t" {
			if hasTS || !isASCIIDigits(v) {
				return false
			}
			parsed, err := strconv.ParseInt(v, 10, 64)
			if err != nil || parsed <= 0 {
				return false
			}
			ts = parsed
			hasTS = true
		} else if k == "v1" && len(v) == 64 && len(sigs) < 5 {
			if _, err := hex.DecodeString(v); err == nil {
				sigs = append(sigs, strings.ToLower(v))
			}
		}
	}
	if !hasTS || len(sigs) == 0 {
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

	mac := hmac.New(sha256.New, []byte(webhookSecret))
	mac.Write([]byte(strconv.FormatInt(ts, 10) + "."))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))
	for _, s := range sigs {
		if hmac.Equal([]byte(s), []byte(expected)) {
			return true
		}
	}
	return false
}

// ParseWebhookEvent verifies X-Spork-Signature and unmarshals the JSON WebhookEvent.
func ParseWebhookEvent(rawBody []byte, signatureHeader, webhookSecret string, toleranceSeconds int64, nowUnix ...int64) (*WebhookEvent, error) {
	if !VerifyWebhookSignature(rawBody, signatureHeader, webhookSecret, toleranceSeconds, nowUnix...) {
		return nil, ErrInvalidWebhookSignature
	}
	var evt WebhookEvent
	if err := json.Unmarshal(rawBody, &evt); err != nil {
		return nil, err
	}
	return &evt, nil
}
