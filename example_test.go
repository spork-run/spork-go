package spork_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	spork "github.com/spork-run/spork-go"
)

func ExampleClient_Screenshot() {
	client, err := spork.NewClient("", spork.WithAutoIdempotencyKey(true))
	if err != nil {
		return
	}
	res, err := client.Screenshot(context.Background(), spork.ScreenshotWebsiteRequest{
		URL:            spork.Ptr("https://example.com"),
		ViewportPreset: spork.Ptr(string(spork.ViewportPresetDesktop)),
	}, nil)
	if err != nil {
		return
	}
	fmt.Println(res.JobID)
}

func ExampleBatch() {
	out, err := spork.Batch(context.Background(), []int{1, 2, 3}, 2, func(ctx context.Context, n int) (int, error) {
		return n * 2, nil
	})
	if err != nil {
		return
	}
	fmt.Println(out)
	// Output: [2 4 6]
}

func ExampleVerifyWebhookSignature() {
	secret := "whsec_example"
	body := []byte(`{"event":"job.succeeded","job_id":"job_1"}`)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("1760000000."))
	mac.Write(body)
	header := "t=1760000000,v1=" + hex.EncodeToString(mac.Sum(nil))
	fmt.Println(spork.VerifyWebhookSignature(body, header, secret, 300, 1760000010))
	// Output: true
}
