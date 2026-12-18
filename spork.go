// Package spork provides the official zero-dependency Go SDK for Spork API (https://spork.run).
package spork

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	SDKVersion     = "0.1.0"
	DefaultBaseURL = "https://api.spork.run"
	sdkHeader      = "spork-go/" + SDKVersion
)

var idempotentToolPaths = map[string]bool{
	"/v1/bg-remove":      true,
	"/v1/image":          true,
	"/v1/pdf":            true,
	"/v1/screenshot":     true,
	"/v1/markdown":       true,
	"/v1/extract":        true,
	"/v1/transcribe":     true,
	"/v1/image-generate": true,
}

// APIError is returned on non-2xx responses from Spork API.
type APIError struct {
	Status            int
	Code              string
	Message           string
	RequestID         string
	RetryAfterSeconds *int
	Details           map[string]any
}

func (e *APIError) Error() string {
	return fmt.Sprintf("spork api error [%d %s]: %s", e.Status, e.Code, e.Message)
}

// BinaryResult holds raw bytes and metadata headers from binary endpoints.
type BinaryResult struct {
	Data           []byte
	ContentType    string
	JobID          string
	CreditsCharged int
	ResultURL      string
}

// CallOptions configures per-request behavior such as Idempotency-Key.
type CallOptions struct {
	IdempotencyKey string
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL overrides the default https://api.spork.run base URL.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		c.baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	}
}

// WithHTTPClient plugs in a custom *http.Client (proxies, OTel transport, test mocks).
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

// WithTimeout sets the default HTTP client timeout.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.timeout = d
		}
	}
}

// WithMaxRetries sets max retries on 429/502/503 for safe requests (0..5, default 2).
func WithMaxRetries(n int) Option {
	return func(c *Client) {
		if n < 0 {
			n = 0
		}
		if n > 5 {
			n = 5
		}
		c.maxRetries = n
	}
}

// WithAutoIdempotencyKey automatically attaches a random UUID Idempotency-Key on tool POST calls.
func WithAutoIdempotencyKey(enabled bool) Option {
	return func(c *Client) {
		c.autoIdempotencyKey = enabled
	}
}

// Client is a concurrency-safe Spork API client.
type Client struct {
	apiKey             string
	baseURL            string
	httpClient         *http.Client
	timeout            time.Duration
	maxRetries         int
	autoIdempotencyKey bool
}

// NewClient constructs a Spork API client.
func NewClient(apiKey string, opts ...Option) (*Client, error) {
	key := strings.TrimSpace(apiKey)
	if key == "" {
		return nil, errors.New("spork: apiKey must be non-empty")
	}
	c := &Client{
		apiKey:     key,
		baseURL:    DefaultBaseURL,
		timeout:    60 * time.Second,
		maxRetries: 2,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	parsed, err := url.Parse(c.baseURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return nil, errors.New("spork: baseURL must be a valid https:// or http:// URL")
	}
	if c.httpClient == nil {
		c.httpClient = &http.Client{
			Timeout: c.timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return c, nil
}

// NewIdempotencyKey generates a random UUIDv4 suitable for Idempotency-Key headers.
func NewIdempotencyKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (c *Client) execute(ctx context.Context, method, path string, payload map[string]any, accept string, opts *CallOptions) (int, http.Header, []byte, error) {
	cleanPath := path
	if idx := strings.IndexByte(path, '?'); idx >= 0 {
		cleanPath = path[:idx]
	}
	idemKey := ""
	if opts != nil {
		idemKey = strings.TrimSpace(opts.IdempotencyKey)
	}
	if idemKey == "" && c.autoIdempotencyKey && method == http.MethodPost && idempotentToolPaths[cleanPath] {
		idemKey = NewIdempotencyKey()
	}

	var rawBody []byte
	if payload != nil {
		var err error
		rawBody, err = json.Marshal(payload)
		if err != nil {
			return 0, nil, nil, err
		}
	}

	canRetry := method == http.MethodGet || (idemKey != "" && idempotentToolPaths[cleanPath])
	attempts := 1
	if canRetry {
		attempts = 1 + c.maxRetries
	}

	fullURL := c.baseURL + path
	var lastStatus int
	var lastHeaders http.Header
	var lastBody []byte

	for i := 0; i < attempts; i++ {
		var bodyReader io.Reader
		if rawBody != nil {
			bodyReader = bytes.NewReader(rawBody)
		}
		req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
		if err != nil {
			return 0, nil, nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("Accept", accept)
		req.Header.Set("User-Agent", sdkHeader)
		req.Header.Set("X-Spork-SDK", sdkHeader)
		if rawBody != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if idemKey != "" {
			req.Header.Set("Idempotency-Key", idemKey)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			if !canRetry || i == attempts-1 || ctx.Err() != nil {
				return 0, nil, nil, err
			}
			if sleepErr := sleepCtx(ctx, backoffDelay(i, nil)); sleepErr != nil {
				return 0, nil, nil, sleepErr
			}
			continue
		}
		bodyBytes, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			if !canRetry || i == attempts-1 || ctx.Err() != nil {
				return 0, nil, nil, readErr
			}
			continue
		}
		lastStatus = resp.StatusCode
		lastHeaders = resp.Header
		lastBody = bodyBytes

		if !canRetry || i == attempts-1 || (resp.StatusCode != 429 && resp.StatusCode != 502 && resp.StatusCode != 503) {
			return lastStatus, lastHeaders, lastBody, nil
		}
		retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
		if resp.StatusCode == 429 && retryAfter != nil && *retryAfter > 30 {
			return lastStatus, lastHeaders, lastBody, nil
		}
		if sleepErr := sleepCtx(ctx, backoffDelay(i, retryAfter)); sleepErr != nil {
			return 0, nil, nil, sleepErr
		}
	}

	return lastStatus, lastHeaders, lastBody, nil
}

func parseRetryAfter(v string) *int {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return nil
	}
	return &n
}

func backoffDelay(attempt int, retryAfter *int) time.Duration {
	if retryAfter != nil && *retryAfter > 0 {
		d := time.Duration(*retryAfter) * time.Second
		if d > 15*time.Second {
			return 15 * time.Second
		}
		return d
	}
	d := time.Duration(300*(1<<attempt)) * time.Millisecond
	if d > 4*time.Second {
		return 4 * time.Second
	}
	return d
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func decodeAPIError(status int, headers http.Header, body []byte) error {
	details := map[string]any{}
	_ = json.Unmarshal(body, &details)
	code, _ := details["error"].(string)
	if code == "" {
		code = fmt.Sprintf("http_%d", status)
	}
	msg, _ := details["message"].(string)
	if msg == "" {
		msg = fmt.Sprintf("Spork API error (HTTP %d)", status)
	}
	return &APIError{
		Status:            status,
		Code:              code,
		Message:           msg,
		RequestID:         headers.Get("X-Request-Id"),
		RetryAfterSeconds: parseRetryAfter(headers.Get("Retry-After")),
		Details:           details,
	}
}

func (c *Client) requestJSON(ctx context.Context, method, path string, payload map[string]any, opts *CallOptions) (map[string]any, error) {
	status, headers, body, err := c.execute(ctx, method, path, payload, "application/json", opts)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, decodeAPIError(status, headers, body)
	}
	out := map[string]any{}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, &APIError{
				Status:    status,
				Code:      "invalid_response",
				Message:   "Spork API returned non-JSON body on 2xx response.",
				RequestID: headers.Get("X-Request-Id"),
			}
		}
	}
	return out, nil
}

func (c *Client) requestBinary(ctx context.Context, method, path string, payload map[string]any, opts *CallOptions) (*BinaryResult, error) {
	status, headers, body, err := c.execute(ctx, method, path, payload, "application/octet-stream, image/*, application/pdf", opts)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, decodeAPIError(status, headers, body)
	}
	credits, _ := strconv.Atoi(headers.Get("X-Credits-Charged"))
	ct := headers.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	return &BinaryResult{
		Data:           body,
		ContentType:    ct,
		JobID:          headers.Get("X-Job-Id"),
		CreditsCharged: credits,
		ResultURL:      headers.Get("X-Result-Url"),
	}, nil
}

func withResponseMode(params map[string]any, mode string) map[string]any {
	out := make(map[string]any, len(params)+1)
	for k, v := range params {
		out[k] = v
	}
	out["response"] = mode
	return out
}

// Batch processes items concurrently with a bounded worker pool while preserving output order.
func Batch[T any, R any](ctx context.Context, items []T, concurrency int, worker func(context.Context, T) (R, error)) ([]R, error) {
	if len(items) == 0 {
		return []R{}, nil
	}
	if concurrency < 1 {
		concurrency = 8
	}
	if concurrency > len(items) {
		concurrency = len(items)
	}
	results := make([]R, len(items))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan int, len(items))
	for i := range items {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	var errOnce sync.Once
	var firstErr error

	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				res, err := worker(ctx, items[idx])
				if err != nil {
					errOnce.Do(func() {
						firstErr = err
						cancel()
					})
					return
				}
				results[idx] = res
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return results, nil
}

// --- 0-Credit Inspection & Job Lifecycle ---

func (c *Client) GetBalance(ctx context.Context) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodGet, "/v1/balance", nil, nil)
}

func (c *Client) EstimateCost(ctx context.Context, params map[string]any) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodPost, "/v1/estimate", params, nil)
}

type ListJobsParams struct {
	Limit  int
	Tool   string
	Status string
	Cursor string
}

func (c *Client) ListJobs(ctx context.Context, p *ListJobsParams) (map[string]any, error) {
	q := url.Values{}
	limit := 25
	if p != nil && p.Limit > 0 {
		limit = p.Limit
	}
	if limit > 50 {
		limit = 50
	}
	q.Set("limit", strconv.Itoa(limit))
	if p != nil {
		if p.Tool != "" {
			q.Set("tool", p.Tool)
		}
		if p.Status != "" {
			q.Set("status", p.Status)
		}
		if p.Cursor != "" {
			q.Set("cursor", p.Cursor)
		}
	}
	return c.requestJSON(ctx, http.MethodGet, "/v1/jobs?"+q.Encode(), nil, nil)
}

func (c *Client) GetJob(ctx context.Context, jobID string) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodGet, "/v1/jobs/"+url.PathEscape(jobID), nil, nil)
}

func (c *Client) DeleteJob(ctx context.Context, jobID string) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodDelete, "/v1/jobs/"+url.PathEscape(jobID), nil, nil)
}

func (c *Client) DownloadJob(ctx context.Context, jobID string) (*BinaryResult, error) {
	return c.requestBinary(ctx, http.MethodGet, "/v1/jobs/"+url.PathEscape(jobID)+"/download", nil, nil)
}

func (c *Client) GetUsage(ctx context.Context, days int) (map[string]any, error) {
	if days < 1 {
		days = 30
	}
	if days > 30 {
		days = 30
	}
	return c.requestJSON(ctx, http.MethodGet, fmt.Sprintf("/v1/usage?days=%d", days), nil, nil)
}

func (c *Client) GetBillingPacks(ctx context.Context) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodGet, "/v1/billing/packs", nil, nil)
}

// --- Paid Media & Web Tools ---

func (c *Client) RemoveBackground(ctx context.Context, params map[string]any, opts *CallOptions) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodPost, "/v1/bg-remove", withResponseMode(params, "json"), opts)
}

func (c *Client) RemoveBackgroundBinary(ctx context.Context, params map[string]any, opts *CallOptions) (*BinaryResult, error) {
	return c.requestBinary(ctx, http.MethodPost, "/v1/bg-remove", withResponseMode(params, "binary"), opts)
}

func (c *Client) ImageTransform(ctx context.Context, params map[string]any, opts *CallOptions) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodPost, "/v1/image", withResponseMode(params, "json"), opts)
}

func (c *Client) ImageTransformBinary(ctx context.Context, params map[string]any, opts *CallOptions) (*BinaryResult, error) {
	return c.requestBinary(ctx, http.MethodPost, "/v1/image", withResponseMode(params, "binary"), opts)
}

func (c *Client) HTMLToPDF(ctx context.Context, params map[string]any, opts *CallOptions) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodPost, "/v1/pdf", withResponseMode(params, "json"), opts)
}

func (c *Client) HTMLToPDFBinary(ctx context.Context, params map[string]any, opts *CallOptions) (*BinaryResult, error) {
	return c.requestBinary(ctx, http.MethodPost, "/v1/pdf", withResponseMode(params, "binary"), opts)
}

func (c *Client) Screenshot(ctx context.Context, params map[string]any, opts *CallOptions) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodPost, "/v1/screenshot", withResponseMode(params, "json"), opts)
}

func (c *Client) ScreenshotBinary(ctx context.Context, params map[string]any, opts *CallOptions) (*BinaryResult, error) {
	return c.requestBinary(ctx, http.MethodPost, "/v1/screenshot", withResponseMode(params, "binary"), opts)
}

func (c *Client) URLToMarkdown(ctx context.Context, params map[string]any, opts *CallOptions) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodPost, "/v1/markdown", params, opts)
}

func (c *Client) URLToJSON(ctx context.Context, params map[string]any, opts *CallOptions) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodPost, "/v1/extract", params, opts)
}

func (c *Client) Transcribe(ctx context.Context, params map[string]any, opts *CallOptions) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodPost, "/v1/transcribe", params, opts)
}

func (c *Client) GenerateImage(ctx context.Context, params map[string]any, opts *CallOptions) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodPost, "/v1/image-generate", withResponseMode(params, "json"), opts)
}

func (c *Client) GenerateImageBinary(ctx context.Context, params map[string]any, opts *CallOptions) (*BinaryResult, error) {
	return c.requestBinary(ctx, http.MethodPost, "/v1/image-generate", withResponseMode(params, "binary"), opts)
}

// --- Webhooks ---

func (c *Client) GetWebhookSecret(ctx context.Context) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodGet, "/v1/webhooks/secret", nil, nil)
}

func (c *Client) RotateWebhookSecret(ctx context.Context) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodPost, "/v1/webhooks/secret/rotate", map[string]any{}, nil)
}

func (c *Client) TestWebhook(ctx context.Context, webhookURL string) (map[string]any, error) {
	return c.requestJSON(ctx, http.MethodPost, "/v1/webhooks/test", map[string]any{"webhook_url": webhookURL}, nil)
}

func (c *Client) ListWebhookDeliveries(ctx context.Context, limit int) (map[string]any, error) {
	if limit < 1 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	return c.requestJSON(ctx, http.MethodGet, fmt.Sprintf("/v1/webhooks/deliveries?limit=%d", limit), nil, nil)
}

// VerifyWebhookSignature validates an X-Spork-Signature header (`t=<unix>,v1=<hex>`) in constant time.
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
