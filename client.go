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

// SDKVersion is this SDK's version, sent in the User-Agent and X-Spork-SDK headers.
const (
	SDKVersion = "0.3.0"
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

// CallOptions holds per-call settings for paid tool calls. Pass nil for defaults.
// IdempotencyKey (8-128 characters) makes the call safe to retry: reusing the key returns the
// original result without charging again.
type CallOptions struct {
	IdempotencyKey string
}

// ListJobsParams filters ListJobs. Limit defaults to 25 and is capped at 50; pass the previous
// response's NextCursor as Cursor to page.
type ListJobsParams struct {
	Limit  int
	Tool   Tool
	Status JobStatus
	Cursor string
}

// Option configures a Client in NewClient.
type Option func(*Client)

// WithBaseURL overrides the API origin (default DefaultBaseURL).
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

// WithTimeout sets the per-attempt HTTP timeout (default 60s). It has no effect with WithHTTPClient.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 {
			c.timeout = d
		}
	}
}

// WithMaxRetries sets how many times GET and Idempotency-Key calls are retried (default 2, max 5).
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

// WithAutoIdempotencyKey generates an Idempotency-Key for paid tool calls that lack one, so
// they are retried safely on transient failures without double-charging.
func WithAutoIdempotencyKey(enabled bool) Option {
	return func(c *Client) {
		c.autoIdempotencyKey = enabled
	}
}

// Client calls the Spork API. It is safe for concurrent use by multiple goroutines.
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

// NewClient returns a Client. An empty apiKey falls back to the SPORK_API_KEY environment variable.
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

// NewIdempotencyKey returns a random UUIDv4 suitable for CallOptions.IdempotencyKey.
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
	// UseNumber keeps int64 values (e.g. seed) exact instead of round-tripping through float64.
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil {
		return nil, err
	}
	if obj == nil {
		obj = map[string]any{}
	}
	obj["response"] = mode
	return json.Marshal(obj)
}

// MultipartFile is an additional file part for the *File upload methods. Pass it as a value in
// the fields map under the API's file field name, e.g. fields["bg_image_file"] for
// RemoveBackgroundFile or fields["watermark_file"] for ImageTransformFile.
type MultipartFile struct {
	Data        []byte
	Filename    string
	ContentType string
}

// derefValue follows pointers so fields such as spork.Ptr("webp") encode as their value.
// It reports false for nil pointers, which are skipped like nil values.
func derefValue(v any) (reflect.Value, bool) {
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return rv, false
		}
		rv = rv.Elem()
	}
	return rv, rv.IsValid()
}

// stringFieldValue returns the string form of a string, string enum or *string field value.
func stringFieldValue(v any) string {
	rv, ok := derefValue(v)
	if ok && rv.Kind() == reflect.String {
		return rv.String()
	}
	return ""
}

func encodeMultipart(fileField string, fileBytes []byte, filename, fileContentType string, fields map[string]any, mode string) (string, []byte, error) {
	cleanHeader := strings.NewReplacer(`"`, "", "\r", "", "\n", "")
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	writeFile := func(field string, data []byte, name, ct string) error {
		if ct == "" {
			ct = "application/octet-stream"
		}
		safeName := cleanHeader.Replace(name)
		if safeName == "" {
			safeName = "upload"
		}
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, cleanHeader.Replace(field), safeName))
		h.Set("Content-Type", strings.NewReplacer("\r", "", "\n", "").Replace(ct))
		part, err := w.CreatePart(h)
		if err != nil {
			return err
		}
		_, err = part.Write(data)
		return err
	}
	if err := writeFile(fileField, fileBytes, filename, fileContentType); err != nil {
		return "", nil, err
	}
	for k, v := range fields {
		if v == nil || k == "response" {
			continue
		}
		switch f := v.(type) {
		case MultipartFile:
			if err := writeFile(k, f.Data, f.Filename, f.ContentType); err != nil {
				return "", nil, err
			}
			continue
		case *MultipartFile:
			if f != nil {
				if err := writeFile(k, f.Data, f.Filename, f.ContentType); err != nil {
					return "", nil, err
				}
			}
			continue
		}
		rv, ok := derefValue(v)
		if !ok {
			continue
		}
		var strVal string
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
			strVal = fmt.Sprint(rv.Interface())
		default:
			encoded, err := json.Marshal(rv.Interface())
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
	if idemKey != "" && (len(idemKey) < 8 || len(idemKey) > 128 || hasControlChars(idemKey)) {
		return 0, nil, nil, errors.New("spork: IdempotencyKey must be 8-128 characters with no control characters")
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

		if !canRetry || i == attempts-1 || !isRetryableResponse(resp.StatusCode, bodyBytes) {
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

// isRetryableResponse reports whether execute may retry a response. 409 job_in_progress means an
// earlier attempt with the same Idempotency-Key (e.g. one that timed out client-side) is still
// running, so retrying with that key returns its result once it finishes.
func isRetryableResponse(status int, body []byte) bool {
	switch status {
	case 429, 502, 503, 504:
		return true
	case http.StatusConflict:
		return errorCode(body) == errCodeJobInProgress
	}
	return false
}

const errCodeJobInProgress = "job_in_progress"

func errorCode(body []byte) string {
	var e struct {
		Error any `json:"error"`
	}
	if json.Unmarshal(body, &e) != nil {
		return ""
	}
	s, _ := e.Error.(string)
	return s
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
	jobID, _ := details["job_id"].(string)
	return &APIError{
		Status:            status,
		Code:              code,
		Message:           msg,
		JobID:             jobID,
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
	remaining, _ := strconv.Atoi(headers.Get("X-Credits-Remaining"))
	ct := headers.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	return &BinaryResult{
		Data:             body,
		ContentType:      ct,
		JobID:            headers.Get("X-Job-Id"),
		CreditsCharged:   credits,
		ResultURL:        headers.Get("X-Result-Url"),
		CreditsRemaining: remaining,
		IdempotentReplay: strings.EqualFold(headers.Get("Idempotent-Replayed"), "true"),
		PartialLoad:      strings.EqualFold(headers.Get("X-Partial-Load"), "true"),
		RequestID:        headers.Get("X-Request-Id"),
	}, nil
}

func decodeRawText(status int, headers http.Header, body []byte) (*RawTextResult, error) {
	if status < 200 || status >= 300 {
		return nil, decodeAPIError(status, headers, body)
	}
	credits, _ := strconv.Atoi(headers.Get("X-Credits-Charged"))
	remaining, _ := strconv.Atoi(headers.Get("X-Credits-Remaining"))
	ct := headers.Get("Content-Type")
	if ct == "" {
		ct = "text/plain; charset=utf-8"
	}
	return &RawTextResult{
		Text:             string(body),
		ContentType:      ct,
		JobID:            headers.Get("X-Job-Id"),
		CreditsCharged:   credits,
		ResultURL:        headers.Get("X-Result-Url"),
		CreditsRemaining: remaining,
		IdempotentReplay: strings.EqualFold(headers.Get("Idempotent-Replayed"), "true"),
		RequestID:        headers.Get("X-Request-Id"),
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

// GetBalance returns the workspace's spendable credits, tier, expiry and spend caps (0 credits).
func (c *Client) GetBalance(ctx context.Context) (*GetBalanceResponse, error) {
	return doJSON[GetBalanceResponse](c, ctx, http.MethodGet, EndpointBalance, nil, "", nil)
}

// EstimateCost quotes credits for one call or a multi-tool workload (0 credits).
func (c *Client) EstimateCost(ctx context.Context, req EstimateCostRequest) (*EstimateCostResponse, error) {
	return doJSON[EstimateCostResponse](c, ctx, http.MethodPost, EndpointEstimate, req, "", nil)
}

// ListJobs lists jobs, filtered and paged by p (0 credits). p may be nil.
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

// jobPath returns the escaped /v1/jobs/{jobId} path. It rejects empty and dot-segment IDs,
// which would otherwise resolve to a different endpoint (e.g. DELETE /v1/jobs/ or /v1/).
func jobPath(jobID string) (string, error) {
	if strings.TrimSpace(jobID) == "" || jobID == "." || jobID == ".." {
		return "", errors.New("spork: jobID must be a non-empty job identifier")
	}
	return EndpointJobs + "/" + url.PathEscape(jobID), nil
}

// GetJob returns the status and metadata of a job, minting a fresh signed URL for its output while it is stored.
func (c *Client) GetJob(ctx context.Context, jobID string) (*GetJobResponse, error) {
	path, err := jobPath(jobID)
	if err != nil {
		return nil, err
	}
	return doJSON[GetJobResponse](c, ctx, http.MethodGet, path, nil, "", nil)
}

// DeleteJob purges a job's stored output and scrubs its metadata before the 24h TTL.
func (c *Client) DeleteJob(ctx context.Context, jobID string) (*PurgeJobResponse, error) {
	path, err := jobPath(jobID)
	if err != nil {
		return nil, err
	}
	return doJSON[PurgeJobResponse](c, ctx, http.MethodDelete, path, nil, "", nil)
}

// DownloadJob streams a succeeded job's stored output bytes.
func (c *Client) DownloadJob(ctx context.Context, jobID string) (*BinaryResult, error) {
	path, err := jobPath(jobID)
	if err != nil {
		return nil, err
	}
	return c.doBinary(ctx, http.MethodGet, path+"/download", nil, "", nil)
}

// GetUsage summarizes spend over the last days (1-30, default 30).
func (c *Client) GetUsage(ctx context.Context, days int) (*UsageResponse, error) {
	if days < 1 {
		days = 30
	}
	if days > 30 {
		days = 30
	}
	return doJSON[UsageResponse](c, ctx, http.MethodGet, fmt.Sprintf("%s?days=%d", EndpointUsage, days), nil, "", nil)
}

// GetBillingPacks returns credit packs, subscriptions and per-tool prices.
func (c *Client) GetBillingPacks(ctx context.Context) (*BillingPacksResponse, error) {
	return doJSON[BillingPacksResponse](c, ctx, http.MethodGet, EndpointBillingPacks, nil, "", nil)
}

// RemoveBackground removes an image background (ImageURL or ImageFileB64) and returns a signed URL.
func (c *Client) RemoveBackground(ctx context.Context, req RemoveBackgroundRequest, opts *CallOptions) (*RemoveBackgroundResponse, error) {
	return doJSON[RemoveBackgroundResponse](c, ctx, http.MethodPost, EndpointBgRemove, req, "json", opts)
}

// RemoveBackgroundBinary is RemoveBackground returning the output image bytes.
func (c *Client) RemoveBackgroundBinary(ctx context.Context, req RemoveBackgroundRequest, opts *CallOptions) (*BinaryResult, error) {
	return c.doBinary(ctx, http.MethodPost, EndpointBgRemove, req, "binary", opts)
}

// RemoveBackgroundFile uploads an image as multipart image_file. fields holds the other form
// fields; set fields["bg_image_file"] to a MultipartFile to upload a background image.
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

// RemoveBackgroundFileBinary is RemoveBackgroundFile returning the output image bytes.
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

// ImageTransform resizes, converts, watermarks or upscales an image and returns a signed URL.
func (c *Client) ImageTransform(ctx context.Context, req TransformImageRequest, opts *CallOptions) (*TransformImageResponse, error) {
	return doJSON[TransformImageResponse](c, ctx, http.MethodPost, EndpointImage, req, "json", opts)
}

// ImageTransformBinary is ImageTransform returning the output image bytes.
func (c *Client) ImageTransformBinary(ctx context.Context, req TransformImageRequest, opts *CallOptions) (*BinaryResult, error) {
	return c.doBinary(ctx, http.MethodPost, EndpointImage, req, "binary", opts)
}

// ImageTransformFile uploads an image as multipart image_file. fields holds the other form
// fields; set fields["watermark_file"] to a MultipartFile to upload a watermark.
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

// ImageTransformFileBinary is ImageTransformFile returning the output image bytes.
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

// HTMLToPDF renders a URL or HTML string to PDF and returns a signed URL.
func (c *Client) HTMLToPDF(ctx context.Context, req HtmlToPdfRequest, opts *CallOptions) (*HtmlToPdfResponse, error) {
	return doJSON[HtmlToPdfResponse](c, ctx, http.MethodPost, EndpointPDF, req, "json", opts)
}

// HTMLToPDFBinary is HTMLToPDF returning the PDF bytes.
func (c *Client) HTMLToPDFBinary(ctx context.Context, req HtmlToPdfRequest, opts *CallOptions) (*BinaryResult, error) {
	return c.doBinary(ctx, http.MethodPost, EndpointPDF, req, "binary", opts)
}

// Screenshot captures a URL or HTML string and returns a signed URL.
func (c *Client) Screenshot(ctx context.Context, req ScreenshotWebsiteRequest, opts *CallOptions) (*ScreenshotWebsiteResponse, error) {
	return doJSON[ScreenshotWebsiteResponse](c, ctx, http.MethodPost, EndpointScreenshot, req, "json", opts)
}

// ScreenshotBinary is Screenshot returning the image bytes.
func (c *Client) ScreenshotBinary(ctx context.Context, req ScreenshotWebsiteRequest, opts *CallOptions) (*BinaryResult, error) {
	return c.doBinary(ctx, http.MethodPost, EndpointScreenshot, req, "binary", opts)
}

// URLToMarkdown converts a web page or document to Markdown.
func (c *Client) URLToMarkdown(ctx context.Context, req UrlToMarkdownRequest, opts *CallOptions) (*UrlToMarkdownResponse, error) {
	return doJSON[UrlToMarkdownResponse](c, ctx, http.MethodPost, EndpointMarkdown, req, "", opts)
}

// URLToJSON extracts structured data matching a JSON Schema from a web page.
func (c *Client) URLToJSON(ctx context.Context, req UrlToJsonRequest, opts *CallOptions) (*UrlToJsonResponse, error) {
	return doJSON[UrlToJsonResponse](c, ctx, http.MethodPost, EndpointExtract, req, "", opts)
}

// Transcribe transcribes or translates audio (AudioURL or AudioB64) with Whisper.
func (c *Client) Transcribe(ctx context.Context, req TranscribeAudioRequest, opts *CallOptions) (*TranscribeAudioResponse, error) {
	return doJSON[TranscribeAudioResponse](c, ctx, http.MethodPost, EndpointTranscribe, req, "json", opts)
}

// transcribeRawAccept picks the Accept header for raw transcription. The API falls back to the
// Accept header when response_format is unset and checks text/vtt before text/plain, so a combined
// Accept list would silently return VTT instead of plain text.
func transcribeRawAccept(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case string(TranscribeFormatSRT):
		return "application/x-subrip"
	case string(TranscribeFormatVTT):
		return "text/vtt"
	}
	return "text/plain"
}

// TranscribeRaw is Transcribe returning plain text, SRT or VTT per req.ResponseFormat (default text).
func (c *Client) TranscribeRaw(ctx context.Context, req TranscribeAudioRequest, opts *CallOptions) (*RawTextResult, error) {
	rawBody, err := encodeWithMode(req, "raw")
	if err != nil {
		return nil, err
	}
	format := ""
	if req.ResponseFormat != nil {
		format = *req.ResponseFormat
	}
	status, headers, raw, err := c.execute(ctx, http.MethodPost, EndpointTranscribe, rawBody, "application/json", transcribeRawAccept(format), opts)
	if err != nil {
		return nil, err
	}
	return decodeRawText(status, headers, raw)
}

// TranscribeFile uploads audio as multipart file; fields holds the other form fields.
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

// TranscribeFileRaw is TranscribeFile returning plain text, SRT or VTT per fields["response_format"].
func (c *Client) TranscribeFileRaw(ctx context.Context, fileBytes []byte, filename, contentType string, fields map[string]any, opts *CallOptions) (*RawTextResult, error) {
	ct, body, err := encodeMultipart("file", fileBytes, filename, contentType, fields, "raw")
	if err != nil {
		return nil, err
	}
	status, headers, raw, err := c.execute(ctx, http.MethodPost, EndpointTranscribe, body, ct, transcribeRawAccept(stringFieldValue(fields["response_format"])), opts)
	if err != nil {
		return nil, err
	}
	return decodeRawText(status, headers, raw)
}

// GenerateImage generates or edits an image with FLUX.2 and returns a signed URL.
func (c *Client) GenerateImage(ctx context.Context, req GenerateImageRequest, opts *CallOptions) (*GenerateImageResponse, error) {
	return doJSON[GenerateImageResponse](c, ctx, http.MethodPost, EndpointImageGenerate, req, "json", opts)
}

// GenerateImageBinary is GenerateImage returning the image bytes.
func (c *Client) GenerateImageBinary(ctx context.Context, req GenerateImageRequest, opts *CallOptions) (*BinaryResult, error) {
	return c.doBinary(ctx, http.MethodPost, EndpointImageGenerate, req, "binary", opts)
}

// GetWebhookSecret returns the Standard Webhooks signing secret used by ParseWebhookEvent.
func (c *Client) GetWebhookSecret(ctx context.Context) (*WebhookSecretResponse, error) {
	return doJSON[WebhookSecretResponse](c, ctx, http.MethodGet, EndpointWebhookSecret, nil, "", nil)
}

// RotateWebhookSecret replaces the webhook signing secret and returns the new one.
func (c *Client) RotateWebhookSecret(ctx context.Context) (*RotateWebhookSecretResponse, error) {
	return doJSON[RotateWebhookSecretResponse](c, ctx, http.MethodPost, EndpointWebhookSecretRotate, map[string]any{}, "", nil)
}

// TestWebhook sends a signed test event to webhookURL. The optional format is a WebhookFormat value.
func (c *Client) TestWebhook(ctx context.Context, webhookURL string, webhookFormat ...string) (*TestWebhookResponse, error) {
	payload := map[string]any{"webhook_url": webhookURL}
	if len(webhookFormat) > 0 && webhookFormat[0] != "" {
		payload["webhook_format"] = webhookFormat[0]
	}
	return doJSON[TestWebhookResponse](c, ctx, http.MethodPost, EndpointWebhookTest, payload, "", nil)
}

// ListWebhookDeliveries lists recent webhook delivery attempts (limit 1-100, default 25).
func (c *Client) ListWebhookDeliveries(ctx context.Context, limit int) (*ListWebhookDeliveriesResponse, error) {
	if limit < 1 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	return doJSON[ListWebhookDeliveriesResponse](c, ctx, http.MethodGet, fmt.Sprintf("%s?limit=%d", EndpointWebhookDeliveries, limit), nil, "", nil)
}
