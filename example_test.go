package spork_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"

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
	rawKey := []byte("0123456789abcdef0123456789abcdef")
	secret := "whsec_" + base64.StdEncoding.EncodeToString(rawKey)
	id := "dlv_example_1"
	ts := "1760000000"
	body := []byte(`{"event":"job.succeeded","job_id":"job_1"}`)
	mac := hmac.New(sha256.New, rawKey)
	mac.Write([]byte(id + "." + ts + "."))
	mac.Write(body)
	headers := http.Header{}
	headers.Set(spork.HeaderWebhookID, id)
	headers.Set(spork.HeaderWebhookTimestamp, ts)
	headers.Set(spork.HeaderWebhookSignature, "v1,"+base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	fmt.Println(spork.VerifyWebhookSignature(body, headers, secret, 300, 1760000010))
	// Output: true
}
