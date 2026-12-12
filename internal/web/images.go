package web

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"m365-copilot2api/internal/auth"
	"m365-copilot2api/internal/chathub"
	"m365-copilot2api/internal/outbound"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	designerAppServiceScope  = "https://designerappservice.officeapps.live.com/.default"
	maxGeneratedImageBytes   = 20 << 20
	maxImageEditRequestBytes = maxGeneratedImageBytes + (2 << 20)
	generatedImageTTL        = 15 * time.Minute
	maxGeneratedImages       = 128
)

type generatedImage struct {
	Data        []byte
	ContentType string
	ExpiresAt   time.Time
}

// errImageNoResource marks an upstream turn that produced no image; the
// account is retried on another tenant.
var errImageNoResource = errors.New("upstream returned no image resource")

const imageGenerationUnsupportedMsg = "image generation is not supported (当前不支持生图功能)"

const imageGenDisabledPromptRule = "IMAGE GENERATION RULE: Image generation is disabled and unsupported on this gateway (当前不支持生图功能). Do NOT invoke or wait on any image-generation tool. If the user directly asks to generate, draw, or create an image file (not writing code/HTML/SVG), immediately reply in plain text that image generation is not supported."

func applyDisabledImageGenRule(prompt string) string {
	if imageGenerationEnabled() || strings.Contains(prompt, "IMAGE GENERATION RULE:") {
		return prompt
	}
	if strings.HasPrefix(prompt, "[system]\n") {
		return "[system]\n" + imageGenDisabledPromptRule + "\n" + strings.TrimPrefix(prompt, "[system]\n")
	}
	return prompt + "\n" + imageGenDisabledPromptRule
}

var (
	codexWrapperBlockRe = regexp.MustCompile(`(?is)<(?:environment_context|permissions\s+instructions|collaboration_mode|user_instructions|instructions|skill|turn_aborted)>\s*[\s\S]*?</(?:environment_context|permissions\s+instructions|collaboration_mode|user_instructions|instructions|skill|turn_aborted)>`)
	codexAgentsHeaderRe = regexp.MustCompile(`(?im)^#\s*AGENTS\.md instructions[^\n]*\n*`)

	imageGenPromptCodeOrDiagramGuardRe = regexp.MustCompile(`(?i)(?:` +
		`https?://|` +
		"`|=>|::|</|//|/\\*|#include|\\{|\\}|\\[|\\]|" +
		`\b(?:code|script|program|function|func|class|method|api|sdk|cli|html|css|svg|canvas|webgl|three\.js|matplotlib|pillow|pil|opencv|cv2|ffmpeg|imagemagick|mermaid|graphviz|plantuml|ascii|echarts|chart|plot|diagram|flowchart|topology|mindmap|mind\s*map|erd|uml|d2|excalidraw|react|vue|python|golang|rust|typescript|javascript|node|java|c\+\+|php|bash|powershell|sql|json|xml|yaml|markdown|dockerfile|nginx|cloudflare|worker|workers|base64|qr|qrcode|barcode|prompt|upload|gallery|carousel|cropper|resizer|converter|classifier|widget|placeholder|table|form|button|modal|wireframe|mockup|layout|interface|architecture|sequence|howto|how\s+to|why|explain|describe|ocr|extract|parse|compress|resize|crop|proof|math|geometry)\b|` +
		`代码|脚本|程序|函数|方法|接口|组件|控件|网页|前端|后端|页面|网页端|源码|源代码|算法|模块|插件|命令行|终端|` +
		`报错|错误|bug|测试|调试|实现|编写|开发|重构|优化|修复|部署|配置|教程|原理|概念|区别|介绍|总结|解释|分析|证明|推导|几何|公式|数学|方程|结论|注意力|` +
		`提示词|关键词|描述词|文案|文章|小说|故事|怎么做|怎么实现|如何实现|为什么|怎样|` +
		`流程图|架构图|时序图|拓扑图|思维导图|脑图|泳道图|状态图|类图|用例图|部署图|组件图|关系图|结构图|原理图|电路图|原型图|线框图|甘特图|图表|折线图|柱状图|饼图|散点图|雷达图|热力图|函数图|曲线图|示意图|框图|数据流图|er图|字符画|矢量|` +
		`表格|界面|窗口|弹窗|表单|按钮|导航|菜单|卡片|列表|进度条|分割线|边框|布局|上传|下载|压缩|裁剪|缩放|转换|解析|识别|读取|提取|查看|翻译|水印|二维码|条形码|相册|画廊|轮播|工具|网站|应用|服务|系统|项目|工程|框架|机器人` +
		`)`)

	enNonImageObjectGuardRe = regexp.MustCompile(`(?i)\b(?:line|lines|circle|circles|square|squares|rectangle|rectangles|triangle|triangles|polygon|arrow|arrows|grid|axis|axes|curve|shape|tree|map|card|cards|box|boxes|border|borders|step|conclusion|attention|contrast|comparison)\b`)

	zhDirectImageGenRe = regexp.MustCompile(`(?:` +
		`^(?:请|麻烦|请帮我|帮我|帮忙|给我|替我|能否|能不能|可以|可否|试着|立即|直接)?(?:用\s*(?:ai|AI|人工智能|模型|flux|dall-e|midjourney)\s*)?(?:生成图片|生成图像|文生图|图生图|ai生图|生图|画图|画画|来张图|来一张图|出一张图|做一张图)(?:$|[\s:：，,。!！?？])|` +
		`(?:请|帮我|给我|麻烦|用\s*(?:ai|AI|模型|flux|dall-e|midjourney)\s*)?(?:生成|创建|绘制|画|绘|产出|创作|制作)(?:一下|出|成|一个|一张|一幅|一帧|一版|几张|两张|个|张|幅)?[^。\n]{0,40}?(?:图片|图像|照片|相片|图画|画作|插画|插图|壁纸|头像|海报|写真|风景图|风景照|简笔画|像素画|动漫图|概念图|效果图|封面图|油画|水彩画|素描画|山水画)(?:$|[\s:：，,。!！?？])|` +
		`^(?:请|麻烦|请帮我|帮我|帮忙|给我|试着)?(?:画|绘制)一?[张幅只条个朵棵座辆架颗片把顶双][^\n]{1,40}$|` +
		`^(?:你|你们|现在|当前|这里)?(?:能|可以|支持)(?:直接)?(?:生成图片|生成图像|生图|画图|画画)(?:功能)?(?:吗|么)[?？]?$` +
		`)`)

	mediaDirectImageGenRe = regexp.MustCompile(`(?i)(?:生成图片|生成图像|文生图|图生图|ai生图|生图|重绘|改图|generat\w*\s+(?:an?\s+)?(?:image|picture|photo)|redraw|restyle|text[- ]to[- ]image|image[- ]to[- ]image)`)

	enDirectImageGenRe = regexp.MustCompile(`(?i)^(?:please\s+|can\s+you\s+|could\s+you\s+|help\s+me\s+|i\s+want\s+(?:you\s+)?to\s+|help\s+to\s+)?(?:(?:generate|create|draw|paint|sketch|render|make|produce)(?:\s+me)?\s+(?:an?\s+|the\s+|some\s+|another\s+|new\s+)?(?:ai\s+)?(?:image|images|picture|pictures|photo|photos|photograph|illustration|artwork|painting|portrait|wallpaper|poster|avatar|drawing|graphic|scene)(?:s)?(?:\s+(?:of|with|about|showing|for|depicting|in)\b|[\s.!?,:;]|$)|(?:text[- ]to[- ]image|txt2img|img2img)(?:$|[\s:：,.]))`)

	enBareDrawImageGenRe = regexp.MustCompile(`(?i)^(?:please\s+|can\s+you\s+|could\s+you\s+|help\s+me\s+)?(?:draw|paint|sketch)(?:\s+me)?\s+(?:an?\s+)?[^\n]{1,60}$`)

	jaDirectImageGenRe = regexp.MustCompile(`(?:画像|イラスト|写真|絵)(?:を|の)?(?:生成|作成|描いて|書いて|作って|出力)`)
)

func stripCodexHarnessWrappers(text string) string {
	cleaned := codexWrapperBlockRe.ReplaceAllString(text, "\n")
	if strings.Contains(text, "<INSTRUCTIONS>") || strings.Contains(text, "<environment_context>") {
		cleaned = codexAgentsHeaderRe.ReplaceAllString(cleaned, "\n")
	}
	return strings.TrimSpace(cleaned)
}

func extractLatestActiveUserTurn(messages []oaiMsg) (string, bool, bool) {
	for i := len(messages) - 1; i >= 0; i-- {
		role := strings.ToLower(strings.TrimSpace(messages[i].Role))
		if role == "" {
			role = "user"
		}
		if role == "system" || role == "developer" {
			continue
		}
		if role != "user" || len(messages[i].ToolCalls) > 0 {
			return "", false, false
		}
		txt, files := parseContent(messages[i].Content)
		cleaned := stripCodexHarnessWrappers(txt)
		if cleaned == "" && len(files) == 0 {
			continue
		}
		return cleaned, len(files) > 0, true
	}
	return "", false, false
}

func countNonEmptyLines(text string) int {
	n := 0
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

func hasDirectDisabledImageGenIntent(text string, hasMedia bool) bool {
	if text == "" || utf8.RuneCountInString(text) > 220 || countNonEmptyLines(text) > 4 {
		return false
	}
	if imageGenPromptCodeOrDiagramGuardRe.MatchString(text) {
		return false
	}
	if hasMedia {
		return mediaDirectImageGenRe.MatchString(text)
	}
	if zhDirectImageGenRe.MatchString(text) || enDirectImageGenRe.MatchString(text) || jaDirectImageGenRe.MatchString(text) {
		return true
	}
	return enBareDrawImageGenRe.MatchString(text) && !enNonImageObjectGuardRe.MatchString(text)
}

// disabledImageGenerationAnswer short-circuits unmistakable direct image-generation
// prompts locally when M365_ENABLE_IMAGE_GENERATION is false, avoiding multi-minute
// upstream timeouts on clients (such as Codex CLI) that call chat/responses endpoints.
func disabledImageGenerationAnswer(messages []oaiMsg) (string, bool) {
	if imageGenerationEnabled() {
		return "", false
	}
	text, hasMedia, ok := extractLatestActiveUserTurn(messages)
	if !ok || !hasDirectDisabledImageGenIntent(text, hasMedia) {
		return "", false
	}
	if containsJapaneseKana(text) {
		return "現在、画像生成機能には対応していません。", true
	}
	if strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		return "当前不支持生图功能（已停用图片生成模型）。", true
	}
	return "Image generation is not supported on this gateway.", true
}

// imageGenerationEnabled is opt-in and disabled by default because standard
// M365 Starter accounts lack upstream GraphicArt/Designer image entitlement.
// When false, image endpoints fail fast without hitting upstream ChatHub.
func imageGenerationEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("M365_ENABLE_IMAGE_GENERATION"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

type imageGenerationRequest struct {
	Prompt         string               `json:"prompt"`
	N              int                  `json:"n"`
	Size           string               `json:"size"`
	ResponseFormat string               `json:"response_format"`
	Model          string               `json:"model"`
	AccountID      string               `json:"accountId"`
	User           string               `json:"user"`
	Operation      string               `json:"operation,omitempty"`
	Attachments    []chathub.Attachment `json:"attachments,omitempty"`
}

// imageModelRejectionMessage returns a user-facing error when a chat/responses/messages
// request specifies an image-generation model.
func imageModelRejectionMessage(model, endpoint string) (string, bool) {
	if !isUnsupportedImageModel(model) {
		return "", false
	}
	if !imageGenerationEnabled() {
		return imageGenerationUnsupportedMsg, true
	}
	return "image model must use /v1/images/generations, not " + endpoint, true
}

func decodeImageGenerationRequest(w http.ResponseWriter, r *http.Request) (imageGenerationRequest, bool) {
	if r.Method != http.MethodPost {
		writeOpenAIError(w, http.StatusMethodNotAllowed, "invalid_request_error", "method not allowed")
		return imageGenerationRequest{}, false
	}
	var b imageGenerationRequest
	r.Body = http.MaxBytesReader(w, r.Body, maxImageEditRequestBytes)
	if json.NewDecoder(r.Body).Decode(&b) != nil || strings.TrimSpace(b.Prompt) == "" {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "prompt is required")
		return imageGenerationRequest{}, false
	}
	if !imageGenerationEnabled() {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", imageGenerationUnsupportedMsg)
		return imageGenerationRequest{}, false
	}
	return b, true
}

func (s *Server) imageGenerations(w http.ResponseWriter, r *http.Request) {
	startedAt := time.Now()
	b, ok := decodeImageGenerationRequest(w, r)
	if !ok {
		return
	}
	if b.N <= 0 {
		b.N = 1
	}
	if b.N > 10 {
		writeOpenAIError(w, 400, "invalid_request_error", "n must be between 1 and 10")
		return
	}
	format := strings.ToLower(strings.TrimSpace(b.ResponseFormat))
	if format == "" {
		format = "url"
	}
	if format != "url" && format != "b64_json" {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "response_format must be url or b64_json")
		return
	}
	// Only the advertised image models may drive the Flux graphic-art pipeline;
	// a chat model here would otherwise be silently accepted and embedded in
	// the prompt (issue: images endpoint must honor the model).
	if b.Model != "" && !isImageModel(b.Model) && !isKnownImageModelID(b.Model) {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "model "+b.Model+" does not support image generation; use flux-3 or flux-4")
		return
	}
	explicitAccount := strings.TrimSpace(b.AccountID) != ""
	requestedAccount := firstNonEmpty(b.AccountID, b.User)
	acc, err := s.resolveAccountCtx(r.Context(), requestedAccount)
	if err != nil && !explicitAccount && requestedAccount != "" {
		// The account came from the OpenAI `user` field rather than an explicit
		// accountId; if it is unusable, fall back to a healthy account instead of
		// failing every image request.
		log.Printf("[account-route] image account %q unusable, re-routing: %v", requestedAccount, err)
		acc, err = s.resolveAccountCtx(r.Context(), "")
	}
	if err != nil {
		writeUpstreamError(w, err)
		return
	}
	if acc.OID == "" || acc.TID == "" {
		acc.OID, acc.TID = extractOIDTID(acc.AccessToken)
	}
	if acc.OID == "" || acc.TID == "" {
		writeOpenAIError(w, 400, "invalid_request_error", "account missing oid/tid — re-login with PKCE")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(s.settings.get().ImageTimeoutSeconds)*time.Second)
	defer cancel()
	size := b.Size
	if size == "" {
		size = "1024x1024"
	}
	// The image pipeline is the upstream Flux graphic-art flow
	// (GenerateGraphicArt events with pollUrl/document.ashx resources),
	// not a language-model alias. The prompt is forwarded as-is.
	model := firstNonEmpty(b.Model, "flux-3")
	endpoint := "/v1/images/generations"
	prompt := fmt.Sprintf("Generate an image. Size: %s. Model: %s. Description: %s", size, model, b.Prompt)
	if b.Operation == "edit" {
		if len(b.Attachments) == 0 {
			writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "image is required")
			return
		}
		endpoint = "/v1/images/edits"
		prompt = fmt.Sprintf("Edit the first attached image. Size: %s. Model: %s. Instructions: %s. Preserve everything not requested to change.", size, model, b.Prompt)
	}
	genReq := chathub.Request{Text: prompt, Tone: "magic", Attachments: b.Attachments, LicenseType: s.settings.get().LicenseType, Scenario: s.settings.get().Scenario, FeatureFlags: s.featureFlags()}
	// Flux entitlement is per tenant account: some accounts answer the graphic-art
	// flow with an empty completion ("the requested model may be unavailable for
	// this tenant") while every other account renders normally. Without failover
	// one bad account makes image generation look broken account-pool-wide.
	var res chathub.Result
	triedAccounts := map[string]bool{acc.ID: true}
	acceptImages := func(r chathub.Result) chathub.Result {
		if len(r.Images) == 0 {
			if urls := extractImageURLs(r.RawResult); len(urls) > 0 {
				r.Images = urls
			}
		}
		if len(r.Images) == 0 {
			if urls := extractImageURLs(r.Text); len(urls) > 0 {
				r.Images = urls
			}
		}
		return r
	}
	var genErr error
	// Cover the whole pool: entitlement is per tenant and the healthy-looking
	// accounts that lack the graphic-art tone fail fast, so a 3-account cap
	// gives up before reaching one that works.
	for attempt := 0; attempt < 8; attempt++ {
		res, genErr = s.chatWithAccount(ctx, acc.ID, chathub.Account{AccessToken: acc.AccessToken, OID: acc.OID, TID: acc.TID}, genReq)
		if genErr == nil {
			res = acceptImages(res)
			if len(res.Images) > 0 {
				break
			}
			// A quota refusal is final for this account and already carries its
			// own 429 downstream; do not burn other accounts on it.
			if isImageQuotaRefusal(strings.Join([]string{res.Text, res.RawResult}, "\n")) {
				break
			}
			genErr = errImageNoResource
		}
		next, ok := s.nextHealthyExcluding(triedAccounts)
		if !ok {
			break
		}
		triedAccounts[next.ID] = true
		log.Printf("[image-gen] failover attempt=%d account=%s err=%v", attempt+1, next.ID, genErr)
		if s.accountPool != nil && !errors.Is(genErr, errImageNoResource) {
			s.accountPool.MarkFailure(acc.ID, genErr, s.getRateLimitCooldown())
		}
		acc = next
		if acc.OID == "" || acc.TID == "" {
			acc.OID, acc.TID = extractOIDTID(acc.AccessToken)
		}
	}
	if genErr != nil && len(res.Images) == 0 {
		if errors.Is(genErr, errImageNoResource) {
			// Fall through to the detailed 502 below so the debug payload is kept.
		} else {
			writeUpstreamError(w, genErr)
			return
		}
	}
	log.Printf("[image-gen] conversation=%s images=%d text_len=%d events=%d raw_len=%d", res.ConversationID, len(res.Images), len(res.Text), len(res.Events), len(res.RawResult))
	if len(res.Images) == 0 {
		refusalText := strings.Join([]string{res.Text, res.RawResult}, "\n")
		if isImageQuotaRefusal(refusalText) {
			w.Header().Set("Retry-After", "86400")
			writeOpenAIError(w, http.StatusTooManyRequests, "rate_limit_error", "M365 image generation quota is exhausted; try again later or use another account")
			return
		}
		textPreview := res.Text
		if len(textPreview) > 500 {
			textPreview = textPreview[:500]
		}
		rawPreview := ""
		if len(res.RawResult) > 0 {
			rawPreview = res.RawResult
			if len(rawPreview) > 500 {
				rawPreview = rawPreview[:500]
			}
		}
		debug := map[string]any{"text": textPreview, "raw_len": len(res.RawResult), "events": len(res.Events), "images": res.Images, "raw_preview": rawPreview}
		b, _ := json.Marshal(debug)
		log.Printf("[image-gen-debug] %s", string(b))
		writeOpenAIError(w, http.StatusBadGateway, "upstream_error", "upstream returned no image resource")
		return
	}
	images := res.Images
	if len(images) > b.N {
		images = images[:b.N]
	}

	var designerToken string
	data := make([]map[string]string, 0, len(images))
	for _, sourceURL := range images {
		if strings.HasPrefix(strings.ToLower(sourceURL), "data:image/") {
			if format == "b64_json" {
				parts := strings.SplitN(sourceURL, ",", 2)
				if len(parts) != 2 {
					writeOpenAIError(w, http.StatusBadGateway, "upstream_error", "invalid upstream image data")
					return
				}
				data = append(data, map[string]string{"b64_json": parts[1]})
			} else {
				data = append(data, map[string]string{"url": sourceURL})
			}
			continue
		}
		if !isDesignerImageURL(sourceURL) {
			if format == "b64_json" {
				writeOpenAIError(w, http.StatusBadGateway, "unsupported_response_format", "upstream returned URL, not b64_json")
				return
			}
			data = append(data, map[string]string{"url": sourceURL})
			continue
		}
		if designerToken == "" {
			designerToken, err = s.designerAccessToken(acc)
			if err != nil {
				writeOpenAIError(w, http.StatusBadGateway, "upstream_error", upstreamError(err))
				return
			}
		}
		imageData, contentType, err := downloadDesignerImage(ctx, sourceURL, designerToken)
		if err != nil {
			log.Printf("[image-gen-download] err=%v", err)
			writeOpenAIError(w, http.StatusBadGateway, "upstream_error", upstreamError(err))
			return
		}
		if format == "b64_json" {
			data = append(data, map[string]string{"b64_json": base64.StdEncoding.EncodeToString(imageData)})
			continue
		}
		id := s.storeGeneratedImage(imageData, contentType)
		data = append(data, map[string]string{"url": generatedImageURL(r, id)})
	}

	s.usage.record(UsageRecord{
		Time:         time.Now(),
		APIKeyPrefix: extractAPIKey(r),
		AccountEmail: acc.Email,
		Model:        firstNonEmpty(b.Model, "flux-3"),
		Endpoint:     endpoint,
		InputTokens:  EstimateTokens(prompt),
		DurationMs:   time.Since(startedAt).Milliseconds(),
		Status:       200,
	})
	jsonOut(w, map[string]any{"created": time.Now().Unix(), "data": data, "m365": map[string]any{"conversationId": res.ConversationID, "sessionId": res.SessionID, "images": images}})
}

func (s *Server) imageEdits(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeOpenAIError(w, http.StatusMethodNotAllowed, "invalid_request_error", "method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImageEditRequestBytes)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "invalid multipart image edit request")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	prompt := strings.TrimSpace(r.FormValue("prompt"))
	if prompt == "" {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "prompt is required")
		return
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		file, header, err = r.FormFile("image[]")
	}
	if err != nil {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "image is required")
		return
	}
	defer file.Close()
	imageData, err := io.ReadAll(io.LimitReader(file, maxGeneratedImageBytes+1))
	if err != nil {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "could not read image")
		return
	}
	if len(imageData) > maxGeneratedImageBytes {
		writeOpenAIError(w, http.StatusRequestEntityTooLarge, "invalid_request_error", "image exceeds 20 MiB")
		return
	}
	contentType := http.DetectContentType(imageData)
	ext := ""
	switch contentType {
	case "image/png":
		ext = "png"
	case "image/jpeg":
		ext = "jpg"
	case "image/webp":
		ext = "webp"
	default:
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "image must be PNG, JPEG, or WebP")
		return
	}
	name := strings.TrimSpace(header.Filename)
	if name == "" {
		name = "image." + ext
	}
	n := 1
	if rawN := strings.TrimSpace(r.FormValue("n")); rawN != "" {
		n, err = strconv.Atoi(rawN)
		if err != nil {
			writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "n must be an integer")
			return
		}
	}
	body := imageGenerationRequest{
		Prompt:         prompt,
		N:              n,
		Size:           strings.TrimSpace(r.FormValue("size")),
		ResponseFormat: strings.TrimSpace(r.FormValue("response_format")),
		Model:          strings.TrimSpace(r.FormValue("model")),
		AccountID:      firstNonEmpty(strings.TrimSpace(r.FormValue("accountId")), strings.TrimSpace(r.FormValue("account_id"))),
		User:           strings.TrimSpace(r.FormValue("user")),
		Operation:      "edit",
		Attachments: []chathub.Attachment{{
			Type:     "image",
			URL:      "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(imageData),
			Name:     name,
			MimeType: contentType,
		}},
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		writeOpenAIError(w, http.StatusInternalServerError, "internal_error", "could not encode image edit request")
		return
	}
	next := r.Clone(r.Context())
	next.Body = io.NopCloser(bytes.NewReader(encoded))
	next.ContentLength = int64(len(encoded))
	next.Header = r.Header.Clone()
	next.Header.Set("Content-Type", "application/json")
	next.Form = nil
	next.PostForm = nil
	next.MultipartForm = nil
	s.imageGenerations(w, next)
}

func (s *Server) designerAccessToken(acc auth.AccountToken) (string, error) {
	if strings.TrimSpace(acc.RefreshToken) == "" {
		return "", fmt.Errorf("account has no refresh token for Designer image download")
	}
	clientID := firstNonEmpty(acc.ClientID, auth.ClientID())
	set, err := auth.RefreshWithScope(acc.RefreshToken, clientID, designerAppServiceScope)
	if err != nil {
		return "", fmt.Errorf("obtain Designer image token: %w", err)
	}
	if set.RefreshToken != "" && set.RefreshToken != acc.RefreshToken {
		if err := s.tokens.UpdateRefreshToken(acc.ID, set.RefreshToken); err != nil {
			log.Printf("[image-gen] rotated refresh token could not be persisted account=%s err=%v", acc.ID, err)
		}
	}
	return set.AccessToken, nil
}

func isDesignerImageURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && strings.EqualFold(u.Scheme, "https") && strings.EqualFold(u.Hostname(), "designerapp.officeapps.live.com")
}

func downloadDesignerImage(ctx context.Context, rawURL, accessToken string) ([]byte, string, error) {
	if !isDesignerImageURL(rawURL) {
		return nil, "", fmt.Errorf("unsupported generated image host")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "image/*")
	client := *outbound.HTTPClient()
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 3 || !isDesignerImageURL(next.URL.String()) {
			return http.ErrUseLastResponse
		}
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("Designer image download HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxGeneratedImageBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(body) > maxGeneratedImageBytes {
		return nil, "", fmt.Errorf("generated image exceeds %d bytes", maxGeneratedImageBytes)
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" || !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		contentType = http.DetectContentType(body)
	}
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		return nil, "", fmt.Errorf("Designer returned non-image content")
	}
	return body, contentType, nil
}

func (s *Server) storeGeneratedImage(data []byte, contentType string) string {
	id := uuid.NewString()
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generatedImages == nil {
		s.generatedImages = map[string]generatedImage{}
	}
	for key, item := range s.generatedImages {
		if now.After(item.ExpiresAt) {
			delete(s.generatedImages, key)
		}
	}
	if len(s.generatedImages) >= maxGeneratedImages {
		var oldestID string
		var oldest time.Time
		for key, item := range s.generatedImages {
			if oldestID == "" || item.ExpiresAt.Before(oldest) {
				oldestID, oldest = key, item.ExpiresAt
			}
		}
		if oldestID != "" {
			delete(s.generatedImages, oldestID)
		}
	}
	s.generatedImages[id] = generatedImage{Data: append([]byte(nil), data...), ContentType: contentType, ExpiresAt: now.Add(generatedImageTTL)}
	return id
}

func generatedImageURL(r *http.Request, id string) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/v1/images/files/%s", scheme, r.Host, id)
}

func (s *Server) generatedImageFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeOpenAIError(w, http.StatusMethodNotAllowed, "invalid_request_error", "method not allowed")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/images/files/")
	if _, err := uuid.Parse(id); err != nil {
		http.NotFound(w, r)
		return
	}
	now := time.Now()
	s.mu.Lock()
	item, ok := s.generatedImages[id]
	if ok && now.After(item.ExpiresAt) {
		delete(s.generatedImages, id)
		ok = false
	}
	if ok {
		item.Data = append([]byte(nil), item.Data...)
	}
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", item.ContentType)
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("Content-Length", fmt.Sprint(len(item.Data)))
	_, _ = w.Write(item.Data)
}

func isImageQuotaRefusal(text string) bool {
	low := strings.ToLower(strings.TrimSpace(text))
	for _, phrase := range []string{
		"generate any more images",
		"image generation quota",
		"daily image limit",
		"try again tomorrow",
		"无法再生成图片",
		"请明天再试",
	} {
		if strings.Contains(low, phrase) {
			return true
		}
	}
	return false
}

// extractImageURLs finds image URLs in a raw JSON string by searching for URL patterns.
func extractImageURLs(raw string) []string {
	if raw == "" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return nil
	}
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				walk(e)
			}
		case map[string]any:
			for k, e := range x {
				lk := strings.ToLower(k)
				if s, ok := e.(string); ok && (lk == "url" || lk == "imageurl" || lk == "thumbnailurl" || lk == "downloadurl" || lk == "src" || lk == "value" || lk == "data") {
					if strings.HasPrefix(s, "https://") && !seen[s] {
						if strings.Contains(strings.ToLower(s), "image") || strings.HasSuffix(strings.ToLower(s), ".png") || strings.HasSuffix(strings.ToLower(s), ".jpg") || strings.HasSuffix(strings.ToLower(s), ".jpeg") || strings.HasSuffix(strings.ToLower(s), ".webp") || strings.HasSuffix(strings.ToLower(s), ".gif") {
							seen[s] = true
							out = append(out, s)
						}
					}
				} else {
					walk(e)
				}
			}
		}
	}
	walk(v)
	return out
}

func downloadImageAsBase64(url string) (b64, contentType string, err error) {
	return downloadImageAsBase64WithToken(url, "")
}

func downloadImageAsBase64WithToken(url, token string) (b64, contentType string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", "", fmt.Errorf("download returned %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return "", "", err
	}
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = http.DetectContentType(body)
	}
	enc := base64.StdEncoding.EncodeToString(body)
	return enc, ct, nil
}

func downloadImageAsDataURI(url string) (string, error) {
	b64, ct, err := downloadImageAsBase64(url)
	if err != nil {
		return url, nil
	}
	return "data:" + ct + ";base64," + b64, nil
}

func downloadImageAsDataURIWithToken(url, token string) (string, error) {
	b64, ct, err := downloadImageAsBase64WithToken(url, token)
	if err != nil {
		urlPreview := url
		if len(urlPreview) > 80 {
			urlPreview = urlPreview[:80]
		}
		log.Printf("[image-download] failed url=%s token_len=%d err=%v", urlPreview, len(token), err)
		return url, nil
	}
	urlPreview := url
	if len(urlPreview) > 80 {
		urlPreview = urlPreview[:80]
	}
	log.Printf("[image-download] ok url=%s ct=%s size=%d", urlPreview, ct, len(b64))
	return "data:" + ct + ";base64," + b64, nil
}
