package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	spork "github.com/spork-run/spork-go"
)

const tinyPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAIAAABLbSncAAAAEUlEQVR4nGP4/8gLK2IYWhIAZDKKwbLgKiQAAAAASUVORK5CYII="

type capturedWebhook struct {
	rawBody []byte
	headers http.Header
}

func main() {
	apiKey := os.Getenv("SPORK_API_KEY")
	if apiKey == "" {
		log.Fatal("Set SPORK_API_KEY to run the live smoke test.")
	}
	ctx := context.Background()
	client, err := spork.NewClient(apiKey, spork.WithAutoIdempotencyKey(true))
	if err != nil {
		log.Fatal(err)
	}

	bal, err := client.GetBalance(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("1. GetBalance: tier=%s credits=%d\n", bal.Tier, bal.TotalAvailableCredits)

	quote, err := client.EstimateCost(ctx, spork.EstimateCostRequest{
		Tool:                  spork.Ptr(string(spork.ToolImageGenerate)),
		Model:                 spork.Ptr(string(spork.FluxModelKlein4b)),
		AspectRatio:           spork.Ptr(string(spork.AspectRatioRatio16x9)),
		TransparentBackground: spork.Ptr(true),
	})
	if err != nil || quote.Credits != 3 {
		log.Fatalf("unexpected quote: %+v %v", quote, err)
	}
	fmt.Printf("2. EstimateCost: credits=%d usd=%.4f\n", quote.Credits, quote.USD)

	tools := []spork.Tool{spork.ToolScreenshot, spork.ToolHTMLToPDF, spork.ToolURLToMarkdown}
	settled := spork.BatchSettled(ctx, tools, 3, func(ctx context.Context, t spork.Tool) (*spork.EstimateCostResponse, error) {
		return client.EstimateCost(ctx, spork.EstimateCostRequest{Tool: spork.Ptr(string(t))})
	})
	if len(settled) != 3 {
		log.Fatalf("expected 3 batch results, got %d", len(settled))
	}
	for i, r := range settled {
		if r.Err != nil || r.Value.Credits != 1 {
			log.Fatalf("batch[%d] failed: val=%+v err=%v", i, r.Value, r.Err)
		}
	}
	fmt.Println("3. BatchSettled (3 concurrent estimates): ok")

	_, err = client.GetJob(ctx, "job_ci_nonexistent_000")
	var apiErr *spork.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 404 || apiErr.IsRetryable() {
		log.Fatalf("expected non-retryable 404 APIError, got %v", err)
	}
	fmt.Println("4. GetJob 404 error decoding: ok")

	idemKey := spork.NewIdempotencyKey()
	opts := &spork.CallOptions{IdempotencyKey: idemKey}
	md1, err := client.URLToMarkdown(ctx, spork.UrlToMarkdownRequest{
		URL:             "https://example.com",
		OnlyMainContent: spork.Ptr(true),
	}, opts)
	if err != nil || !strings.Contains(strings.ToLower(md1.Markdown), "example domain") {
		log.Fatalf("unexpected markdown: %+v %v", md1, err)
	}
	md2, err := client.URLToMarkdown(ctx, spork.UrlToMarkdownRequest{
		URL:             "https://example.com",
		OnlyMainContent: spork.Ptr(true),
	}, opts)
	if err != nil || md2.JobID != md1.JobID {
		log.Fatalf("idempotency replay mismatch: md1=%s md2=%+v err=%v", md1.JobID, md2, err)
	}
	fmt.Printf("5. URLToMarkdown + live Idempotency-Key replay: job_id=%s chars=%d\n", md1.JobID, len(md1.Markdown))

	pdf, err := client.HTMLToPDFBinary(ctx, spork.HtmlToPdfRequest{
		HTML:   spork.Ptr("<h1>Spork Smoke Test</h1>"),
		Format: spork.Ptr("A4"),
		Store:  spork.Ptr(false),
	}, nil)
	if err != nil || !bytes.HasPrefix(pdf.Data, []byte("%PDF-")) {
		log.Fatalf("unexpected pdf: len=%d err=%v", len(pdf.Data), err)
	}
	fmt.Printf("6. HTMLToPDFBinary: bytes=%d job_id=%s\n", len(pdf.Data), pdf.JobID)

	tinyPNG, err := base64.StdEncoding.DecodeString(tinyPNGBase64)
	if err != nil {
		log.Fatal(err)
	}
	webp, err := client.ImageTransformFileBinary(ctx, tinyPNG, "tiny.png", "image/png", map[string]any{
		"width":  16,
		"height": 16,
		"format": spork.ImageFormatWebP,
		"store":  false,
	}, nil)
	if err != nil || len(webp.Data) < 12 || !bytes.Equal(webp.Data[:4], []byte("RIFF")) || !bytes.Equal(webp.Data[8:12], []byte("WEBP")) {
		log.Fatalf("unexpected multipart webp: len=%d err=%v", len(webp.Data), err)
	}
	fmt.Printf("7. ImageTransformFileBinary (live multipart -> WebP): bytes=%d job_id=%s\n", len(webp.Data), webp.JobID)

	webhookPublicURL := strings.TrimSpace(os.Getenv("SPORK_WEBHOOK_PUBLIC_URL"))
	webhookListenPort, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("SPORK_WEBHOOK_LISTEN_PORT")))
	webhookSecret := strings.TrimSpace(os.Getenv("SPORK_WEBHOOK_SECRET"))

	var whSrv *http.Server
	capturedCh := make(chan capturedWebhook, 1)
	if webhookPublicURL != "" && webhookListenPort > 0 {
		var once sync.Once
		mux := http.NewServeMux()
		mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		})
		mux.HandleFunc("/webhook", func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			hdrs := r.Header.Clone()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
			once.Do(func() {
				capturedCh <- capturedWebhook{rawBody: body, headers: hdrs}
			})
		})
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", webhookListenPort))
		if err != nil {
			log.Fatalf("failed to listen for webhook: %v", err)
		}
		whSrv = &http.Server{Handler: mux}
		go func() { _ = whSrv.Serve(ln) }()
		defer func() { _ = whSrv.Close() }()

		u, err := url.Parse(webhookPublicURL)
		if err != nil {
			log.Fatal(err)
		}
		u.Path = "/health"
		probeClient := &http.Client{Timeout: 3 * time.Second}
		ready := false
		for i := 0; i < 25; i++ {
			resp, err := probeClient.Get(u.String())
			if err == nil {
				b, _ := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				if resp.StatusCode == 200 && string(b) == "ok" {
					ready = true
					break
				}
			}
			time.Sleep(time.Second)
		}
		if !ready {
			log.Fatalf("Quick Tunnel did not become reachable at %s", u.String())
		}
	}

	shotReq := spork.ScreenshotWebsiteRequest{
		URL:            spork.Ptr("https://example.com"),
		ViewportPreset: spork.Ptr(string(spork.ViewportPresetDesktop)),
	}
	if whSrv != nil {
		shotReq.WebhookURL = spork.Ptr(webhookPublicURL)
	}
	shot, err := client.Screenshot(ctx, shotReq, nil)
	if err != nil || shot.URL == nil {
		log.Fatalf("unexpected screenshot: %+v %v", shot, err)
	}
	fmt.Printf("8. Screenshot: job_id=%s bytes=%d\n", shot.JobID, shot.OutputBytes)

	if whSrv != nil {
		select {
		case got := <-capturedCh:
			if got.headers.Get("X-Spork-Signature") != "" {
				log.Fatal("legacy X-Spork-Signature must not be sent")
			}
			whID := got.headers.Get(spork.HeaderWebhookID)
			whTS := got.headers.Get(spork.HeaderWebhookTimestamp)
			whSig := got.headers.Get(spork.HeaderWebhookSignature)
			if whID == "" || !regexp.MustCompile(`^\d+$`).MatchString(whTS) || !regexp.MustCompile(`^v1,[A-Za-z0-9+/]{43}=$`).MatchString(whSig) {
				log.Fatalf("unexpected Standard Webhooks headers: id=%q ts=%q sig=%q", whID, whTS, whSig)
			}
			if webhookSecret != "" {
				if !spork.VerifyWebhookSignature(got.rawBody, got.headers, webhookSecret, 300) {
					log.Fatal("VerifyWebhookSignature failed on live webhook")
				}
				// Assert through the SDK's typed parser, not just the raw JSON.
				evt, err := spork.ParseWebhookEvent(got.rawBody, got.headers, webhookSecret, 300)
				if err != nil || evt.ID != whID || evt.Event != "job.succeeded" || evt.Data == nil || evt.Data.JobID != shot.JobID || evt.JobID != shot.JobID {
					log.Fatalf("ParseWebhookEvent did not decode live webhook: evt=%+v err=%v (want job_id=%s)", evt, err, shot.JobID)
				}
			}
			var env struct {
				ID    string `json:"id"`
				Event string `json:"event"`
				Data  struct {
					JobID string `json:"job_id"`
				} `json:"data"`
			}
			if err := json.Unmarshal(got.rawBody, &env); err != nil {
				log.Fatalf("failed to decode live webhook body: %v", err)
			}
			if env.Event != "job.succeeded" || env.ID != whID || env.Data.JobID != shot.JobID {
				log.Fatalf("unexpected live webhook payload: %+v (want job_id=%s id=%s)", env, shot.JobID, whID)
			}
			fmt.Printf("8b. live Standard Webhooks delivery verified: webhook_id=%s job_id=%s hmac_checked=%v\n", whID, env.Data.JobID, webhookSecret != "")
		case <-time.After(15 * time.Second):
			log.Fatal("timed out waiting for live webhook POST")
		}
	}

	purged, err := client.DeleteJob(ctx, shot.JobID)
	if err != nil || !purged.Purged {
		log.Fatalf("unexpected purge: %+v %v", purged, err)
	}
	fmt.Printf("9. DeleteJob: purged=%v r2_deleted=%v\n", purged.Purged, purged.R2Deleted)

	cutout, err := client.RemoveBackgroundBinary(ctx, spork.RemoveBackgroundRequest{
		ImageURL: spork.Ptr("https://spork.run/samples/lamp.jpg"),
		Store:    spork.Ptr(false),
	}, nil)
	if err != nil || !bytes.HasPrefix(cutout.Data, []byte{0x89, 'P', 'N', 'G'}) {
		log.Fatalf("unexpected cutout: len=%d err=%v", len(cutout.Data), err)
	}
	fmt.Printf("10. RemoveBackgroundBinary: bytes=%d job_id=%s\n", len(cutout.Data), cutout.JobID)

	srt, err := client.TranscribeRaw(ctx, spork.TranscribeAudioRequest{
		AudioURL:       spork.Ptr("https://spork.run/samples/jfk-moon.mp3"),
		ResponseFormat: spork.Ptr(string(spork.TranscribeFormatSRT)),
	}, nil)
	if err != nil || !strings.Contains(srt.Text, "-->") {
		log.Fatalf("unexpected srt: len=%d err=%v", len(srt.Text), err)
	}
	fmt.Printf("11. TranscribeRaw (SRT): chars=%d job_id=%s\n", len(srt.Text), srt.JobID)

	extracted, err := client.URLToJSON(ctx, spork.UrlToJsonRequest{
		URL: "https://example.com",
		Schema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"title": map[string]any{"type": "string"}},
			"required":   []string{"title"},
		},
	}, nil)
	if err != nil || extracted.Data == nil {
		log.Fatalf("unexpected extract: %+v %v", extracted, err)
	}
	fmt.Printf("12. URLToJSON: job_id=%s data=%v\n", extracted.JobID, extracted.Data)

	if bal.Tier != "free" {
		gen, err := client.GenerateImageBinary(ctx, spork.GenerateImageRequest{
			Prompt:      "minimalist yellow spork icon on white background",
			Model:       spork.Ptr(string(spork.FluxModelKlein4b)),
			AspectRatio: spork.Ptr(string(spork.AspectRatioRatio1x1)),
			Store:       spork.Ptr(false),
		}, nil)
		if err != nil || len(gen.Data) < 500 {
			log.Fatalf("unexpected flux image: len=%d err=%v", len(gen.Data), err)
		}
		fmt.Printf("13. GenerateImageBinary (FLUX.2): bytes=%d job_id=%s\n", len(gen.Data), gen.JobID)
	} else {
		fmt.Println("13. GenerateImageBinary (FLUX.2): skipped on tier=free")
	}

	fmt.Println("ALL LIVE SMOKE CHECKS PASSED")
}
