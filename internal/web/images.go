package web

import (
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const imageGenerationUnsupportedMsg = "image generation is not supported (当前不支持生图功能)"

const imageGenDisabledPromptRule = "IMAGE GENERATION RULE: Image generation is disabled and unsupported on this gateway (当前不支持生图功能). Do NOT invoke or wait on any image-generation tool. If the user directly asks to generate, draw, or create an image file (not writing code/HTML/SVG), immediately reply in plain text that image generation is not supported."

func applyDisabledImageGenRule(prompt string) string {
	if strings.Contains(prompt, "IMAGE GENERATION RULE:") {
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
// prompts locally, avoiding multi-minute upstream timeouts on clients such as Codex CLI.
func disabledImageGenerationAnswer(messages []oaiMsg) (string, bool) {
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

// imageModelRejectionMessage returns a user-facing error when a chat/responses/messages
// request targets a retired image-generation model.
func imageModelRejectionMessage(model string) (string, bool) {
	if !isUnsupportedImageModel(model) {
		return "", false
	}
	return imageGenerationUnsupportedMsg, true
}

func (s *Server) unsupportedImageEndpoint(w http.ResponseWriter, r *http.Request) {
	expectedMethod := http.MethodPost
	if strings.HasPrefix(r.URL.Path, "/v1/images/tasks/") {
		expectedMethod = http.MethodGet
	}
	if r.Method != expectedMethod {
		writeOpenAIError(w, http.StatusMethodNotAllowed, "invalid_request_error", "method not allowed")
		return
	}
	writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", imageGenerationUnsupportedMsg)
}
