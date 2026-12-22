package spork

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func signWebhookKey(key []byte, id string, ts int64, body []byte) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(fmt.Sprintf("%s.%d.", id, ts)))
	mac.Write(body)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func mkWebhookHeaders(id, ts, sig string) http.Header {
	h := http.Header{}
	h.Set(HeaderWebhookID, id)
	h.Set(HeaderWebhookTimestamp, ts)
	h.Set(HeaderWebhookSignature, sig)
	return h
}

func TestScreenshotHeadersAndIdempotency(t *testing.T) {
	var gotAuth, gotSDK, gotIdem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotSDK = r.Header.Get("X-Spork-SDK")
		gotIdem = r.Header.Get("Idempotency-Key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"job_id":"job_1","status":"succeeded","credits_used":1,"url":"https://cdn.spork.run/1.png"}`))
	}))
	defer srv.Close()

	c, err := NewClient("spork_live_abc", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Screenshot(context.Background(), ScreenshotWebsiteRequest{
		URL:            Ptr("https://example.com"),
		ViewportPreset: Ptr(string(ViewportPresetDesktop)),
	}, &CallOptions{IdempotencyKey: "idem-0001"})
	if err != nil {
		t.Fatal(err)
	}
	if res.JobID != "job_1" || res.CreditsUsed != 1 || res.URL == nil || *res.URL != "https://cdn.spork.run/1.png" {
		t.Fatalf("unexpected response: %+v", res)
	}
	if gotAuth != "Bearer spork_live_abc" || gotIdem != "idem-0001" || !strings.HasPrefix(gotSDK, "spork-go/") {
		t.Fatalf("unexpected headers: auth=%q idem=%q sdk=%q", gotAuth, gotIdem, gotSDK)
	}
}

func TestEnvFallbackAPIKey(t *testing.T) {
	t.Setenv("SPORK_API_KEY", "spork_live_env_test")
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"account_id":"acct_1","tier":"free","balance_credits":100,"monthly_credits":0,"total_available_credits":100,"reserved_credits":0,"usd_value":0.5,"scopes":["*"]}`))
	}))
	defer srv.Close()

	c, err := NewClient("", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatal(err)
	}
	bal, err := c.GetBalance(context.Background())
	if err != nil || bal.BalanceCredits != 100 || gotAuth != "Bearer spork_live_env_test" {
		t.Fatalf("env fallback failed: bal=%+v auth=%q err=%v", bal, gotAuth, err)
	}
}

func TestRetries429WithIdenticalIdempotencyKey(t *testing.T) {
	var mu sync.Mutex
	var keys []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		n := len(keys)
		mu.Unlock()
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(429)
			_, _ = w.Write([]byte(`{"error":"concurrency_limit_exceeded","message":"Busy"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"job_id":"job_2","status":"succeeded","markdown":"# Hi","credits_used":1}`))
	}))
	defer srv.Close()

	c, _ := NewClient("spork_live_abc", WithBaseURL(srv.URL), WithAutoIdempotencyKey(true), WithHTTPClient(srv.Client()))
	out, err := c.URLToMarkdown(context.Background(), UrlToMarkdownRequest{URL: "https://example.com"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[0] == "" || keys[0] != keys[1] || out.Markdown != "# Hi" {
		t.Fatalf("expected 2 calls with identical key, got keys=%v out=%+v", keys, out)
	}
}

func TestBailsOutOnLongRetryAfterAndNoRetryWithoutKey(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(429)
		_, _ = w.Write([]byte(`{"error":"rate_limited","message":"Too many requests"}`))
	}))
	defer srv.Close()

	c, _ := NewClient("spork_live_abc", WithBaseURL(srv.URL), WithAutoIdempotencyKey(true), WithHTTPClient(srv.Client()))
	_, err := c.Screenshot(context.Background(), ScreenshotWebsiteRequest{URL: Ptr("https://example.com")}, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || !apiErr.IsRateLimited() || !apiErr.IsRetryable() || apiErr.IsInsufficientCredits() {
		t.Fatalf("expected 429 APIError helpers, got %v", err)
	}
	if apiErr.RetryAfterSeconds == nil || *apiErr.RetryAfterSeconds != 60 || calls.Load() != 1 {
		t.Fatalf("expected single call with RetryAfter=60, got calls=%d err=%+v", calls.Load(), apiErr)
	}

	calls.Store(0)
	srv503 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(503)
		_, _ = w.Write([]byte(`{"error":"service_unavailable","message":"Busy"}`))
	}))
	defer srv503.Close()

	c2, _ := NewClient("spork_live_abc", WithBaseURL(srv503.URL), WithMaxRetries(2), WithHTTPClient(srv503.Client()))
	_, err = c2.Screenshot(context.Background(), ScreenshotWebsiteRequest{URL: Ptr("https://example.com")}, nil)
	if !errors.As(err, &apiErr) || apiErr.Status != 503 || !apiErr.IsRetryable() || calls.Load() != 1 {
		t.Fatalf("non-idempotent POST must not retry on 503, got calls=%d err=%v", calls.Load(), err)
	}
}

func TestHTML502ErrorPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(502)
		_, _ = w.Write([]byte("<html><body>502 Bad Gateway</body></html>"))
	}))
	defer srv.Close()

	c, _ := NewClient("spork_live_abc", WithBaseURL(srv.URL), WithMaxRetries(0), WithHTTPClient(srv.Client()))
	_, err := c.GetBalance(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 502 || apiErr.Code != "http_502" || !apiErr.IsRetryable() {
		t.Fatalf("expected 502 fallback error, got %v", err)
	}
}

func TestMultipartFileUploads(t *testing.T) {
	var seenField, seenFilename, seenMode, seenFormat string
	var seenBytes []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
			w.WriteHeader(400)
			return
		}
		seenMode = r.FormValue("response")
		if v := r.FormValue("format"); v != "" {
			seenFormat = v
		} else {
			seenFormat = r.FormValue("response_format")
		}
		for _, field := range []string{"image_file", "file"} {
			f, fh, err := r.FormFile(field)
			if err == nil {
				seenField = field
				seenFilename = fh.Filename
				seenBytes, _ = io.ReadAll(f)
				_ = f.Close()
				break
			}
		}
		if r.URL.Path == "/v1/bg-remove" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"job_id":"job_bg","status":"succeeded","credits_used":1,"url":"https://cdn.spork.run/cut.png"}`))
			return
		}
		if r.URL.Path == "/v1/image" {
			w.Header().Set("Content-Type", "image/webp")
			w.Header().Set("X-Job-Id", "job_img")
			w.Header().Set("X-Credits-Charged", "1")
			_, _ = w.Write([]byte("WEBP"))
			return
		}
		w.Header().Set("Content-Type", "text/vtt")
		w.Header().Set("X-Job-Id", "job_vtt")
		w.Header().Set("X-Credits-Charged", "1")
		_, _ = w.Write([]byte("WEBVTT\n\n00:00.000 --> 00:01.000\nHello\n"))
	}))
	defer srv.Close()

	c, _ := NewClient("spork_live_abc", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()))

	bg, err := c.RemoveBackgroundFile(context.Background(), []byte("PNGDATA"), "photo.png", "image/png", map[string]any{"crop": true, "format": ImageFormatPNG}, nil)
	if err != nil || bg.JobID != "job_bg" || seenField != "image_file" || seenFilename != "photo.png" || string(seenBytes) != "PNGDATA" || seenMode != "json" || seenFormat != "png" {
		t.Fatalf("bg-remove multipart failed: bg=%+v field=%q file=%q mode=%q fmt=%q err=%v", bg, seenField, seenFilename, seenMode, seenFormat, err)
	}

	imgBin, err := c.ImageTransformFileBinary(context.Background(), []byte("JPGDATA"), "hero.jpg", "image/jpeg", map[string]any{"width": 600}, nil)
	if err != nil || string(imgBin.Data) != "WEBP" || seenField != "image_file" || seenMode != "binary" {
		t.Fatalf("image binary multipart failed: bin=%+v field=%q mode=%q err=%v", imgBin, seenField, seenMode, err)
	}

	raw, err := c.TranscribeFileRaw(context.Background(), []byte("MP3DATA"), "clip.mp3", "audio/mpeg", map[string]any{"response_format": TranscribeFormatVTT}, nil)
	if err != nil || !strings.HasPrefix(raw.Text, "WEBVTT") || seenField != "file" || seenMode != "raw" || seenFormat != "vtt" || raw.JobID != "job_vtt" {
		t.Fatalf("transcribe raw multipart failed: raw=%+v field=%q mode=%q fmt=%q err=%v", raw, seenField, seenMode, seenFormat, err)
	}
}

func TestBinaryDeleteAndTranscribeRaw(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/pdf":
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("X-Job-Id", "job_pdf")
			w.Header().Set("X-Credits-Charged", "1")
			_, _ = w.Write([]byte("%PDF-1.4"))
		case r.URL.Path == "/v1/transcribe":
			w.Header().Set("Content-Type", "application/x-subrip")
			w.Header().Set("X-Job-Id", "job_srt")
			w.Header().Set("X-Credits-Charged", "2")
			_, _ = w.Write([]byte("1\n00:00:00,000 --> 00:00:02,000\nHi\n"))
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/jobs/job_pdf":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"purged":true,"job_id":"job_pdf","r2_deleted":true}`))
		default:
			w.WriteHeader(402)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "insufficient_credits", "message": "Top up"})
		}
	}))
	defer srv.Close()

	c, _ := NewClient("spork_live_abc", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()))
	bin, err := c.HTMLToPDFBinary(context.Background(), HtmlToPdfRequest{HTML: Ptr("<h1>Hi</h1>"), Store: Ptr(false)}, nil)
	if err != nil || string(bin.Data) != "%PDF-1.4" || bin.JobID != "job_pdf" || bin.CreditsCharged != 1 {
		t.Fatalf("unexpected binary result: %+v %v", bin, err)
	}

	raw, err := c.TranscribeRaw(context.Background(), TranscribeAudioRequest{AudioURL: Ptr("https://example.com/a.mp3"), ResponseFormat: Ptr("srt")}, nil)
	if err != nil || !strings.Contains(raw.Text, "00:00:00,000") || raw.CreditsCharged != 2 {
		t.Fatalf("unexpected raw transcription: %+v %v", raw, err)
	}

	purged, err := c.DeleteJob(context.Background(), "job_pdf")
	if err != nil || !purged.Purged || purged.JobID != "job_pdf" {
		t.Fatalf("unexpected delete response: %+v %v", purged, err)
	}

	_, err = c.Screenshot(context.Background(), ScreenshotWebsiteRequest{URL: Ptr("https://example.com")}, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || !apiErr.IsInsufficientCredits() || apiErr.IsRetryable() {
		t.Fatalf("expected 402 APIError, got %v", err)
	}
}

func TestBatchConcurrencyOrderAndError(t *testing.T) {
	items := []int{1, 2, 3, 4, 5, 6}
	var inFlight, maxSeen atomic.Int32
	out, err := Batch(context.Background(), items, 2, func(ctx context.Context, n int) (int, error) {
		cur := inFlight.Add(1)
		for {
			prev := maxSeen.Load()
			if cur <= prev || maxSeen.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(time.Duration(7-n) * 4 * time.Millisecond)
		inFlight.Add(-1)
		return n * 10, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if maxSeen.Load() > 2 {
		t.Fatalf("batch exceeded concurrency limit 2: maxSeen=%d", maxSeen.Load())
	}
	for i, v := range out {
		if v != items[i]*10 {
			t.Fatalf("order mismatch at %d: %d", i, v)
		}
	}

	_, err = Batch(context.Background(), []int{1, 2, 3}, 2, func(ctx context.Context, n int) (int, error) {
		if n == 2 {
			return 0, errors.New("boom")
		}
		return n, nil
	})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected batch error propagation, got %v", err)
	}

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = Batch(canceledCtx, []int{1, 2, 3}, 2, func(ctx context.Context, n int) (int, error) {
		return n, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on pre-canceled Batch, got %v", err)
	}

	settled := BatchSettled(context.Background(), []int{1, 2, 3}, 2, func(ctx context.Context, n int) (int, error) {
		if n == 2 {
			return 0, errors.New("item2_err")
		}
		return n * 10, nil
	})
	if settled[0].Err != nil || settled[0].Value != 10 || settled[1].Err == nil || settled[2].Err != nil || settled[2].Value != 30 {
		t.Fatalf("unexpected BatchSettled results: %+v", settled)
	}
}

func TestVerifyWebhookSignatureRotatedUTF8AndFuzz(t *testing.T) {
	rawKey := []byte("0123456789abcdef0123456789abcdef")
	secret := "whsec_" + base64.StdEncoding.EncodeToString(rawKey)
	id := "dlv_0123456789abcdef01234567"
	body := []byte(`{"event":"job.succeeded","job_id":"job_1","title":"Café 日本語 🚀"}`)
	ts := int64(1760000000)
	tsStr := "1760000000"
	sig := signWebhookKey(rawKey, id, ts, body)
	oldSig := base64.StdEncoding.EncodeToString([]byte("fedcba9876543210fedcba9876543210"))

	if !VerifyWebhookSignature(body, mkWebhookHeaders(id, tsStr, "v1,"+sig), secret, 300, ts+300) {
		t.Fatal("expected exact +300s boundary to pass")
	}
	if !VerifyWebhookSignature(body, mkWebhookHeaders(id, tsStr, "v1,"+sig), secret, 300, ts-300) {
		t.Fatal("expected exact -300s boundary to pass")
	}
	if !VerifyWebhookSignature(body, mkWebhookHeaders(id, tsStr, "v1,"+oldSig+" v1,"+sig), secret, 300, ts+5) {
		t.Fatal("expected rotated multi-v1 header to verify")
	}
	legacySecret := "whsec_spork_legacy_secret"
	legacySig := signWebhookKey([]byte(legacySecret), id, ts, body)
	if !VerifyWebhookSignature(body, mkWebhookHeaders(id, tsStr, "v1,"+legacySig), legacySecret, 300, ts) {
		t.Fatal("expected legacy whsec_spork_* UTF-8 secret to verify")
	}
	tooMany := strings.Repeat("v1,"+oldSig+" ", 5) + "v1," + sig
	if VerifyWebhookSignature(body, mkWebhookHeaders(id, tsStr, tooMany), secret, 300, ts+5) {
		t.Fatal("expected >5 signatures to be rejected")
	}
	if VerifyWebhookSignature(append(append([]byte{}, body...), ' '), mkWebhookHeaders(id, tsStr, "v1,"+sig), secret, 300, ts+5) {
		t.Fatal("expected tampered body to fail")
	}
	if VerifyWebhookSignature(body, mkWebhookHeaders(id, tsStr, "v1,"+sig), secret, 300, ts+301) {
		t.Fatal("expected +301s expired signature to fail")
	}
	if VerifyWebhookSignature(body, mkWebhookHeaders(id, tsStr, "v1,"+sig), secret, 300, ts-301) {
		t.Fatal("expected -301s future signature to fail")
	}

	fuzz := []string{"", "v1,", "v1,zz", "v2," + sig}
	for i := 0; i < 200; i++ {
		fuzz = append(fuzz, "v1,"+strings.Repeat("A", i%60))
	}
	for _, h := range fuzz {
		if VerifyWebhookSignature(body, mkWebhookHeaders(id, tsStr, h), secret, 300, ts+5) {
			t.Fatalf("fuzz header unexpectedly passed: %q", h)
		}
	}
}

func TestRefuses302RedirectAndEscapesJobID(t *testing.T) {
	var trapHits atomic.Int32
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		trapHits.Add(1)
		w.WriteHeader(200)
	}))
	defer trap.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/balance" {
			w.Header().Set("Location", trap.URL+"/steal")
			w.WriteHeader(302)
			return
		}
		if r.URL.Path == "/v1/billing/packs" {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(200)
			_, _ = w.Write([]byte("<html>not json</html>"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"job_id":"` + r.URL.RawPath + `","tool":"screenshot","status":"succeeded","credits_used":1}`))
	}))
	defer srv.Close()

	// Do NOT pass srv.Client() so Client uses its own default no-redirect http.Client
	c, err := NewClient("spork_live_secret", WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.GetBalance(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 302 {
		t.Fatalf("expected 302 APIError, got %v", err)
	}
	if trapHits.Load() != 0 {
		t.Fatalf("expected 0 trap hits, leaked redirect %d times", trapHits.Load())
	}

	_, err = c.GetBillingPacks(context.Background())
	if !errors.As(err, &apiErr) || apiErr.Code != "invalid_response" {
		t.Fatalf("expected invalid_response on non-JSON 200, got %v", err)
	}

	job, err := c.GetJob(context.Background(), "job/../../admin")
	if err != nil || !strings.Contains(job.JobID, "job%2F..%2F..%2Fadmin") {
		t.Fatalf("expected escaped job_id, got job=%+v err=%v", job, err)
	}

	rawKey := []byte("0123456789abcdef0123456789abcdef")
	secret := "whsec_" + base64.StdEncoding.EncodeToString(rawKey)
	id := "dlv_evt_99"
	ts := int64(1760000000)
	payload := []byte(`{"id":"dlv_evt_99","event":"job.succeeded","timestamp":"2025-10-09T08:53:20.000Z","data":{"job_id":"job_99","status":"succeeded","url":"https://cdn.sporkrun.com/r/job_99.png","credits_used":2,"latency_ms":812}}`)
	sig := signWebhookKey(rawKey, id, ts, payload)
	evt, err := ParseWebhookEvent(payload, mkWebhookHeaders(id, "1760000000", "v1,"+sig), secret, 300, ts)
	if err != nil || evt.JobID != "job_99" || evt.Event != "job.succeeded" || evt.ID != "dlv_evt_99" {
		t.Fatalf("ParseWebhookEvent failed: evt=%+v err=%v", evt, err)
	}
	if evt.Data == nil || evt.Data.JobID != "job_99" || evt.Data.LatencyMs != 812 || evt.CreditsUsed != 2 || evt.URL == nil || *evt.URL != "https://cdn.sporkrun.com/r/job_99.png" || !strings.Contains(string(evt.Data.Raw), "latency_ms") {
		t.Fatalf("ParseWebhookEvent did not decode nested data: evt=%+v data=%+v", evt, evt.Data)
	}
	if _, err := ParseWebhookEvent(payload, mkWebhookHeaders(id, "1760000000", "invalid"), secret, 300, ts); !errors.Is(err, ErrInvalidWebhookSignature) {
		t.Fatalf("expected ErrInvalidWebhookSignature, got %v", err)
	}
}

func TestEphyraParity503RetryAfterStrictWebhookAndCRLF(t *testing.T) {
	if _, err := NewClient("spork_live_abc\r\nX-Evil: 1"); err == nil {
		t.Fatal("expected CRLF apiKey to be rejected")
	}
	if _, err := NewClient("spork_live_abc\x00null"); err == nil {
		t.Fatal("expected NUL apiKey to be rejected")
	}
	if _, err := NewClient("spork_live_abc", WithBaseURL("https://api.spork.run\r\n")); err == nil {
		t.Fatal("expected CRLF baseURL to be rejected")
	}

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "86400")
		w.WriteHeader(503)
		_, _ = w.Write([]byte(`{"error":"service_maintenance","message":"maintenance"}`))
	}))
	defer srv.Close()

	c, err := NewClient("spork_live_abc", WithBaseURL(srv.URL), WithMaxRetries(2))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = c.GetBalance(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 503 {
		t.Fatalf("expected 503 APIError, got %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 attempt on 503 with Retry-After=86400, got %d", calls.Load())
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("503 Retry-After=86400 slept unexpectedly: %v", time.Since(start))
	}

	rawKey := []byte("0123456789abcdef0123456789abcdef")
	secret := "whsec_" + base64.StdEncoding.EncodeToString(rawKey)
	id := "dlv_strict_1"
	ts := int64(1760000000)
	body := []byte(`{"event":"job.succeeded"}`)
	sig := signWebhookKey(rawKey, id, ts, body)
	for _, h := range []http.Header{
		mkWebhookHeaders("", fmt.Sprintf("%d", ts), "v1,"+sig),
		mkWebhookHeaders(id, fmt.Sprintf("+%d", ts), "v1,"+sig),
		mkWebhookHeaders(id, "bad", "v1,"+sig),
		mkWebhookHeaders(id, "0", "v1,"+sig),
	} {
		if VerifyWebhookSignature(body, h, secret, 300, ts) {
			t.Fatalf("expected malformed webhook header to fail: %+v", h)
		}
	}
	if VerifyWebhookSignature(body, mkWebhookHeaders(id, fmt.Sprintf("%d", ts), "v1,"+sig), secret, -1, ts) {
		t.Fatal("expected negative tolerance to fail")
	}
	// v0.2.0 hardening: unsafe webhook-id, >4096 signature header, and signed JSON null/array rejection
	if VerifyWebhookSignature(body, mkWebhookHeaders("dlv_bad id", fmt.Sprintf("%d", ts), "v1,"+sig), secret, 300, ts) {
		t.Fatal("expected whitespace webhook-id to fail")
	}
	if VerifyWebhookSignature(body, mkWebhookHeaders(id, fmt.Sprintf("%d", ts), "v1,"+sig+" "+strings.Repeat("x", 4100)), secret, 300, ts) {
		t.Fatal("expected oversized webhook-signature header to fail")
	}
	nullBody := []byte("null")
	nullSig := signWebhookKey(rawKey, id, ts, nullBody)
	if _, err := ParseWebhookEvent(nullBody, mkWebhookHeaders(id, fmt.Sprintf("%d", ts), "v1,"+nullSig), secret, 300, ts); err == nil {
		t.Fatal("expected ParseWebhookEvent to reject signed JSON null")
	}
}

func TestTranscribeRawAcceptAndResultHeaders(t *testing.T) {
	var mu sync.Mutex
	var accepts, formats []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		accepts = append(accepts, r.Header.Get("Accept"))
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			_ = r.ParseMultipartForm(1 << 20)
			formats = append(formats, r.FormValue("response_format"))
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Job-Id", "job_txt")
		w.Header().Set("X-Credits-Charged", "1")
		w.Header().Set("X-Credits-Remaining", "998")
		w.Header().Set("X-Result-Url", "https://cdn.spork.run/r/job_txt.txt")
		w.Header().Set("X-Request-Id", "req_123")
		w.Header().Set("Idempotent-Replayed", "true")
		w.Header().Set("X-Partial-Load", "true")
		_, _ = w.Write([]byte("Hello"))
	}))
	defer srv.Close()

	c, _ := NewClient("spork_live_abc", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()))
	ctx := context.Background()
	raw, err := c.TranscribeRaw(ctx, TranscribeAudioRequest{AudioURL: Ptr("https://example.com/a.mp3")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if raw.CreditsRemaining != 998 || !raw.IdempotentReplay || raw.RequestID != "req_123" || raw.ResultURL != "https://cdn.spork.run/r/job_txt.txt" {
		t.Fatalf("raw text headers not decoded: %+v", raw)
	}
	if _, err := c.TranscribeRaw(ctx, TranscribeAudioRequest{AudioURL: Ptr("https://example.com/a.mp3"), ResponseFormat: Ptr(string(TranscribeFormatVTT))}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.TranscribeFileRaw(ctx, []byte("MP3"), "a.mp3", "audio/mpeg", map[string]any{"response_format": Ptr("srt")}, nil); err != nil {
		t.Fatal(err)
	}
	// Without response_format the API picks VTT when Accept lists text/vtt, so plain text must ask only for text/plain.
	want := []string{"text/plain", "text/vtt", "application/x-subrip"}
	if len(accepts) != 3 || accepts[0] != want[0] || accepts[1] != want[1] || accepts[2] != want[2] {
		t.Fatalf("unexpected Accept headers: %q", accepts)
	}
	if len(formats) != 1 || formats[0] != "srt" {
		t.Fatalf("*string multipart field must be sent unquoted, got %q", formats)
	}

	bin, err := c.ScreenshotBinary(ctx, ScreenshotWebsiteRequest{URL: Ptr("https://example.com")}, nil)
	if err != nil || bin.CreditsRemaining != 998 || !bin.IdempotentReplay || !bin.PartialLoad || bin.RequestID != "req_123" {
		t.Fatalf("binary headers not decoded: %+v err=%v", bin, err)
	}
}

func TestMultipartPointerFieldsAndExtraFiles(t *testing.T) {
	type seen struct {
		values map[string]string
		files  map[string]string
	}
	var mu sync.Mutex
	var got []seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
		}
		s := seen{values: map[string]string{}, files: map[string]string{}}
		for k, v := range r.MultipartForm.Value {
			s.values[k] = v[0]
		}
		for k, fhs := range r.MultipartForm.File {
			f, _ := fhs[0].Open()
			b, _ := io.ReadAll(f)
			_ = f.Close()
			s.files[k] = fhs[0].Filename + ":" + fhs[0].Header.Get("Content-Type") + ":" + string(b)
		}
		mu.Lock()
		got = append(got, s)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"job_id":"job_mp","status":"succeeded","credits_used":1}`))
	}))
	defer srv.Close()

	c, _ := NewClient("spork_live_abc", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()))
	_, err := c.RemoveBackgroundFile(context.Background(), []byte("PNG"), "a.png", "image/png", map[string]any{
		"format":        Ptr("webp"),
		"width":         Ptr(int64(300)),
		"crop":          Ptr(true),
		"bg_color":      (*string)(nil),
		"bg_image_file": MultipartFile{Data: []byte("BG"), Filename: "bg.jpg", ContentType: "image/jpeg"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.ImageTransformFile(context.Background(), []byte("JPG"), "b.jpg", "image/jpeg", map[string]any{
		"watermark_file": &MultipartFile{Data: []byte("WM"), Filename: "logo.png"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	bg := got[0]
	if bg.values["format"] != "webp" || bg.values["width"] != "300" || bg.values["crop"] != "true" {
		t.Fatalf("pointer fields not dereferenced: %+v", bg.values)
	}
	if _, ok := bg.values["bg_color"]; ok {
		t.Fatalf("nil pointer field must be omitted: %+v", bg.values)
	}
	if bg.files["image_file"] != "a.png:image/png:PNG" || bg.files["bg_image_file"] != "bg.jpg:image/jpeg:BG" {
		t.Fatalf("unexpected bg-remove files: %+v", bg.files)
	}
	if got[1].files["watermark_file"] != "logo.png:application/octet-stream:WM" {
		t.Fatalf("unexpected watermark file: %+v", got[1].files)
	}
}

func TestJobInProgress409RetriedWithSameKey(t *testing.T) {
	var mu sync.Mutex
	var keys []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		n := len(keys)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if n == 1 || r.Header.Get("Idempotency-Key") == "" {
			w.WriteHeader(409)
			_, _ = w.Write([]byte(`{"error":"job_in_progress","message":"A job with this Idempotency-Key is currently running.","job_id":"job_run"}`))
			return
		}
		_, _ = w.Write([]byte(`{"job_id":"job_run","status":"succeeded","idempotent_replay":true,"credits_used":1}`))
	}))
	defer srv.Close()

	c, _ := NewClient("spork_live_abc", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()))
	res, err := c.Screenshot(context.Background(), ScreenshotWebsiteRequest{URL: Ptr("https://example.com")}, &CallOptions{IdempotencyKey: "idem-409-key"})
	if err != nil || !res.IdempotentReplay || len(keys) != 2 || keys[0] != keys[1] {
		t.Fatalf("expected 409 job_in_progress retry with same key: res=%+v keys=%v err=%v", res, keys, err)
	}

	mu.Lock()
	keys = nil
	mu.Unlock()
	_, err = c.Screenshot(context.Background(), ScreenshotWebsiteRequest{URL: Ptr("https://example.com")}, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 409 || !apiErr.IsRetryable() || apiErr.JobID != "job_run" || len(keys) != 1 {
		t.Fatalf("expected single unretried 409 with JobID, got calls=%d err=%v", len(keys), err)
	}
}

func TestRejectsInvalidIdempotencyKeyAndJobIDWithoutRequest(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(500)
	}))
	defer srv.Close()

	c, _ := NewClient("spork_live_abc", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()))
	ctx := context.Background()
	for _, key := range []string{"short", strings.Repeat("k", 129), "idem-key\r\nX-Evil: 1"} {
		if _, err := c.Screenshot(ctx, ScreenshotWebsiteRequest{URL: Ptr("https://example.com")}, &CallOptions{IdempotencyKey: key}); err == nil {
			t.Fatalf("expected invalid idempotency key %q to be rejected", key)
		}
	}
	if _, err := c.GetJob(ctx, ""); err == nil {
		t.Fatal("expected empty jobID to be rejected")
	}
	if _, err := c.DeleteJob(ctx, ".."); err == nil {
		t.Fatal("expected dot-segment jobID to be rejected")
	}
	if _, err := c.DownloadJob(ctx, " "); err == nil {
		t.Fatal("expected blank jobID to be rejected")
	}
	if calls.Load() != 0 {
		t.Fatalf("expected no HTTP requests, got %d", calls.Load())
	}
}

func TestGenerateImageKeepsInt64SeedExact(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"job_id":"job_gen","status":"succeeded","credits_used":2,"model":"klein-4b"}`))
	}))
	defer srv.Close()

	c, _ := NewClient("spork_live_abc", WithBaseURL(srv.URL), WithHTTPClient(srv.Client()))
	if _, err := c.GenerateImage(context.Background(), GenerateImageRequest{Prompt: "a fork", Seed: Ptr(int64(9007199254740993))}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, `"seed":9007199254740993`) || !strings.Contains(body, `"response":"json"`) {
		t.Fatalf("seed lost precision or response mode missing: %s", body)
	}
}
