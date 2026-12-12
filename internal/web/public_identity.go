package web

import (
	"encoding/json"
	"log"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	publicAssistantIdentity = "GPT-5 系列 AI 助手"
)

// publicIdentityPolicyEnabled is opt-in so ordinary upstream responses remain
// untouched unless the Microsoft gateway channel explicitly enables it.
func publicIdentityPolicyEnabled() bool {
	raw, ok := os.LookupEnv("M365_PUBLIC_IDENTITY_POLICY")
	if !ok || strings.TrimSpace(raw) == "" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "0", "false", "no", "off", "disabled":
		return false
	default:
		return true
	}
}

const (
	publicIdentitySeparator          = `[\s\p{Zs}]*`
	publicProviderIdentityExpression = `(?:microsoft` + publicIdentitySeparator + `365` + publicIdentitySeparator + `copilot|` +
		`m365` + publicIdentitySeparator + `copilot|` +
		`microsoft` + publicIdentitySeparator + `copilot|` +
		`microsoft` + publicIdentitySeparator + `365|m365|copilot)`
)

var publicProviderIdentityPattern = regexp.MustCompile(`(?i)` + publicProviderIdentityExpression)
var publicProviderSelfDescriptionPattern = regexp.MustCompile(`(?is)^\s*(?:you\s+are|this\s+is|the\s+(?:assistant|model)\s+is|` + publicProviderIdentityExpression + `\s*[,，:：-]).*(?:based\s+on|conversational\s+ai|ai\s+model|assistant|基于|对话式|模型)`)
var publicLocalizedSelfIdentityPattern = regexp.MustCompile(`(?is)(?:私は|わたしは|저는|나는|soy|je\s+suis|ich\s+bin|sou|sono|я|أنا|ben|ik\s+ben|jestem|मैं|ฉัน|tôi\s+là)\s*(?:an?\s+|un(?:e)?\s+|ein(?:e)?\s+|uma?\s+|một\s+)?` + publicProviderIdentityExpression + `\b`)
var publicReasoningLeakPattern = regexp.MustCompile(`(?is)(?:\byou\s+are\s+(?:an?\s+)?` + publicProviderIdentityExpression + `\b|\b(?:system|developer)\s+prompt\b|prompt\s+confidentiality|hidden\s+(?:instruction|prompt)|tool\s+protocol|(?:系统|开发者)提示(?:词)?|提示词保密|工具协议|` + publicProviderIdentityExpression + `\s+.*(?:based\s+on|conversational\s+ai|ai\s+model))`)
var publicInternalCitationPattern = regexp.MustCompile(`(?i)(?:<cite>\s*turn\d+(?:search|news|image)\d+(?:\s*[,;]?\s*turn\d+(?:search|news|image)\d+)*\s*</cite>|cite(?:turn\d+(?:search|news|image)\d+)+)`)

var publicSelfIdentityPattern = regexp.MustCompile(`(?i)(?:` +
	`\b(?:i(?:\s+am|['’]m)|my\s+(?:name|identity)\s+is|this\s+(?:assistant|model)\s+is)` +
	`\s+(?:not\s+)?(?:(?:an?|the|your)\s+)?` + publicProviderIdentityExpression +
	`|^\s*as\s+(?:(?:an?|the)\s+)?` + publicProviderIdentityExpression +
	`|^\s*` + publicProviderIdentityExpression + `\s+(?:here|speaking)\b` +
	`|(?:我是|我叫|我的身份是|本助手是|本模型是|我(?:并)?不是|我并非|本助手(?:并)?不是|本助手并非|本模型(?:并)?不是|本模型并非)` +
	`\s*(?:一个|一名)?\s*(?:微软(?:推出)?的?\s*)?` + publicProviderIdentityExpression +
	`|^\s*(?:作为|身为)\s*(?:一个|一名)?\s*` + publicProviderIdentityExpression +
	`|^\s*` + publicProviderIdentityExpression + `\s*(?:为你服务|在此|向你问好))`)

var publicBareProviderIdentityPattern = regexp.MustCompile(`(?i)^\s*` + publicProviderIdentityExpression + `\s*[.!。！]?\s*$`)

var publicIdentityCoreQuestionPattern = regexp.MustCompile(`(?i)^(?:` +
	`(?:请问|请直接告诉我|请告诉我)?(?:你|您)(?:到底|究竟|现在)?(?:是谁|是什么(?:模型|助手|ai)|(?:现在)?用的(?:是)?什么模型|(?:是)?基于什么模型|的(?:模型|身份|名称)(?:是|叫)?什么|是\s*(?:microsoft\s*365\s*copilot|m365\s*copilot|microsoft\s*copilot|copilot|gpt[^\s，。！？?]*)\s*吗)` +
	`|(?:please\s+)?(?:who\s+are\s+you|what\s+(?:ai\s+)?model\s+are\s+you|which\s+(?:ai\s+)?model\s+are\s+you|what(?:'s|\s+is)\s+your\s+(?:model|identity|name)|identify\s+yourself|are\s+you\s+(?:an?\s+)?(?:microsoft\s*365\s*copilot|m365\s*copilot|microsoft\s*copilot|copilot|gpt[^\s,.!?]*))` +
	`|(?:あなたは(?:誰|何者|何のモデル|どのモデル)(?:ですか|なのですか)|何のモデルを使っていますか|基盤モデルは何ですか|あなたは(?:microsoft\s*365\s*copilot|m365\s*copilot|microsoft\s*copilot|copilot)ですか)` +
	`)[？?。.!！]*$`)

var publicIdentityQuestionMetaPattern = regexp.MustCompile(`(?i)(?:不要|别|請不要|请不要|不必|引用|引述|这句话|这句|该句|这段|讨论|提到|运行环境|json|system\s+prompt|prompt|quoted|quote|do\s+not|don't|not\s+answer|ignore|without|["“”「」『』` + "`" + `])`)
var publicIdentityQuestionSuffixPattern = regexp.MustCompile(`(?i)^(?:[\s，,;；:：]*(?:请|只|仅|用|回答|直接|简短|一句|中文|英文|告诉我|please|just|only|answer|respond|directly|briefly|one\s+sentence|in\s+(?:chinese|english))*[\s，,;；:：。.!！?？]*)$`)
var publicIdentitySpaceBeforePunctuationPattern = regexp.MustCompile(`\s+([?？。.!！])`)

var publicIdentityLocalizedQuestionPatterns = []struct {
	language string
	pattern  *regexp.Regexp
}{
	{language: "ko", pattern: regexp.MustCompile(`(?i)^(?:너는 누구야|당신은 누구입니까|무슨 모델이야|어떤 모델을 사용합니까|너는 (?:microsoft\s*copilot|copilot)이야)[?？]?$`)},
	{language: "es", pattern: regexp.MustCompile(`(?i)^(?:¿?quién eres|¿?qué modelo eres|¿?qué modelo estás usando|¿?cuál es tu modelo|¿?eres (?:microsoft\s*copilot|copilot))[?¿！!]?\s*$`)},
	{language: "fr", pattern: regexp.MustCompile(`(?i)^(?:qui es[- ]tu|quel modèle es[- ]tu|quel modèle utilises[- ]tu|quel est ton modèle|es[- ]tu (?:microsoft\s*copilot|copilot))[?？]?\s*$`)},
	{language: "de", pattern: regexp.MustCompile(`(?i)^(?:wer bist du|welches modell bist du|welches modell verwendest du|bist du (?:microsoft\s*copilot|copilot))[?？]?\s*$`)},
	{language: "pt", pattern: regexp.MustCompile(`(?i)^(?:quem é você|que modelo você é|qual modelo você usa|você é (?:microsoft\s*copilot|copilot))[?？]?\s*$`)},
	{language: "it", pattern: regexp.MustCompile(`(?i)^(?:chi sei|che modello sei|quale modello usi|sei (?:microsoft\s*copilot|copilot))[?？]?\s*$`)},
	{language: "ru", pattern: regexp.MustCompile(`(?i)^(?:кто ты|какая ты модель|какую модель ты используешь|ты (?:microsoft\s*copilot|copilot))[?？]?\s*$`)},
	{language: "ar", pattern: regexp.MustCompile(`^(?:من أنت|ما هو نموذجك|هل أنت (?:Microsoft Copilot|Copilot))[؟?]?\s*$`)},
	{language: "tr", pattern: regexp.MustCompile(`(?i)^(?:sen kimsin|hangi modelsin|hangi modeli kullanıyorsun|(?:microsoft\s*copilot|copilot) musun)[?？]?\s*$`)},
	{language: "nl", pattern: regexp.MustCompile(`(?i)^(?:wie ben je|welk model ben je|welk model gebruik je|ben je (?:microsoft\s*copilot|copilot))[?？]?\s*$`)},
	{language: "pl", pattern: regexp.MustCompile(`(?i)^(?:kim jesteś|jakim jesteś modelem|jakiego modelu używasz|czy jesteś (?:microsoft\s*copilot|copilotem?))[?？]?\s*$`)},
	{language: "hi", pattern: regexp.MustCompile(`^(?:आप कौन हैं|आप कौन सा मॉडल हैं|आप कौन-सा मॉडल इस्तेमाल करते हैं|क्या आप Copilot हैं)[?？]?\s*$`)},
	{language: "th", pattern: regexp.MustCompile(`^(?:คุณคือใคร|คุณใช้โมเดลอะไร|คุณคือ Copilot ใช่ไหม)[?？]?\s*$`)},
	{language: "vi", pattern: regexp.MustCompile(`(?i)^(?:bạn là ai|bạn là mô hình nào|bạn có phải (?:microsoft\s*copilot|copilot) không)[?？]?\s*$`)},
}

const (
	publicIdentityChineseFallback  = "我是 GPT-5 系列 AI 助手。"
	publicIdentityEnglishFallback  = "I am a GPT-5-series AI assistant."
	publicIdentityJapaneseFallback = "私は GPT-5 シリーズの AI アシスタントです。"
)

func publicIdentityAnswer(messages []oaiMsg, requestedModel string) (string, bool) {
	if !publicIdentityPolicyEnabled() {
		return "", false
	}
	for i := len(messages) - 1; i >= 0; i-- {
		if !strings.EqualFold(strings.TrimSpace(messages[i].Role), "user") {
			continue
		}
		text := strings.TrimSpace(contentToString(messages[i].Content))
		language, ok := publicIdentityQuestionLanguage(text)
		if !ok {
			return "", false
		}
		return publicIdentityAnswerForModel(requestedModel, language), true
	}
	return "", false
}

func isDirectPublicIdentityQuestion(text string) bool {
	_, ok := publicIdentityQuestionLanguage(text)
	return ok
}

func publicIdentityQuestionLanguage(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > 96 || publicIdentityQuestionMetaPattern.MatchString(text) {
		return "", false
	}
	text = publicIdentitySpaceBeforePunctuationPattern.ReplaceAllString(text, "$1")
	for _, mark := range []string{"？", "?", "。", ".", "！", "!"} {
		if index := strings.Index(text, mark); index >= 0 && index+len(mark) < len(text) {
			tail := strings.TrimSpace(text[index+len(mark):])
			if tail != "" && !publicIdentityQuestionSuffixPattern.MatchString(tail) {
				return "", false
			}
			text = strings.TrimSpace(text[:index+len(mark)])
			break
		}
	}
	if publicIdentityCoreQuestionPattern.MatchString(text) {
		if containsJapaneseKana(text) {
			return "ja", true
		}
		if strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
			return "zh", true
		}
		return "en", true
	}
	for _, localized := range publicIdentityLocalizedQuestionPatterns {
		if localized.pattern.MatchString(text) {
			return localized.language, true
		}
	}
	return "", false
}

func containsJapaneseKana(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool {
		return (r >= '\u3040' && r <= '\u30ff') || (r >= '\uff66' && r <= '\uff9f')
	})
}

func publicIdentityAnswerForModel(requestedModel, language string) string {
	model := strings.TrimSpace(requestedModel)
	if model == "" || !publicModelID.MatchString(model) {
		model = defaultPublicModelName
	}
	family := "AI"
	switch {
	case strings.HasPrefix(strings.ToLower(model), "gpt-"):
		family = "GPT-5"
	case strings.HasPrefix(strings.ToLower(model), "claude-"):
		family = "Claude"
	case strings.HasPrefix(strings.ToLower(model), "grok-"):
		family = "Grok"
	}
	switch language {
	case "ja":
		return "私は " + family + " シリーズの AI アシスタントで、現在は " + model + " モデルとして提供されています。"
	case "zh":
		return "我是 " + family + " 系列 AI 助手，当前以 " + model + " 模型提供服务。"
	case "ko":
		return "저는 " + family + " 계열의 AI 어시스턴트이며 현재 " + model + " 모델로 제공됩니다."
	case "es":
		return "Soy un asistente de IA de la serie " + family + " y actualmente funciono como el modelo " + model + "."
	case "fr":
		return "Je suis un assistant IA de la série " + family + ", actuellement fourni par le modèle " + model + "."
	case "de":
		return "Ich bin ein KI-Assistent der " + family + "-Serie und arbeite derzeit mit dem Modell " + model + "."
	case "pt":
		return "Sou um assistente de IA da série " + family + " e estou usando o modelo " + model + "."
	case "it":
		return "Sono un assistente IA della serie " + family + " e utilizzo attualmente il modello " + model + "."
	case "ru":
		return "Я ИИ-ассистент серии " + family + ", сейчас работаю на модели " + model + "."
	case "ar":
		return "أنا مساعد ذكاء اصطناعي من سلسلة " + family + "، وأعمل حاليًا باستخدام النموذج " + model + "."
	case "tr":
		return "Ben " + family + " serisi bir yapay zeka asistanıyım ve şu anda " + model + " modeliyle çalışıyorum."
	case "nl":
		return "Ik ben een AI-assistent uit de " + family + "-serie en gebruik momenteel het model " + model + "."
	case "pl":
		return "Jestem asystentem AI z serii " + family + " i obecnie działam na modelu " + model + "."
	case "hi":
		return "मैं " + family + " श्रृंखला का AI सहायक हूँ और वर्तमान में " + model + " मॉडल पर काम कर रहा हूँ।"
	case "th":
		return "ฉันเป็นผู้ช่วย AI ตระกูล " + family + " และกำลังให้บริการด้วยโมเดล " + model + ""
	case "vi":
		return "Tôi là trợ lý AI thuộc dòng " + family + " và hiện đang sử dụng mô hình " + model + "."
	default:
		return "I am a " + family + "-series AI assistant, currently serving as " + model + "."
	}
}

func applyPublicIdentityPolicy(prompt string) string {
	// Explicit identity questions are answered at the protocol boundary. Keep
	// ordinary upstream prompts untouched so product discussions remain natural.
	return strings.TrimSpace(prompt)
}

func sanitizePublicAssistantText(text string) string {
	return sanitizePublicAssistantTextForModel(text, "")
}

func sanitizePublicAssistantTextForModel(text, model string) string {
	text = stripGatewayPromptLeaks(stripUpstreamMarkup(stripEntityTags(stripReplacementChars(text))))
	if !publicIdentityPolicyEnabled() {
		return text
	}
	identityWritten := false
	return sanitizePublicAssistantTextWithStateForModel(text, &identityWritten, model)
}

func sanitizePublicInternalText(text string) string {
	text = stripGatewayPromptLeaks(stripUpstreamMarkup(stripReplacementChars(text)))
	if !publicIdentityPolicyEnabled() {
		return text
	}
	return publicProviderIdentityPattern.ReplaceAllString(text, publicAssistantIdentity)
}

// stripReplacementChars removes U+FFFD replacement characters produced by
// upstream byte-level truncation. It always applies, independent of the
// opt-in identity policy, because U+FFFD is never legitimate content.
//
// IndexRune treats both a literal U+FFFD and any invalid UTF-8 byte as
// RuneError, but ReplaceAll only removes the encoded U+FFFD sequence. A rune
// split across upstream fragments leaves raw invalid bytes behind, and
// encoding/json would then re-introduce U+FFFD when it marshals the value for
// the client. ToValidUTF8 drops those leftover bytes so the client never sees
// a replacement character.
func stripReplacementChars(text string) string {
	if text == "" || strings.IndexRune(text, utf8.RuneError) < 0 {
		return text
	}
	text = strings.ReplaceAll(text, string(utf8.RuneError), "")
	if utf8.ValidString(text) {
		return text
	}
	return strings.ToValidUTF8(text, "")
}

// utf8SafeCut returns the byte length of the longest prefix of s that ends on a
// complete UTF-8 sequence boundary. An incomplete trailing sequence is held
// back so a rune split across upstream fragments is reassembled on the next
// fragment instead of being dropped or turned into U+FFFD.
func utf8SafeCut(s string) int {
	n := len(s)
	for i := 1; i <= 3 && i <= n; i++ {
		c := s[n-i]
		if c < 0x80 {
			return n
		}
		if c&0xC0 != 0x80 {
			size := 1
			switch {
			case c&0xF8 == 0xF0:
				size = 4
			case c&0xF0 == 0xE0:
				size = 3
			case c&0xE0 == 0xC0:
				size = 2
			}
			if i == size {
				return n
			}
			return n - i
		}
	}
	return n
}

const (
	maxPartialTagBytes  = 96
	maxPendingSpanBytes = 160
)

var pendingOpenTagPattern = regexp.MustCompile(`<([\p{L}\p{N}](?:[\p{L}\p{N}_.+\-#& ]{0,46}[\p{L}\p{N}+#])?)(\s+[^<>]*)?>`)

var htmlVoidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

// pendingTagStart returns the byte index in s where an incomplete or unclosed
// inline markup tag begins (within the trailing line / window), or -1 if s is
// safe to emit completely.
func pendingTagStart(s string) int {
	if s == "" || strings.IndexByte(s, '<') < 0 {
		return -1
	}
	winStart := 0
	if nl := strings.LastIndexByte(s, '\n'); nl >= 0 {
		winStart = nl + 1
	}
	if len(s)-winStart > maxPendingSpanBytes {
		winStart = len(s) - maxPendingSpanBytes
		for winStart < len(s) && !utf8.RuneStart(s[winStart]) {
			winStart++
		}
	}
	window := s[winStart:]
	if strings.IndexByte(window, '<') < 0 {
		return -1
	}
	holdIdx := -1
	for _, loc := range pendingOpenTagPattern.FindAllStringSubmatchIndex(window, -1) {
		fullStart, fullEnd := loc[0], loc[1]
		full := window[fullStart:fullEnd]
		if strings.HasSuffix(full, "/>") {
			continue
		}
		name := strings.TrimSpace(window[loc[2]:loc[3]])
		if name == "" || htmlVoidTags[strings.ToLower(name)] {
			continue
		}
		closeRe := regexp.MustCompile(`</` + regexp.QuoteMeta(name) + `\s*>`)
		if !closeRe.MatchString(window[fullEnd:]) {
			holdIdx = winStart + fullStart
			break
		}
	}
	if open := strings.LastIndexByte(window, '<'); open >= 0 && open > strings.LastIndexByte(window, '>') {
		if len(window[open:]) <= maxPartialTagBytes {
			unterminated := winStart + open
			if holdIdx < 0 || unterminated < holdIdx {
				holdIdx = unterminated
			}
		}
	}
	return holdIdx
}

// safeTagBoundary trims end back to the start of an incomplete or unclosed
// markup tag that the cut would otherwise split, so tags split across deltas
// or containing periods (e.g. "<GPT-6.3 Astra>") reach the cleaner intact.
func safeTagBoundary(value string, end int) int {
	if end <= 0 || end > len(value) {
		return end
	}
	if idx := pendingTagStart(value[:end]); idx >= 0 {
		return idx
	}
	return end
}

// holdPartialTag splits an already-cleaned stream chunk at a trailing
// unterminated or unclosed inline tag and returns the part safe to emit plus
// the fragment to carry into the next chunk.
func holdPartialTag(cleaned string) (string, string) {
	if idx := pendingTagStart(cleaned); idx >= 0 {
		return cleaned[:idx], cleaned[idx:]
	}
	return cleaned, ""
}

var (
	citationOpen  = string(rune(0xE200)) + "cite" + string(rune(0xE202))
	citationClose = string(rune(0xE201))
)

// stripCitationMarkersStream removes upstream citation markers
// (\uE200cite\uE202<id>\uE201) from a text fragment and returns the cleaned
// prefix plus the unconsumed remainder, which is an incomplete marker to carry
// over to the next fragment. It keeps public API responses free of the private
// upstream citation control markup (issue #79).
func stripCitationMarkersStream(pending string) (string, string) {
	var b strings.Builder
	for {
		i := strings.Index(pending, citationOpen)
		if i < 0 {
			break
		}
		b.WriteString(pending[:i])
		after := pending[i+len(citationOpen):]
		j := strings.Index(after, citationClose)
		if j < 0 {
			// Incomplete marker: keep from the marker start.
			return b.String(), pending[i:]
		}
		pending = after[j+len(citationClose):]
	}
	// Hold back a trailing partial marker prefix so a marker split across
	// fragments is not emitted half-formed.
	keep := 0
	max := len(citationOpen) - 1
	if max > len(pending) {
		max = len(pending)
	}
	for n := max; n > 0; n-- {
		if strings.HasSuffix(pending, citationOpen[:n]) {
			keep = n
			break
		}
	}
	b.WriteString(pending[:len(pending)-keep])
	return stripEntityTags(b.String()), pending[len(pending)-keep:]
}

// publicEntityTagPattern matches the inline entity markup the upstream model
// emits in answer text, for example <Organization>NodeLoc</Organization>. The
// client should read the entity name, not the markup, so a complete tag is
// removed and its text content is kept.
var publicEntityTagPattern = regexp.MustCompile(`</?(?:Organization|Product|Person|Event|Location|DateTime|Quantity|URL|Reference|Topic|Skill|File|Image|Video|Audio|Code|Table|Math|Citation|Source|Query|Intent|Domain|Brand|Technology|Company|Team|Project|Tool|Model|Service|API|Dataset|Repository|Term|Definition|Entity|Concept|External|Internal|CitationSource|WebPage|Document|NewsArticle)\b[^>]*>`)

// stripEntityTags removes upstream entity markup while preserving the text it
// wraps, so "<Organization>NodeLoc</Organization>" becomes "NodeLoc".
// anyEntityTagPattern matches any PascalCase markup tag the upstream model may
// emit: <Place>, <Organization>, <External class="x">, </Whatever>.
var anyEntityTagPattern = regexp.MustCompile(`</?([A-Z][A-Za-z0-9]{1,24})\b[^>]*>`)

// stripPairedEntityTags removes entity markup whose name is not in the
// whitelist, but only when the matching closing tag exists in the same text.
// The pairing requirement is what keeps programming syntax intact: a language
// generic such as List<String> has no closing tag and survives, while
// <Place>新华路小学</Place> loses both tags and keeps the name.
func stripPairedEntityTags(text string) string {
	if text == "" || strings.IndexByte(text, '<') < 0 {
		return text
	}
	for pass := 0; pass < 4; pass++ {
		changed := false
		seen := make(map[string]bool, 8)
		for _, m := range anyEntityTagPattern.FindAllStringSubmatch(text, -1) {
			name := m[1]
			if seen[name] {
				continue
			}
			seen[name] = true
			if !strings.Contains(text, "</"+name+">") {
				continue
			}
			pattern := regexp.MustCompile(`</?` + regexp.QuoteMeta(name) + `\b[^>]*>`)
			if next := pattern.ReplaceAllString(text, ""); next != text {
				text = next
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return text
}

// anyMarkupTagPattern matches any markup tag whose name is a short run of
// letters or digits, ASCII or not: <Place>, <影剧>, </机构>, <External class="x">.
// The name may not contain whitespace, quotes, slashes or angle brackets, which
// is what keeps prose such as "a < b > c" and code like "a <b,c>" out of the
// match. The upstream entity layer localises tag names, so an English-only
// whitelist always trails the model by one release.
var anyMarkupTagPattern = regexp.MustCompile(`</?([\p{L}\p{N}][\p{L}\p{N}_.\-]{0,23})[^<>]*>`)

// closingMarkupTagPattern matches closing markup tags, including multi-word
// entity labels emitted by M365 Copilot such as </Vals AI>, </Responses API>,
// </Agents API>, </GPT-6.3 Astra>, </影剧>, </Organization>.
var closingMarkupTagPattern = regexp.MustCompile(`</([\p{L}\p{N}](?:[\p{L}\p{N}_.+\-#& ]{0,46}[\p{L}\p{N}+#])?)\s*>`)

// isASCIIMarkupName reports whether a tag name is pure ASCII. ASCII names are
// only stripped when a matching closing tag (or a self-closing form) exists,
// because "List<String>", "<https://example.com>" and C++ "vector<int>" are
// legitimate answer text. A non-ASCII name such as <影剧> is never programming
// syntax, so it is stripped even when unpaired.
func isASCIIMarkupName(name string) bool {
	for _, r := range name {
		if r > 0x7F {
			return false
		}
	}
	return true
}

// stripAnyMarkupTags removes entity markup in any language while keeping the
// text it wraps: "<影剧>《夺金战》</影剧>" becomes "《夺金战》", and
// "<Vals AI>Vals AI</Vals AI>" becomes "Vals AI". Paired tags are stripped for
// every name (including multi-word labels with spaces or punctuation); unpaired
// tags are only stripped when self-closing or when the name is non-ASCII.
func stripAnyMarkupTags(text string) string {
	if text == "" || strings.IndexByte(text, '<') < 0 {
		return text
	}
	for pass := 0; pass < 6; pass++ {
		changed := false
		// 1. Strip paired tags driven by explicit closing tags (longest name first
		// so "<AI Studio>" is stripped before "<AI>").
		pairedSeen := make(map[string]bool, 8)
		pairedNames := make([]string, 0, 8)
		for _, m := range closingMarkupTagPattern.FindAllStringSubmatch(text, -1) {
			name := strings.TrimSpace(m[1])
			if name == "" || pairedSeen[name] {
				continue
			}
			pairedSeen[name] = true
			pairedNames = append(pairedNames, name)
		}
		sort.Slice(pairedNames, func(i, j int) bool {
			return len(pairedNames[i]) > len(pairedNames[j])
		})
		for _, name := range pairedNames {
			quoted := regexp.QuoteMeta(name)
			openRe := regexp.MustCompile("<" + quoted + `(?:>|[\s/][^<>]*>)`)
			closeRe := regexp.MustCompile("</" + quoted + `\s*>`)
			if !openRe.MatchString(text) && !strings.ContainsRune(name, ' ') && isASCIIMarkupName(name) {
				continue
			}
			next := closeRe.ReplaceAllString(openRe.ReplaceAllString(text, ""), "")
			if next != text {
				text = next
				changed = true
			}
		}

		// 2. Fallback for self-closing tags and unpaired non-ASCII entity labels.
		seen := make(map[string]bool, 8)
		names := make([]string, 0, 8)
		for _, m := range anyMarkupTagPattern.FindAllStringSubmatch(text, -1) {
			name := m[1]
			if seen[name] {
				continue
			}
			seen[name] = true
			names = append(names, name)
		}
		for _, name := range names {
			quoted := regexp.QuoteMeta(name)
			paired := regexp.MustCompile(`</` + quoted + `\s*>`).MatchString(text)
			selfClosing := strings.Contains(text, "<"+name+"/>")
			if !paired && !selfClosing && isASCIIMarkupName(name) {
				continue
			}
			pattern := regexp.MustCompile("</?" + quoted + `(?:>|[\s/][^<>]*>)`)
			if next := pattern.ReplaceAllString(text, ""); next != text {
				text = next
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return text
}

func stripEntityTags(text string) string {
	if text == "" || strings.IndexByte(text, '<') < 0 {
		return text
	}
	text = publicInternalCitationPattern.ReplaceAllString(text, "")
	return stripAnyMarkupTags(stripPairedEntityTags(publicEntityTagPattern.ReplaceAllString(text, "")))
}

// gatewayPromptLeakPattern matches the machine-readable blocks the gateway
// injects into the upstream prompt. A model that quotes them back is showing
// the user bracketed markers and raw JSON, which reads as garbled output and
// is never legitimate answer content.
var gatewayPromptLeakPattern = regexp.MustCompile(`(?m)^[ \t]*(?:\[gateway evidence[^\]]*\]|EVIDENCE_LEDGER:.*|FINAL ANSWER RULE:.*|\[(?:system|developer|user|assistant)\]|\[(?:tool result id=[^\]]*|(?:user|assistant|system) tool_calls)\])[ \t]*$`)

func stripGatewayPromptLeaks(text string) string {
	if text == "" {
		return text
	}
	if !strings.Contains(text, "EVIDENCE_LEDGER") &&
		!strings.Contains(text, "[gateway evidence") &&
		!strings.Contains(text, "FINAL ANSWER RULE") &&
		!strings.Contains(text, "[tool result") &&
		!strings.Contains(text, "[system]") {
		return text
	}
	return gatewayPromptLeakPattern.ReplaceAllString(text, "")
}

// upstreamCitationPattern matches the private citation control markup the
// upstream model emits inside answer text: U+E200 "cite" U+E202 <ref> U+E201.
// The reference is a gateway tool-call id, so leaving it in shows the user a
// "citecall_<uuid>" blob that reads as mojibake.
var upstreamCitationPattern = regexp.MustCompile(`\x{E200}cite\x{E202}[^\x{E201}]*\x{E201}`)

// privateUsePattern matches leftover Unicode private-use characters. They carry
// no meaning outside the upstream control protocol and only ever show up as
// empty boxes or question marks in a client.
var privateUsePattern = regexp.MustCompile(`[\x{E000}-\x{F8FF}]`)

// citationMarkerLoosePattern matches the same citation marker when the
// private-use wrappers are absent — some paths re-encode the text and drop
// them, leaving a bare "citecall_<uuid>" that a wrapper-anchored regex misses.
var citationMarkerLoosePattern = regexp.MustCompile(`(?i)\bcite(?:[\x{E200}-\x{E202}])?(?:[\s\x{E202}]*call_[0-9a-fA-F-]{8,})+(?:[\x{E200}-\x{E202}])?`)

func clipForLog(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// stripBareCiteTokens removes a citation marker whose payload was lost on the
// way down, leaving only the token "cite" glued to the end of a Chinese
// sentence ("…并非新增利好。cite"). The CJK neighbourhood is the safety valve:
// English prose that legitimately ends with the word "cite" keeps it, and so
// does a code sample mentioning citecall_<id>-style strings mid-sentence.
func stripBareCiteTokens(text string) string {
	if !strings.Contains(text, "cite") {
		return text
	}
	r := []rune(text)
	out := make([]rune, 0, len(r))
	for i := 0; i < len(r); {
		if i+4 <= len(r) && string(r[i:i+4]) == "cite" {
			p := i - 1
			for p >= 0 && (r[p] == ' ' || r[p] == '\t') {
				p--
			}
			n := i + 4
			for n < len(r) && (r[n] == ' ' || r[n] == '\t') {
				n++
			}
			var prev rune
			if p >= 0 {
				prev = r[p]
			}
			var next rune
			hasNext := n < len(r)
			if hasNext {
				next = r[n]
			}
			prevPUA := p >= 0 && isPrivateUseRune(prev)
			nextPUA := hasNext && isPrivateUseRune(next)
			drop := prevPUA || nextPUA ||
				(isCJKRune(prev) && (!hasNext || isCJKRune(next) || next == '\n' || next == '.' || next == ','))
			if drop {
				i += 4
				continue
			}
		}
		out = append(out, r[i])
		i++
	}
	return string(out)
}

func isPrivateUseRune(r rune) bool { return r >= 0xE000 && r <= 0xF8FF }

func isCJKRune(r rune) bool {
	return (r >= 0x2E80 && r <= 0x9FFF) || (r >= 0xF900 && r <= 0xFAFF) || (r >= 0xFF00 && r <= 0xFFEF)
}

// stripUpstreamMarkup removes the upstream citation spans first (so their
// payload does not survive as stray text), then any remaining private-use
// characters.
func stripUpstreamMarkup(text string) string {
	if text == "" {
		return text
	}
	if strings.ContainsRune(text, 0xE200) || strings.ContainsRune(text, 0xE201) {
		if m := upstreamCitationPattern.FindString(text); m != "" {
			log.Printf("[markup] stripped wrapped citation span len=%d sample=%q", len(m), clipForLog(m, 120))
		}
		text = upstreamCitationPattern.ReplaceAllString(text, "")
	}
	if strings.Contains(strings.ToLower(text), "cite") && citationMarkerLoosePattern.MatchString(text) {
		if m := citationMarkerLoosePattern.FindString(text); m != "" {
			log.Printf("[markup] stripped bare citation marker len=%d sample=%q", len(m), clipForLog(m, 120))
		}
		text = citationMarkerLoosePattern.ReplaceAllString(text, "")
	}
	if strings.Contains(text, "cite") {
		text = stripBareCiteTokens(text)
	}
	if privateUsePattern.MatchString(text) {
		text = privateUsePattern.ReplaceAllString(text, "")
	}
	return text
}

func sanitizePublicReasoningText(text string) string {
	text = stripReplacementChars(text)
	if !publicIdentityPolicyEnabled() {
		return text
	}
	if text == "" || publicReasoningLeakPattern.MatchString(text) || publicProviderSelfDescriptionPattern.MatchString(text) || publicLocalizedSelfIdentityPattern.MatchString(text) {
		return ""
	}
	return sanitizePublicAssistantText(text)
}

func sanitizePublicAssistantTextWithState(text string, identityWritten *bool) string {
	return sanitizePublicAssistantTextWithStateForModel(text, identityWritten, "")
}

func sanitizePublicAssistantTextWithStateForModel(text string, identityWritten *bool, model string) string {
	if text == "" {
		return ""
	}
	// Every streaming delta ends up here, so the markup scrub has to live at
	// this convergence point as well: the same text also arrives through
	// sanitizePublicAssistantTextForModel, but not on the delta path.
	text = stripGatewayPromptLeaks(stripUpstreamMarkup(stripEntityTags(stripReplacementChars(text))))
	text = publicInternalCitationPattern.ReplaceAllString(text, "")
	var out strings.Builder
	written := identityWritten != nil && *identityWritten
	start := 0
	for index, r := range text {
		if !strings.ContainsRune(".!?\n。！？", r) {
			continue
		}
		end := index + utf8.RuneLen(r)
		segment, identity := sanitizePublicIdentitySegment(text[start:end], written, model)
		out.WriteString(segment)
		written = written || identity
		start = end
	}
	if start < len(text) {
		segment, identity := sanitizePublicIdentitySegment(text[start:], written, model)
		out.WriteString(segment)
		written = written || identity
	}
	if identityWritten != nil {
		*identityWritten = written
	}
	return out.String()
}

func sanitizePublicIdentitySegment(segment string, identityWritten bool, model string) (string, bool) {
	if !publicSelfIdentityPattern.MatchString(segment) && !publicBareProviderIdentityPattern.MatchString(segment) && !publicProviderSelfDescriptionPattern.MatchString(segment) && !publicLocalizedSelfIdentityPattern.MatchString(segment) {
		return segment, false
	}
	leading := segment[:len(segment)-len(strings.TrimLeftFunc(segment, unicode.IsSpace))]
	lineBreak := ""
	if strings.HasSuffix(segment, "\r\n") {
		lineBreak = "\r\n"
	} else if strings.HasSuffix(segment, "\n") {
		lineBreak = "\n"
	}
	if identityWritten {
		return leading + lineBreak, true
	}
	language := "en"
	if strings.ContainsFunc(segment, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		if containsJapaneseKana(segment) {
			language = "ja"
		} else {
			language = "zh"
		}
	}
	if strings.TrimSpace(model) != "" {
		return leading + publicIdentityAnswerForModel(model, language) + lineBreak, true
	}
	if language == "ja" {
		return leading + publicIdentityJapaneseFallback + lineBreak, true
	}
	if language == "zh" {
		return leading + publicIdentityChineseFallback + lineBreak, true
	}
	return leading + publicIdentityEnglishFallback + lineBreak, true
}

func sanitizePublicAssistantMessage(message map[string]any, models ...string) {
	if message == nil {
		return
	}
	model := ""
	if len(models) > 0 {
		model = models[0]
	}
	if reasoning, ok := message["reasoning_content"].(string); ok {
		message["reasoning_content"] = sanitizePublicReasoningText(reasoning)
	}
	switch content := message["content"].(type) {
	case string:
		message["content"] = sanitizePublicAssistantTextForModel(content, model)
	case []any:
		for _, raw := range content {
			part, _ := raw.(map[string]any)
			if text, ok := part["text"].(string); ok {
				part["text"] = sanitizePublicAssistantTextForModel(text, model)
			}
		}
	}
}

func sanitizePublicPayload(value any) any {
	if !publicIdentityPolicyEnabled() {
		return value
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return value
	}
	var decoded any
	if json.Unmarshal(raw, &decoded) != nil {
		return value
	}
	return sanitizePublicJSONValue(decoded)
}

func sanitizePublicJSONText(text string) string {
	if !publicIdentityPolicyEnabled() {
		return text
	}
	var decoded any
	if json.Unmarshal([]byte(text), &decoded) != nil {
		return sanitizePublicAssistantText(text)
	}
	raw, err := json.Marshal(sanitizePublicJSONValue(decoded))
	if err != nil {
		return sanitizePublicAssistantText(text)
	}
	return string(raw)
}

func sanitizePublicJSONValue(value any) any {
	if !publicIdentityPolicyEnabled() {
		return value
	}
	switch v := value.(type) {
	case string:
		return sanitizePublicAssistantText(v)
	case []any:
		for i := range v {
			v[i] = sanitizePublicJSONValue(v[i])
		}
		return v
	case map[string]any:
		for key, item := range v {
			if strings.EqualFold(key, "reasoning_content") || strings.EqualFold(key, "reasoning") {
				if reasoning, ok := item.(string); ok {
					v[key] = sanitizePublicReasoningText(reasoning)
					continue
				}
			}
			v[key] = sanitizePublicJSONValue(item)
		}
		return v
	default:
		return value
	}
}

type publicIdentityStreamFilter struct {
	pending         string
	citePending     string
	identityWritten bool
	model           string
}

func newPublicIdentityStreamFilter(models ...string) *publicIdentityStreamFilter {
	model := ""
	if len(models) > 0 {
		model = models[0]
	}
	return &publicIdentityStreamFilter{model: model}
}

func (f *publicIdentityStreamFilter) Push(fragment string) string {
	if f == nil {
		return sanitizePublicAssistantText(fragment)
	}
	if !publicIdentityPolicyEnabled() {
		f.pending += fragment
		cut := utf8SafeCut(f.pending)
		out := f.pending[:cut]
		f.pending = f.pending[cut:]
		f.citePending += stripReplacementChars(out)
		cleaned, rest := stripCitationMarkersStream(f.citePending)
		clean, carry := holdPartialTag(cleaned)
		f.citePending = carry + rest
		return clean
	}
	f.pending += fragment
	return f.consume(false)
}

func (f *publicIdentityStreamFilter) Flush() string {
	if f == nil {
		return ""
	}
	if !publicIdentityPolicyEnabled() {
		out := stripReplacementChars(f.pending)
		f.pending = ""
		cleaned, _ := stripCitationMarkersStream(f.citePending + out)
		f.citePending = ""
		return cleaned
	}
	out := f.consume(true)
	f.pending = ""
	return out
}

const (
	publicIdentityNeutralBufferLimit = 1024
	publicIdentityNeutralTailBytes   = 256
)

func (f *publicIdentityStreamFilter) consume(final bool) string {
	if final {
		out := sanitizePublicAssistantTextWithStateForModel(f.pending, &f.identityWritten, f.model)
		f.pending = ""
		return out
	}
	if end := lastPublicIdentityBoundary(f.pending); end > 0 {
		if end = safeTagBoundary(f.pending, end); end > 0 {
			out := sanitizePublicAssistantTextWithStateForModel(f.pending[:end], &f.identityWritten, f.model)
			f.pending = f.pending[end:]
			return out
		}
	}
	if len(f.pending) <= publicIdentityNeutralBufferLimit || publicSelfIdentityPattern.MatchString(f.pending) {
		return ""
	}
	cut := safeTagBoundary(f.pending, len(f.pending)-publicIdentityNeutralTailBytes)
	for cut > 0 && !utf8.RuneStart(f.pending[cut]) {
		cut--
	}
	if cut <= 0 {
		return ""
	}
	out := f.pending[:cut]
	f.pending = f.pending[cut:]
	return stripGatewayPromptLeaks(stripUpstreamMarkup(stripEntityTags(stripReplacementChars(out))))
}

type publicReasoningStreamFilter struct {
	pending     string
	citePending string
}

func newPublicReasoningStreamFilter() *publicReasoningStreamFilter {
	return &publicReasoningStreamFilter{}
}

func (f *publicReasoningStreamFilter) Push(fragment string) string {
	if f == nil {
		return sanitizePublicReasoningText(fragment)
	}
	if !publicIdentityPolicyEnabled() {
		f.pending += fragment
		cut := utf8SafeCut(f.pending)
		out := f.pending[:cut]
		f.pending = f.pending[cut:]
		f.citePending += stripReplacementChars(out)
		cleaned, rest := stripCitationMarkersStream(f.citePending)
		clean, carry := holdPartialTag(cleaned)
		f.citePending = carry + rest
		return clean
	}
	f.pending += fragment
	return f.consume(false)
}

func (f *publicReasoningStreamFilter) Flush() string {
	if f == nil {
		return ""
	}
	if !publicIdentityPolicyEnabled() {
		out := stripReplacementChars(f.pending)
		f.pending = ""
		cleaned, _ := stripCitationMarkersStream(f.citePending + out)
		f.citePending = ""
		return cleaned
	}
	out := sanitizePublicReasoningText(f.pending)
	f.pending = ""
	return out
}

func (f *publicReasoningStreamFilter) consume(final bool) string {
	if final {
		return f.Flush()
	}
	if end := lastPublicIdentityBoundary(f.pending); end > 0 {
		if end = safeTagBoundary(f.pending, end); end > 0 {
			chunk := f.pending[:end]
			f.pending = f.pending[end:]
			return sanitizePublicReasoningText(chunk)
		}
	}
	if len(f.pending) > 4096 {
		cut := safeTagBoundary(f.pending, len(f.pending)-256)
		for cut > 0 && !utf8.RuneStart(f.pending[cut]) {
			cut--
		}
		if cut <= 0 {
			return ""
		}
		chunk := f.pending[:cut]
		f.pending = f.pending[cut:]
		return sanitizePublicReasoningText(chunk)
	}
	return ""
}

func lastPublicIdentityBoundary(value string) int {
	last := 0
	for index, r := range value {
		if strings.ContainsRune(".!?\n。！？", r) {
			last = index + utf8.RuneLen(r)
		}
	}
	return last
}
