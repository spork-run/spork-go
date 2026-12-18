// Code generated from OpenAPI 0.8.0 (fcf704e4e868). DO NOT EDIT.

package spork

const (
	APIVersion     = "0.8.0"
	DefaultBaseURL = "https://api.spork.run"
)

const (
	EndpointBalance = "/v1/balance"
	EndpointEstimate = "/v1/estimate"
	EndpointJobs = "/v1/jobs"
	EndpointUsage = "/v1/usage"
	EndpointBillingPacks = "/v1/billing/packs"
	EndpointBgRemove = "/v1/bg-remove"
	EndpointImage = "/v1/image"
	EndpointPDF = "/v1/pdf"
	EndpointScreenshot = "/v1/screenshot"
	EndpointMarkdown = "/v1/markdown"
	EndpointExtract = "/v1/extract"
	EndpointTranscribe = "/v1/transcribe"
	EndpointImageGenerate = "/v1/image-generate"
	EndpointWebhookSecret = "/v1/webhooks/secret"
	EndpointWebhookSecretRotate = "/v1/webhooks/secret/rotate"
	EndpointWebhookTest = "/v1/webhooks/test"
	EndpointWebhookDeliveries = "/v1/webhooks/deliveries"
)

type Tool string

const (
	ToolBgRemove Tool = "bg_remove"
	ToolImageTransform Tool = "image_transform"
	ToolHtmlToPdf Tool = "html_to_pdf"
	ToolScreenshot Tool = "screenshot"
	ToolUrlToMarkdown Tool = "url_to_markdown"
	ToolUrlToJson Tool = "url_to_json"
	ToolTranscribe Tool = "transcribe"
	ToolImageGenerate Tool = "image_generate"
)

type JobStatus string

const (
	JobStatusRunning JobStatus = "running"
	JobStatusSucceeded JobStatus = "succeeded"
	JobStatusFailed JobStatus = "failed"
	JobStatusExpired JobStatus = "expired"
)

type FluxModel string

const (
	FluxModelKlein4b FluxModel = "klein-4b"
	FluxModelKlein9b FluxModel = "klein-9b"
	FluxModelDev FluxModel = "dev"
)

type AspectRatio string

const (
	AspectRatioRatio1x1 AspectRatio = "1:1"
	AspectRatioRatio16x9 AspectRatio = "16:9"
	AspectRatioRatio9x16 AspectRatio = "9:16"
	AspectRatioRatio4x3 AspectRatio = "4:3"
	AspectRatioRatio3x4 AspectRatio = "3:4"
	AspectRatioRatio3x2 AspectRatio = "3:2"
	AspectRatioRatio2x3 AspectRatio = "2:3"
	AspectRatioRatio4x5 AspectRatio = "4:5"
	AspectRatioRatio5x4 AspectRatio = "5:4"
	AspectRatioRatio21x9 AspectRatio = "21:9"
)

type ImageResolution string

const (
	ImageResolutionStandard ImageResolution = "standard"
	ImageResolutionHd ImageResolution = "hd"
)

type ViewportPreset string

const (
	ViewportPresetDesktop ViewportPreset = "desktop"
	ViewportPresetTablet ViewportPreset = "tablet"
	ViewportPresetMobile ViewportPreset = "mobile"
)

type ImageFormat string

const (
	ImageFormatPng ImageFormat = "png"
	ImageFormatJpeg ImageFormat = "jpeg"
	ImageFormatWebp ImageFormat = "webp"
	ImageFormatAvif ImageFormat = "avif"
)

type ScreenshotType string

const (
	ScreenshotTypePng ScreenshotType = "png"
	ScreenshotTypeJpeg ScreenshotType = "jpeg"
	ScreenshotTypeWebp ScreenshotType = "webp"
)

type FitMode string

const (
	FitModeScaleDown FitMode = "scale-down"
	FitModeContain FitMode = "contain"
	FitModeCover FitMode = "cover"
	FitModeCrop FitMode = "crop"
	FitModePad FitMode = "pad"
	FitModeScaleUp FitMode = "scale-up"
)

type WatermarkPosition string

const (
	WatermarkPositionTopLeft WatermarkPosition = "top-left"
	WatermarkPositionTopRight WatermarkPosition = "top-right"
	WatermarkPositionBottomLeft WatermarkPosition = "bottom-left"
	WatermarkPositionBottomRight WatermarkPosition = "bottom-right"
	WatermarkPositionCenter WatermarkPosition = "center"
	WatermarkPositionTile WatermarkPosition = "tile"
)

type WaitUntil string

const (
	WaitUntilLoad WaitUntil = "load"
	WaitUntilDomcontentloaded WaitUntil = "domcontentloaded"
	WaitUntilNetworkidle0 WaitUntil = "networkidle0"
	WaitUntilNetworkidle2 WaitUntil = "networkidle2"
)

type MediaType string

const (
	MediaTypeScreen MediaType = "screen"
	MediaTypePrint MediaType = "print"
)

type MarkdownSource string

const (
	MarkdownSourceAuto MarkdownSource = "auto"
	MarkdownSourcePage MarkdownSource = "page"
	MarkdownSourceDocument MarkdownSource = "document"
)

type TranscribeTask string

const (
	TranscribeTaskTranscribe TranscribeTask = "transcribe"
	TranscribeTaskTranslate TranscribeTask = "translate"
)

type TranscribeTimestamps string

const (
	TranscribeTimestampsNone TranscribeTimestamps = "none"
	TranscribeTimestampsSegment TranscribeTimestamps = "segment"
	TranscribeTimestampsWord TranscribeTimestamps = "word"
)

type TranscribeFormat string

const (
	TranscribeFormatJson TranscribeFormat = "json"
	TranscribeFormatText TranscribeFormat = "text"
	TranscribeFormatSrt TranscribeFormat = "srt"
	TranscribeFormatVtt TranscribeFormat = "vtt"
)
