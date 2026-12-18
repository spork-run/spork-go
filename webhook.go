package spork

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

// VerifyWebhookSignature verifies an X-Spork-Signature header (`t=<unix>,v1=<hex>`) in constant time.
func VerifyWebhookSignature(rawBody []byte, signatureHeader, webhookSecret string, toleranceSeconds int64, nowUnix ...int64) bool {
	if signatureHeader == "" || webhookSecret == "" {
		return false
	}
	if toleranceSeconds <= 0 {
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
			if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
				ts = parsed
				hasTS = true
			}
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
	diff := current - ts
	if diff < 0 {
		diff = -diff
	}
	if diff > toleranceSeconds {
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
