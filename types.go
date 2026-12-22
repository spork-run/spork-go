// Code generated from OpenAPI 0.8.0 (071b9ec9fb9e). DO NOT EDIT.

package spork

// Ptr returns a pointer to v for optional request fields.
func Ptr[T any](v T) *T { return &v }

type RemoveBackgroundRequest struct {
	ImageURL *string `json:"image_url,omitempty"`
	Format *string `json:"format,omitempty"`
	Width *int64 `json:"width,omitempty"`
	Height *int64 `json:"height,omitempty"`
	Fit *string `json:"fit,omitempty"`
	Quality *int64 `json:"quality,omitempty"`
	BgColor *string `json:"bg_color,omitempty"`
	BgImageURL *string `json:"bg_image_url,omitempty"`
	Crop *bool `json:"crop,omitempty"`
	CropMargin any `json:"crop_margin,omitempty"`
	Size *string `json:"size,omitempty"`
	Channels *string `json:"channels,omitempty"`
	Type *string `json:"type,omitempty"`
	TypeLevel *string `json:"type_level,omitempty"`
	Semitransparency *bool `json:"semitransparency,omitempty"`
	AddShadow *bool `json:"add_shadow,omitempty"`
	ShadowType *string `json:"shadow_type,omitempty"`
	ShadowOpacity any `json:"shadow_opacity,omitempty"`
	Roi *string `json:"roi,omitempty"`
	Scale *string `json:"scale,omitempty"`
	Position *string `json:"position,omitempty"`
	ImageFileB64 *string `json:"image_file_b64,omitempty"`
	Store *bool `json:"store,omitempty"`
	WebhookURL *string `json:"webhook_url,omitempty"`
	WebhookFormat *string `json:"webhook_format,omitempty"`
}

type RemoveBackgroundResponse struct {
	JobID string `json:"job_id"`
	Status string `json:"status"`
	IdempotentReplay bool `json:"idempotent_replay"`
	URL *string `json:"url"`
	ExpiresAt *string `json:"expires_at"`
	ContentType string `json:"content_type"`
	OutputBytes int64 `json:"output_bytes"`
	// FormatFallback is true when the image came back in a different format from the one requested; see the content type.
	FormatFallback bool `json:"format_fallback,omitempty"`
	CreditsUsed int64 `json:"credits_used"`
	BalanceRemaining int64 `json:"balance_remaining"`
	LatencyMs int64 `json:"latency_ms"`
}

type TransformImageRequest struct {
	ImageURL *string `json:"image_url,omitempty"`
	Width *int64 `json:"width,omitempty"`
	Height *int64 `json:"height,omitempty"`
	Fit *string `json:"fit,omitempty"`
	Format *string `json:"format,omitempty"`
	Quality *int64 `json:"quality,omitempty"`
	Background *string `json:"background,omitempty"`
	Rotate *int64 `json:"rotate,omitempty"`
	Blur *int64 `json:"blur,omitempty"`
	Sharpen *float64 `json:"sharpen,omitempty"`
	Upscale *bool `json:"upscale,omitempty"`
	WatermarkURL *string `json:"watermark_url,omitempty"`
	WatermarkPosition *string `json:"watermark_position,omitempty"`
	WatermarkOpacity *float64 `json:"watermark_opacity,omitempty"`
	WatermarkWidth *int64 `json:"watermark_width,omitempty"`
	WatermarkPadding *int64 `json:"watermark_padding,omitempty"`
	ImageFileB64 *string `json:"image_file_b64,omitempty"`
	Store *bool `json:"store,omitempty"`
	WebhookURL *string `json:"webhook_url,omitempty"`
	WebhookFormat *string `json:"webhook_format,omitempty"`
}

type TransformImageResponse struct {
	JobID string `json:"job_id"`
	Status string `json:"status"`
	IdempotentReplay bool `json:"idempotent_replay"`
	URL *string `json:"url"`
	ExpiresAt *string `json:"expires_at"`
	ContentType string `json:"content_type"`
	OutputBytes int64 `json:"output_bytes"`
	// FormatFallback is true when the image came back in a different format from the one requested; see the content type.
	FormatFallback bool `json:"format_fallback,omitempty"`
	CreditsUsed int64 `json:"credits_used"`
	BalanceRemaining int64 `json:"balance_remaining"`
	LatencyMs int64 `json:"latency_ms"`
}

type HtmlToPdfRequest struct {
	URL *string `json:"url,omitempty"`
	HTML *string `json:"html,omitempty"`
	Format *string `json:"format,omitempty"`
	Landscape *bool `json:"landscape,omitempty"`
	PrintBackground *bool `json:"print_background,omitempty"`
	WaitUntil *string `json:"wait_until,omitempty"`
	BlockBanners *bool `json:"block_banners,omitempty"`
	Margin map[string]any `json:"margin,omitempty"`
	Scale *float64 `json:"scale,omitempty"`
	PageRanges *string `json:"page_ranges,omitempty"`
	Width *string `json:"width,omitempty"`
	Height *string `json:"height,omitempty"`
	HeaderHTML *string `json:"header_html,omitempty"`
	FooterHTML *string `json:"footer_html,omitempty"`
	PreferCSSPageSize *bool `json:"prefer_css_page_size,omitempty"`
	Media *string `json:"media,omitempty"`
	WaitForSelector *string `json:"wait_for_selector,omitempty"`
	DelayMs *int64 `json:"delay_ms,omitempty"`
	TimeoutMs *int64 `json:"timeout_ms,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Cookies []map[string]any `json:"cookies,omitempty"`
	BasicAuth map[string]any `json:"basic_auth,omitempty"`
	UserAgent *string `json:"user_agent,omitempty"`
	HideSelectors []string `json:"hide_selectors,omitempty"`
	CSS *string `json:"css,omitempty"`
	BlockAds *bool `json:"block_ads,omitempty"`
	Store *bool `json:"store,omitempty"`
	WebhookURL *string `json:"webhook_url,omitempty"`
	WebhookFormat *string `json:"webhook_format,omitempty"`
}

type HtmlToPdfResponse struct {
	JobID string `json:"job_id"`
	Status string `json:"status"`
	IdempotentReplay bool `json:"idempotent_replay"`
	URL *string `json:"url"`
	ExpiresAt *string `json:"expires_at"`
	ContentType string `json:"content_type"`
	OutputBytes int64 `json:"output_bytes"`
	// PartialLoad is true when the page was still loading at the wait limit, so late content may be missing.
	PartialLoad bool `json:"partial_load,omitempty"`
	CreditsUsed int64 `json:"credits_used"`
	BalanceRemaining int64 `json:"balance_remaining"`
	LatencyMs int64 `json:"latency_ms"`
}

type ScreenshotWebsiteRequest struct {
	URL *string `json:"url,omitempty"`
	HTML *string `json:"html,omitempty"`
	FullPage *bool `json:"full_page,omitempty"`
	ViewportPreset *string `json:"viewport_preset,omitempty"`
	Width *int64 `json:"width,omitempty"`
	Height *int64 `json:"height,omitempty"`
	DeviceScaleFactor *int64 `json:"device_scale_factor,omitempty"`
	OmitBackground *bool `json:"omit_background,omitempty"`
	BlockBanners *bool `json:"block_banners,omitempty"`
	WaitUntil *string `json:"wait_until,omitempty"`
	Quality *int64 `json:"quality,omitempty"`
	Type *string `json:"type,omitempty"`
	Selector *string `json:"selector,omitempty"`
	Clip map[string]any `json:"clip,omitempty"`
	ScrollPage *bool `json:"scroll_page,omitempty"`
	Media *string `json:"media,omitempty"`
	WaitForSelector *string `json:"wait_for_selector,omitempty"`
	DelayMs *int64 `json:"delay_ms,omitempty"`
	TimeoutMs *int64 `json:"timeout_ms,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Cookies []map[string]any `json:"cookies,omitempty"`
	BasicAuth map[string]any `json:"basic_auth,omitempty"`
	UserAgent *string `json:"user_agent,omitempty"`
	HideSelectors []string `json:"hide_selectors,omitempty"`
	CSS *string `json:"css,omitempty"`
	BlockAds *bool `json:"block_ads,omitempty"`
	Store *bool `json:"store,omitempty"`
	WebhookURL *string `json:"webhook_url,omitempty"`
	WebhookFormat *string `json:"webhook_format,omitempty"`
}

type ScreenshotWebsiteResponse struct {
	JobID string `json:"job_id"`
	Status string `json:"status"`
	IdempotentReplay bool `json:"idempotent_replay"`
	URL *string `json:"url"`
	ExpiresAt *string `json:"expires_at"`
	ContentType string `json:"content_type"`
	OutputBytes int64 `json:"output_bytes"`
	// PartialLoad is true when the page was still loading at the wait limit, so late content may be missing.
	PartialLoad bool `json:"partial_load,omitempty"`
	CreditsUsed int64 `json:"credits_used"`
	BalanceRemaining int64 `json:"balance_remaining"`
	LatencyMs int64 `json:"latency_ms"`
}

type UrlToMarkdownRequest struct {
	URL string `json:"url"`
	Source *string `json:"source,omitempty"`
	OnlyMainContent *bool `json:"only_main_content,omitempty"`
	WaitForSelector *string `json:"wait_for_selector,omitempty"`
	DelayMs *int64 `json:"delay_ms,omitempty"`
	TimeoutMs *int64 `json:"timeout_ms,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Cookies []map[string]any `json:"cookies,omitempty"`
	BasicAuth map[string]any `json:"basic_auth,omitempty"`
	UserAgent *string `json:"user_agent,omitempty"`
	HideSelectors []string `json:"hide_selectors,omitempty"`
	CSS *string `json:"css,omitempty"`
	BlockAds *bool `json:"block_ads,omitempty"`
	Store *bool `json:"store,omitempty"`
	WebhookURL *string `json:"webhook_url,omitempty"`
	WebhookFormat *string `json:"webhook_format,omitempty"`
}

type UrlToMarkdownResponse struct {
	JobID string `json:"job_id"`
	Status string `json:"status"`
	IdempotentReplay bool `json:"idempotent_replay"`
	Markdown string `json:"markdown"`
	URL *string `json:"url"`
	ExpiresAt *string `json:"expires_at"`
	// PartialLoad is true when the page was still loading at the wait limit, so late content may be missing.
	PartialLoad bool `json:"partial_load,omitempty"`
	// HTTPStatus is the HTTP status the page answered with, when the browser reported one.
	HTTPStatus *int64 `json:"http_status,omitempty"`
	CreditsUsed int64 `json:"credits_used"`
	BalanceRemaining int64 `json:"balance_remaining"`
	LatencyMs int64 `json:"latency_ms"`
}

type UrlToJsonRequest struct {
	URL string `json:"url"`
	Schema map[string]any `json:"schema"`
	Instructions *string `json:"instructions,omitempty"`
	WaitForSelector *string `json:"wait_for_selector,omitempty"`
	DelayMs *int64 `json:"delay_ms,omitempty"`
	TimeoutMs *int64 `json:"timeout_ms,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Cookies []map[string]any `json:"cookies,omitempty"`
	BasicAuth map[string]any `json:"basic_auth,omitempty"`
	UserAgent *string `json:"user_agent,omitempty"`
	HideSelectors []string `json:"hide_selectors,omitempty"`
	CSS *string `json:"css,omitempty"`
	BlockAds *bool `json:"block_ads,omitempty"`
	Store *bool `json:"store,omitempty"`
	WebhookURL *string `json:"webhook_url,omitempty"`
	WebhookFormat *string `json:"webhook_format,omitempty"`
}

type UrlToJsonResponse struct {
	JobID string `json:"job_id"`
	Status string `json:"status"`
	IdempotentReplay bool `json:"idempotent_replay"`
	Data map[string]any `json:"data"`
	URL *string `json:"url"`
	ExpiresAt *string `json:"expires_at"`
	// PartialLoad is true when the page was still loading at the wait limit, so late content may be missing.
	PartialLoad bool `json:"partial_load,omitempty"`
	// HTTPStatus is the HTTP status the page answered with, when the browser reported one.
	HTTPStatus *int64 `json:"http_status,omitempty"`
	CreditsUsed int64 `json:"credits_used"`
	BalanceRemaining int64 `json:"balance_remaining"`
	LatencyMs int64 `json:"latency_ms"`
}

type TranscribeAudioRequest struct {
	AudioURL *string `json:"audio_url,omitempty"`
	Language *string `json:"language,omitempty"`
	Task *string `json:"task,omitempty"`
	VadFilter *bool `json:"vad_filter,omitempty"`
	Timestamps *string `json:"timestamps,omitempty"`
	ResponseFormat *string `json:"response_format,omitempty"`
	Prompt *string `json:"prompt,omitempty"`
	Prefix *string `json:"prefix,omitempty"`
	TimestampOffsetSeconds *float64 `json:"timestamp_offset_seconds,omitempty"`
	AudioB64 *string `json:"audio_b64,omitempty"`
	Response *string `json:"response,omitempty"`
	Store *bool `json:"store,omitempty"`
	WebhookURL *string `json:"webhook_url,omitempty"`
	WebhookFormat *string `json:"webhook_format,omitempty"`
}

type TranscribeAudioResponse struct {
	JobID string `json:"job_id"`
	Status string `json:"status"`
	IdempotentReplay bool `json:"idempotent_replay"`
	Text string `json:"text"`
	Format *string `json:"format,omitempty"`
	SRT *string `json:"srt,omitempty"`
	VTT *string `json:"vtt,omitempty"`
	Segments []map[string]any `json:"segments,omitempty"`
	Words []map[string]any `json:"words,omitempty"`
	DurationSeconds float64 `json:"duration_seconds"`
	Language *string `json:"language"`
	URL *string `json:"url"`
	ExpiresAt *string `json:"expires_at"`
	CreditsUsed int64 `json:"credits_used"`
	BalanceRemaining int64 `json:"balance_remaining"`
	LatencyMs int64 `json:"latency_ms"`
}

type GenerateImageRequest struct {
	Prompt string `json:"prompt"`
	Model *string `json:"model,omitempty"`
	AspectRatio *string `json:"aspect_ratio,omitempty"`
	Resolution *string `json:"resolution,omitempty"`
	Width *int64 `json:"width,omitempty"`
	Height *int64 `json:"height,omitempty"`
	TransparentBackground *bool `json:"transparent_background,omitempty"`
	Steps *int64 `json:"steps,omitempty"`
	Seed *int64 `json:"seed,omitempty"`
	ReferenceImageURLs []string `json:"reference_image_urls,omitempty"`
	Store *bool `json:"store,omitempty"`
	WebhookURL *string `json:"webhook_url,omitempty"`
	WebhookFormat *string `json:"webhook_format,omitempty"`
}

type GenerateImageResponse struct {
	JobID string `json:"job_id"`
	Status string `json:"status"`
	IdempotentReplay bool `json:"idempotent_replay"`
	URL *string `json:"url"`
	ExpiresAt *string `json:"expires_at"`
	ContentType string `json:"content_type"`
	OutputBytes int64 `json:"output_bytes"`
	CreditsUsed int64 `json:"credits_used"`
	BalanceRemaining int64 `json:"balance_remaining"`
	LatencyMs int64 `json:"latency_ms"`
	Model string `json:"model"`
	Width *int64 `json:"width,omitempty"`
	Height *int64 `json:"height,omitempty"`
	AspectRatio *string `json:"aspect_ratio,omitempty"`
	Seed *int64 `json:"seed,omitempty"`
	TransparentBackground *bool `json:"transparent_background,omitempty"`
}

type EstimateCostRequest struct {
	Tool *string `json:"tool,omitempty"`
	Quantity *int64 `json:"quantity,omitempty"`
	Items []map[string]any `json:"items,omitempty"`
	Model *string `json:"model,omitempty"`
	FullPage *bool `json:"full_page,omitempty"`
	DurationSeconds *float64 `json:"duration_seconds,omitempty"`
	Width *int64 `json:"width,omitempty"`
	Height *int64 `json:"height,omitempty"`
	AspectRatio *string `json:"aspect_ratio,omitempty"`
	Resolution *string `json:"resolution,omitempty"`
	TransparentBackground *bool `json:"transparent_background,omitempty"`
	Steps *int64 `json:"steps,omitempty"`
	ReferenceImages *int64 `json:"reference_images,omitempty"`
}

type EstimateCostResponse struct {
	Tool *string `json:"tool,omitempty"`
	Variant *string `json:"variant,omitempty"`
	Quantity *int64 `json:"quantity,omitempty"`
	UnitCredits *int64 `json:"unit_credits,omitempty"`
	Credits int64 `json:"credits"`
	USD float64 `json:"usd"`
	Items []map[string]any `json:"items,omitempty"`
	RecommendedPack map[string]any `json:"recommended_pack"`
	CoveredByCurrentBalance *bool `json:"covered_by_current_balance,omitempty"`
	BalanceCredits *int64 `json:"balance_credits,omitempty"`
}

type GetBalanceResponse struct {
	AccountID string `json:"account_id"`
	Tier string `json:"tier"`
	BalanceCredits int64 `json:"balance_credits"`
	MonthlyCredits int64 `json:"monthly_credits"`
	TotalAvailableCredits int64 `json:"total_available_credits"`
	ReservedCredits int64 `json:"reserved_credits"`
	CreditsExpiresAt *string `json:"credits_expires_at"`
	USDValue float64 `json:"usd_value"`
	MaxCreditsPerCall *int64 `json:"max_credits_per_call"`
	DailyCreditLimit *int64 `json:"daily_credit_limit"`
	AllowedTools []string `json:"allowed_tools,omitempty"`
	Scopes []string `json:"scopes"`
	Limits map[string]any `json:"limits,omitempty"`
}

type ListJobsResponse struct {
	Jobs []map[string]any `json:"jobs"`
	NextCursor *string `json:"next_cursor,omitempty"`
}

type GetJobResponse struct {
	JobID string `json:"job_id"`
	Tool string `json:"tool"`
	Variant *string `json:"variant"`
	Status string `json:"status"`
	IdempotentReplay *bool `json:"idempotent_replay,omitempty"`
	URL *string `json:"url,omitempty"`
	ExpiresAt *string `json:"expires_at,omitempty"`
	ContentType *string `json:"content_type,omitempty"`
	OutputBytes *int64 `json:"output_bytes,omitempty"`
	CreditsUsed int64 `json:"credits_used"`
	BalanceRemaining *int64 `json:"balance_remaining,omitempty"`
	LatencyMs *int64 `json:"latency_ms,omitempty"`
	ErrorCode *string `json:"error_code,omitempty"`
	ErrorMessage *string `json:"error_message,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
	CreatedAt *string `json:"created_at,omitempty"`
	CompletedAt *string `json:"completed_at,omitempty"`
}

type PurgeJobResponse struct {
	Purged bool `json:"purged"`
	JobID string `json:"job_id"`
	R2Deleted bool `json:"r2_deleted"`
}

type UsageResponse struct {
	WindowDays int64 `json:"window_days"`
	TotalJobs int64 `json:"total_jobs"`
	SucceededJobs int64 `json:"succeeded_jobs"`
	FailedJobs int64 `json:"failed_jobs"`
	TotalCreditsSpent int64 `json:"total_credits_spent"`
	ByTool []map[string]any `json:"by_tool"`
	ByDay []map[string]any `json:"by_day,omitempty"`
	RecentLedger []map[string]any `json:"recent_ledger"`
}

type BillingPacksResponse struct {
	CreditUSDValue float64 `json:"credit_usd_value"`
	SandboxFreeCredits int64 `json:"sandbox_free_credits"`
	FreeTrialCredits int64 `json:"free_trial_credits"`
	CreditExpiryDays int64 `json:"credit_expiry_days"`
	FreeTrialExpiryDays int64 `json:"free_trial_expiry_days"`
	ToolPrices map[string]any `json:"tool_prices"`
	Packs []map[string]any `json:"packs"`
	Subscriptions []map[string]any `json:"subscriptions"`
}

type WebhookSecretResponse struct {
	WebhookSigningSecret string `json:"webhook_signing_secret"`
}

type RotateWebhookSecretResponse struct {
	WebhookSigningSecret string `json:"webhook_signing_secret"`
	Rotated bool `json:"rotated"`
}

type TestWebhookResponse struct {
	DeliveryID string `json:"delivery_id"`
	Delivered bool `json:"delivered"`
	Format string `json:"format,omitempty"`
	Attempts int64 `json:"attempts"`
	HTTPStatus *int64 `json:"http_status"`
	LatencyMs int64 `json:"latency_ms"`
	ErrorMessage *string `json:"error_message"`
}

type ListWebhookDeliveriesResponse struct {
	Deliveries []map[string]any `json:"deliveries"`
}
