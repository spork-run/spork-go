package spork

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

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
	}, &CallOptions{IdempotencyKey: "idem-1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.JobID != "job_1" || res.CreditsUsed != 1 || res.URL == nil || *res.URL != "https://cdn.spork.run/1.png" {
		t.Fatalf("unexpected response: %+v", res)
	}
	if gotAuth != "Bearer spork_live_abc" || gotIdem != "idem-1" || !strings.HasPrefix(gotSDK, "spork-go/") {
		t.Fatalf("unexpected headers: auth=%q idem=%q sdk=%q", gotAuth, gotIdem, gotSDK)
	}
}

func TestRetries429WithAutoIdempotency(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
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
	if calls.Load() != 2 || out.Markdown != "# Hi" {
		t.Fatalf("expected 2 calls and markdown, got calls=%d out=%+v", calls.Load(), out)
	}
}

func TestBinaryDeleteAndAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/pdf":
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("X-Job-Id", "job_pdf")
			w.Header().Set("X-Credits-Charged", "1")
			_, _ = w.Write([]byte("%PDF-1.4"))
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
	if err != nil {
		t.Fatal(err)
	}
	if string(bin.Data) != "%PDF-1.4" || bin.JobID != "job_pdf" || bin.CreditsCharged != 1 {
		t.Fatalf("unexpected binary result: %+v", bin)
	}

	purged, err := c.DeleteJob(context.Background(), "job_pdf")
	if err != nil || !purged.Purged || purged.JobID != "job_pdf" {
		t.Fatalf("unexpected delete response: %+v %v", purged, err)
	}

	_, err = c.Screenshot(context.Background(), ScreenshotWebsiteRequest{URL: Ptr("https://example.com")}, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 402 || apiErr.Code != "insufficient_credits" {
		t.Fatalf("expected 402 APIError, got %v", err)
	}
}

func TestBatchConcurrencyAndOrder(t *testing.T) {
	items := []int{1, 2, 3, 4, 5, 6}
	out, err := Batch(context.Background(), items, 2, func(ctx context.Context, n int) (int, error) {
		return n * 10, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range out {
		if v != items[i]*10 {
			t.Fatalf("order mismatch at %d: %d", i, v)
		}
	}
}

func TestVerifyWebhookSignature(t *testing.T) {
	secret := "whsec_test_123"
	body := []byte(`{"event":"job.succeeded","job_id":"job_1"}`)
	ts := int64(1760000000)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("1760000000."))
	mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))

	if !VerifyWebhookSignature(body, "t=1760000000,v1="+sig, secret, 300, ts+5) {
		t.Fatal("expected valid signature")
	}
	if VerifyWebhookSignature(append(body, ' '), "t=1760000000,v1="+sig, secret, 300, ts+5) {
		t.Fatal("expected tampered body to fail")
	}
	if VerifyWebhookSignature(body, "t=1760000000,v1="+sig, secret, 300, ts+500) {
		t.Fatal("expected expired signature to fail")
	}
}
