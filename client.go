package spork

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	mathrand "math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"
)

const (
	SDKVersion = "0.1.1"
	sdkHeader  = "spork-go/" + SDKVersion
)

var idempotentToolPaths = map[string]bool{
	EndpointBgRemove:      true,
	EndpointImage:         true,
	EndpointPDF:           true,
	EndpointScreenshot:    true,
	EndpointMarkdown:      true,
	EndpointExtract:       true,
	EndpointTranscribe:    true,
	EndpointImageGenerate: true,
}

type CallOptions struct {
	IdempotencyKey string
}

type ListJobsParams struct {
	Limit  int
	Tool   Tool
	Status JobStatus
	Cursor string
}

type Option func(*Client)

func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		c.baseURL = strings.TrimRight(strings.Trim(baseURL, " \t"), "/")
	}
}

// WithHTTPClient replaces the underlying *http.Client entirely.
// Note: callers using WithHTTPClient are responsible for their own timeout and CheckRedirect policy;
// prefer WithHTTPTransport to inject tracing/proxy RoundTrippers while keeping SDK defaults.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

// WithHTTPTransport sets a custom http.RoundTripper (e.g. otelhttp) while preserving
// WithTimeout and the SDK's no-redirect CheckRedirect guard.
func WithHTTPTransport(rt http.RoundTripper) Option {
	return func(c *Client) {
		if rt != nil {
			c.transport = rt
		}
	}
}

func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.timeout = d
		}
	}
}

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

func WithAutoIdempotencyKey(enabled bool) Option {
	return func(c *Client) {
		c.autoIdempotencyKey = enabled
	}
}

type Client struct {
	apiKey             string
	baseURL            string
	httpClient         *http.Client
	transport          http.RoundTripper
	timeout            time.Duration
	maxRetries         int
	autoIdempotencyKey bool
}

func hasControlChars(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func NewClient(apiKey string, opts ...Option) (*Client, error) {
	key := strings.Trim(apiKey, " \t")
	if key == "" {
		key = strings.TrimSpace(os.Getenv("SPORK_API_KEY"))
	}
	if key == "" {
		return nil, errors.New("spork: apiKey must be non-empty (or set SPORK_API_KEY)")
	}
	if hasControlChars(key) {
		return nil, errors.New("spork: apiKey must not contain control characters")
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
	if hasControlChars(c.baseURL) {
		return nil, errors.New("spork: baseURL must not contain control characters")
	}
	parsed, err := url.Parse(c.baseURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return nil, errors.New("spork: baseURL must be a valid https:// or http:// URL")
	}
	if c.httpClient == nil {
		c.httpClient = &http.Client{
			Timeout:   c.timeout,
			Transport: c.transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return c, nil
}

func NewIdempotencyKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func encodeWithMode(payload any, mode string) ([]byte, error) {
	if payload == nil {
		return nil, nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if mode == "" {
		return raw, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	if obj == nil {
		obj = map[string]any{}
	}
	obj["response"] = mode
	return json.Marshal(obj)
}

func encodeMultipart(fileField string, fileBytes []byte, filename, fileContentType string, fields map[string]any, mode string) (string, []byte, error) {
	if fileContentType == "" {
		fileContentType = "application/octet-stream"
	}
	cleanHeader := strings.NewReplacer(`"`, "", "\r", "", "\n", "")
	safeName := cleanHeader.Replace(filename)
	if safeName == "" {
		safeName = "upload"
	}
	safeCT := strings.NewReplacer("\r", "", "\n", "").Replace(fileContentType)
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, fileField, safeName))
	h.Set("Content-Type", safeCT)
	part, err := w.CreatePart(h)
	if err != nil {
		return "", nil, err
	}
	if _, err := part.Write(fileBytes); err != nil {
		return "", nil, err
	}
	for k, v := range fields {
		if v == nil || k == "response" {
			continue
		}
		var strVal string
		rv := reflect.ValueOf(v)
		switch {
		case rv.Kind() == reflect.String:
			// Handles both string and defined string enums (e.g. ImageFormat, TranscribeFormat).
			strVal = rv.String()
		case rv.Kind() == reflect.Bool:
			if rv.Bool() {
				strVal = "true"
			} else {
				strVal = "false"
			}
		case rv.Kind() >= reflect.Int && rv.Kind() <= reflect.Float64:
			strVal = fmt.Sprint(v)
		default:
			encoded, err := json.Marshal(v)
			if err != nil {
				return "", nil, err
			}
			strVal = string(encoded)
		}
		if err := w.WriteField(cleanHeader.Replace(k), strVal); err != nil {
			return "", nil, err
		}
	}
	if mode != "" {
		if err := w.WriteField("response", mode); err != nil {
			return "", nil, err
		}
	}
	if err := w.Close(); err != nil {
		return "", nil, err
	}
	return w.FormDataContentType(), buf.Bytes(), nil
}

func (c *Client) execute(ctx context.Context, method, path string, rawBody []byte, contentType, accept string, opts *CallOptions) (int, http.Header, []byte, error) {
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
			ct := contentType
			if ct == "" {
				ct = "application/json"
			}
			req.Header.Set("Content-Type", ct)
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
			if sleepErr := sleepCtx(ctx, backoffDelay(i, nil)); sleepErr != nil {
				return 0, nil, nil, sleepErr
			}
			continue
		}
		lastStatus = resp.StatusCode
		lastHeaders = resp.Header
		lastBody = bodyBytes

		if !canRetry || i == attempts-1 || (resp.StatusCode != 429 && resp.StatusCode != 502 && resp.StatusCode != 503 && resp.StatusCode != 504) {
			return lastStatus, lastHeaders, lastBody, nil
		}
		retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
		if retryAfter != nil && *retryAfter > 30 {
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
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return &n
	}
	if t, err := http.ParseTime(v); err == nil {
		sec := int(time.Until(t).Seconds())
		if sec < 0 {
			sec = 0
		}
		return &sec
	}
	return nil
}

func backoffDelay(attempt int, retryAfter *int) time.Duration {
	jitter := time.Duration(mathrand.IntN(400)) * time.Millisecond
	if retryAfter != nil && *retryAfter > 0 {
		return time.Duration(*retryAfter)*time.Second + jitter
	}
	d := time.Duration(300*(1<<attempt)) * time.Millisecond
	if d > 4*time.Second {
		d = 4 * time.Second
	}
	return d + jitter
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
	rawBody := string(body)
	if len(rawBody) > 2000 {
		rawBody = rawBody[:2000]
	}
	return &APIError{
		Status:            status,
		Code:              code,
		Message:           msg,
		RequestID:         headers.Get("X-Request-Id"),
		RetryAfterSeconds: parseRetryAfter(headers.Get("Retry-After")),
		Details:           details,
		RawBody:           rawBody,
	}
}

func decodeJSON[T any](status int, headers http.Header, body []byte) (*T, error) {
	if status < 200 || status >= 300 {
		return nil, decodeAPIError(status, headers, body)
	}
	var out T
	if len(body) > 0 {
		if err := json.Unmarshal(body, &out); err != nil {
			return nil, &APIError{
				Status:    status,
				Code:      "invalid_response",
				Message:   "Non-JSON response on 2xx status.",
				RequestID: headers.Get("X-Request-Id"),
			}
		}
	}
	return &out, nil
}

func decodeBinary(status int, headers http.Header, body []byte) (*BinaryResult, error) {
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

func decodeRawText(status int, headers http.Header, body []byte) (*RawTextResult, error) {
	if status < 200 || status >= 300 {
		return nil, decodeAPIError(status, headers, body)
	}
	credits, _ := strconv.Atoi(headers.Get("X-Credits-Charged"))
	ct := headers.Get("Content-Type")
	if ct == "" {
		ct = "text/plain; charset=utf-8"
	}
	return &RawTextResult{
		Text:           string(body),
		ContentType:    ct,
		JobID:          headers.Get("X-Job-Id"),
		CreditsCharged: credits,
	}, nil
}

func doJSON[T any](c *Client, ctx context.Context, method, path string, payload any, mode string, opts *CallOptions) (*T, error) {
	rawBody, err := encodeWithMode(payload, mode)
	if err != nil {
		return nil, err
	}
	status, headers, body, err := c.execute(ctx, method, path, rawBody, "application/json", "application/json", opts)
	if err != nil {
		return nil, err
	}
	return decodeJSON[T](status, headers, body)
}

func (c *Client) doBinary(ctx context.Context, method, path string, payload any, mode string, opts *CallOptions) (*BinaryResult, error) {
	rawBody, err := encodeWithMode(payload, mode)
	if err != nil {
		return nil, err
	}
	status, headers, body, err := c.execute(ctx, method, path, rawBody, "application/json", "application/octet-stream, image/*, application/pdf", opts)
	if err != nil {
		return nil, err
	}
	return decodeBinary(status, headers, body)
}

func (c *Client) GetBalance(ctx context.Context) (*GetBalanceResponse, error) {
	return doJSON[GetBalanceResponse](c, ctx, http.MethodGet, EndpointBalance, nil, "", nil)
}

func (c *Client) EstimateCost(ctx context.Context, req EstimateCostRequest) (*EstimateCostResponse, error) {
	return doJSON[EstimateCostResponse](c, ctx, http.MethodPost, EndpointEstimate, req, "", nil)
}

func (c *Client) ListJobs(ctx context.Context, p *ListJobsParams) (*ListJobsResponse, error) {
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
			q.Set("tool", string(p.Tool))
		}
		if p.Status != "" {
			q.Set("status", string(p.Status))
		}
		if p.Cursor != "" {
			q.Set("cursor", p.Cursor)
		}
	}
	return doJSON[ListJobsResponse](c, ctx, http.MethodGet, EndpointJobs+"?"+q.Encode(), nil, "", nil)
}

func (c *Client) GetJob(ctx context.Context, jobID string) (*GetJobResponse, error) {
	return doJSON[GetJobResponse](c, ctx, http.MethodGet, EndpointJobs+"/"+url.PathEscape(jobID), nil, "", nil)
}

func (c *Client) DeleteJob(ctx context.Context, jobID string) (*PurgeJobResponse, error) {
	return doJSON[PurgeJobResponse](c, ctx, http.MethodDelete, EndpointJobs+"/"+url.PathEscape(jobID), nil, "", nil)
}

func (c *Client) DownloadJob(ctx context.Context, jobID string) (*BinaryResult, error) {
	return c.doBinary(ctx, http.MethodGet, EndpointJobs+"/"+url.PathEscape(jobID)+"/download", nil, "", nil)
}

func (c *Client) GetUsage(ctx context.Context, days int) (*UsageResponse, error) {
	if days < 1 {
		days = 30
	}
	if days > 30 {
		days = 30
	}
	return doJSON[UsageResponse](c, ctx, http.MethodGet, fmt.Sprintf("%s?days=%d", EndpointUsage, days), nil, "", nil)
}

func (c *Client) GetBillingPacks(ctx context.Context) (*BillingPacksResponse, error) {
	return doJSON[BillingPacksResponse](c, ctx, http.MethodGet, EndpointBillingPacks, nil, "", nil)
}

func (c *Client) RemoveBackground(ctx context.Context, req RemoveBackgroundRequest, opts *CallOptions) (*RemoveBackgroundResponse, error) {
	return doJSON[RemoveBackgroundResponse](c, ctx, http.MethodPost, EndpointBgRemove, req, "json", opts)
}

func (c *Client) RemoveBackgroundBinary(ctx context.Context, req RemoveBackgroundRequest, opts *CallOptions) (*BinaryResult, error) {
	return c.doBinary(ctx, http.MethodPost, EndpointBgRemove, req, "binary", opts)
}

func (c *Client) RemoveBackgroundFile(ctx context.Context, fileBytes []byte, filename, contentType string, fields map[string]any, opts *CallOptions) (*RemoveBackgroundResponse, error) {
	ct, body, err := encodeMultipart("image_file", fileBytes, filename, contentType, fields, "json")
	if err != nil {
		return nil, err
	}
	status, headers, raw, err := c.execute(ctx, http.MethodPost, EndpointBgRemove, body, ct, "application/json", opts)
	if err != nil {
		return nil, err
	}
	return decodeJSON[RemoveBackgroundResponse](status, headers, raw)
}

func (c *Client) RemoveBackgroundFileBinary(ctx context.Context, fileBytes []byte, filename, contentType string, fields map[string]any, opts *CallOptions) (*BinaryResult, error) {
	ct, body, err := encodeMultipart("image_file", fileBytes, filename, contentType, fields, "binary")
	if err != nil {
		return nil, err
	}
	status, headers, raw, err := c.execute(ctx, http.MethodPost, EndpointBgRemove, body, ct, "application/octet-stream, image/*", opts)
	if err != nil {
		return nil, err
	}
	return decodeBinary(status, headers, raw)
}

func (c *Client) ImageTransform(ctx context.Context, req TransformImageRequest, opts *CallOptions) (*TransformImageResponse, error) {
	return doJSON[TransformImageResponse](c, ctx, http.MethodPost, EndpointImage, req, "json", opts)
}

func (c *Client) ImageTransformBinary(ctx context.Context, req TransformImageRequest, opts *CallOptions) (*BinaryResult, error) {
	return c.doBinary(ctx, http.MethodPost, EndpointImage, req, "binary", opts)
}

func (c *Client) ImageTransformFile(ctx context.Context, fileBytes []byte, filename, contentType string, fields map[string]any, opts *CallOptions) (*TransformImageResponse, error) {
	ct, body, err := encodeMultipart("image_file", fileBytes, filename, contentType, fields, "json")
	if err != nil {
		return nil, err
	}
	status, headers, raw, err := c.execute(ctx, http.MethodPost, EndpointImage, body, ct, "application/json", opts)
	if err != nil {
		return nil, err
	}
	return decodeJSON[TransformImageResponse](status, headers, raw)
}

func (c *Client) ImageTransformFileBinary(ctx context.Context, fileBytes []byte, filename, contentType string, fields map[string]any, opts *CallOptions) (*BinaryResult, error) {
	ct, body, err := encodeMultipart("image_file", fileBytes, filename, contentType, fields, "binary")
	if err != nil {
		return nil, err
	}
	status, headers, raw, err := c.execute(ctx, http.MethodPost, EndpointImage, body, ct, "application/octet-stream, image/*", opts)
	if err != nil {
		return nil, err
	}
	return decodeBinary(status, headers, raw)
}

func (c *Client) HTMLToPDF(ctx context.Context, req HtmlToPdfRequest, opts *CallOptions) (*HtmlToPdfResponse, error) {
	return doJSON[HtmlToPdfResponse](c, ctx, http.MethodPost, EndpointPDF, req, "json", opts)
}

func (c *Client) HTMLToPDFBinary(ctx context.Context, req HtmlToPdfRequest, opts *CallOptions) (*BinaryResult, error) {
	return c.doBinary(ctx, http.MethodPost, EndpointPDF, req, "binary", opts)
}

func (c *Client) Screenshot(ctx context.Context, req ScreenshotWebsiteRequest, opts *CallOptions) (*ScreenshotWebsiteResponse, error) {
	return doJSON[ScreenshotWebsiteResponse](c, ctx, http.MethodPost, EndpointScreenshot, req, "json", opts)
}

func (c *Client) ScreenshotBinary(ctx context.Context, req ScreenshotWebsiteRequest, opts *CallOptions) (*BinaryResult, error) {
	return c.doBinary(ctx, http.MethodPost, EndpointScreenshot, req, "binary", opts)
}

func (c *Client) URLToMarkdown(ctx context.Context, req UrlToMarkdownRequest, opts *CallOptions) (*UrlToMarkdownResponse, error) {
	return doJSON[UrlToMarkdownResponse](c, ctx, http.MethodPost, EndpointMarkdown, req, "", opts)
}

func (c *Client) URLToJSON(ctx context.Context, req UrlToJsonRequest, opts *CallOptions) (*UrlToJsonResponse, error) {
	return doJSON[UrlToJsonResponse](c, ctx, http.MethodPost, EndpointExtract, req, "", opts)
}

func (c *Client) Transcribe(ctx context.Context, req TranscribeAudioRequest, opts *CallOptions) (*TranscribeAudioResponse, error) {
	return doJSON[TranscribeAudioResponse](c, ctx, http.MethodPost, EndpointTranscribe, req, "json", opts)
}

func (c *Client) TranscribeRaw(ctx context.Context, req TranscribeAudioRequest, opts *CallOptions) (*RawTextResult, error) {
	rawBody, err := encodeWithMode(req, "raw")
	if err != nil {
		return nil, err
	}
	status, headers, raw, err := c.execute(ctx, http.MethodPost, EndpointTranscribe, rawBody, "application/json", "text/plain, text/vtt, application/x-subrip", opts)
	if err != nil {
		return nil, err
	}
	return decodeRawText(status, headers, raw)
}

func (c *Client) TranscribeFile(ctx context.Context, fileBytes []byte, filename, contentType string, fields map[string]any, opts *CallOptions) (*TranscribeAudioResponse, error) {
	ct, body, err := encodeMultipart("file", fileBytes, filename, contentType, fields, "json")
	if err != nil {
		return nil, err
	}
	status, headers, raw, err := c.execute(ctx, http.MethodPost, EndpointTranscribe, body, ct, "application/json", opts)
	if err != nil {
		return nil, err
	}
	return decodeJSON[TranscribeAudioResponse](status, headers, raw)
}

func (c *Client) TranscribeFileRaw(ctx context.Context, fileBytes []byte, filename, contentType string, fields map[string]any, opts *CallOptions) (*RawTextResult, error) {
	ct, body, err := encodeMultipart("file", fileBytes, filename, contentType, fields, "raw")
	if err != nil {
		return nil, err
	}
	status, headers, raw, err := c.execute(ctx, http.MethodPost, EndpointTranscribe, body, ct, "text/plain, text/vtt, application/x-subrip", opts)
	if err != nil {
		return nil, err
	}
	return decodeRawText(status, headers, raw)
}

func (c *Client) GenerateImage(ctx context.Context, req GenerateImageRequest, opts *CallOptions) (*GenerateImageResponse, error) {
	return doJSON[GenerateImageResponse](c, ctx, http.MethodPost, EndpointImageGenerate, req, "json", opts)
}

func (c *Client) GenerateImageBinary(ctx context.Context, req GenerateImageRequest, opts *CallOptions) (*BinaryResult, error) {
	return c.doBinary(ctx, http.MethodPost, EndpointImageGenerate, req, "binary", opts)
}

func (c *Client) GetWebhookSecret(ctx context.Context) (*WebhookSecretResponse, error) {
	return doJSON[WebhookSecretResponse](c, ctx, http.MethodGet, EndpointWebhookSecret, nil, "", nil)
}

func (c *Client) RotateWebhookSecret(ctx context.Context) (*RotateWebhookSecretResponse, error) {
	return doJSON[RotateWebhookSecretResponse](c, ctx, http.MethodPost, EndpointWebhookSecretRotate, map[string]any{}, "", nil)
}

func (c *Client) TestWebhook(ctx context.Context, webhookURL string, webhookFormat ...string) (*TestWebhookResponse, error) {
	payload := map[string]any{"webhook_url": webhookURL}
	if len(webhookFormat) > 0 && webhookFormat[0] != "" {
		payload["webhook_format"] = webhookFormat[0]
	}
	return doJSON[TestWebhookResponse](c, ctx, http.MethodPost, EndpointWebhookTest, payload, "", nil)
}

func (c *Client) ListWebhookDeliveries(ctx context.Context, limit int) (*ListWebhookDeliveriesResponse, error) {
	if limit < 1 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	return doJSON[ListWebhookDeliveriesResponse](c, ctx, http.MethodGet, fmt.Sprintf("%s?limit=%d", EndpointWebhookDeliveries, limit), nil, "", nil)
}
