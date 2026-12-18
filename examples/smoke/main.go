package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	spork "github.com/spork-run/spork-go"
)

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

	md, err := client.URLToMarkdown(ctx, spork.UrlToMarkdownRequest{
		URL:             "https://example.com",
		OnlyMainContent: spork.Ptr(true),
	}, nil)
	if err != nil || !strings.Contains(strings.ToLower(md.Markdown), "example domain") {
		log.Fatalf("unexpected markdown: %+v %v", md, err)
	}
	fmt.Printf("3. URLToMarkdown: job_id=%s chars=%d\n", md.JobID, len(md.Markdown))

	pdf, err := client.HTMLToPDFBinary(ctx, spork.HtmlToPdfRequest{
		HTML:   spork.Ptr("<h1>Spork Smoke Test</h1>"),
		Format: spork.Ptr("A4"),
		Store:  spork.Ptr(false),
	}, nil)
	if err != nil || !bytes.HasPrefix(pdf.Data, []byte("%PDF-")) {
		log.Fatalf("unexpected pdf: len=%d err=%v", len(pdf.Data), err)
	}
	fmt.Printf("4. HTMLToPDFBinary: bytes=%d job_id=%s\n", len(pdf.Data), pdf.JobID)

	shot, err := client.Screenshot(ctx, spork.ScreenshotWebsiteRequest{
		URL:            spork.Ptr("https://example.com"),
		ViewportPreset: spork.Ptr(string(spork.ViewportPresetDesktop)),
	}, nil)
	if err != nil || shot.URL == nil {
		log.Fatalf("unexpected screenshot: %+v %v", shot, err)
	}
	fmt.Printf("5. Screenshot: job_id=%s bytes=%d\n", shot.JobID, shot.OutputBytes)

	purged, err := client.DeleteJob(ctx, shot.JobID)
	if err != nil || !purged.Purged {
		log.Fatalf("unexpected purge: %+v %v", purged, err)
	}
	fmt.Printf("6. DeleteJob: purged=%v r2_deleted=%v\n", purged.Purged, purged.R2Deleted)
	fmt.Println("ALL LIVE SMOKE CHECKS PASSED")
}
