package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	spork "github.com/spork-run/spork-go"
)

const tinyPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAIAAABLbSncAAAAEUlEQVR4nGP4/8gLK2IYWhIAZDKKwbLgKiQAAAAASUVORK5CYII="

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

	shot, err := client.Screenshot(ctx, spork.ScreenshotWebsiteRequest{
		URL:            spork.Ptr("https://example.com"),
		ViewportPreset: spork.Ptr(string(spork.ViewportPresetDesktop)),
	}, nil)
	if err != nil || shot.URL == nil {
		log.Fatalf("unexpected screenshot: %+v %v", shot, err)
	}
	fmt.Printf("8. Screenshot: job_id=%s bytes=%d\n", shot.JobID, shot.OutputBytes)

	purged, err := client.DeleteJob(ctx, shot.JobID)
	if err != nil || !purged.Purged {
		log.Fatalf("unexpected purge: %+v %v", purged, err)
	}
	fmt.Printf("9. DeleteJob: purged=%v r2_deleted=%v\n", purged.Purged, purged.R2Deleted)
	fmt.Println("ALL LIVE SMOKE CHECKS PASSED")
}
