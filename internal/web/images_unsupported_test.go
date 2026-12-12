package web

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"m365-copilot2api/internal/chathub"
)

func TestImageEndpointsReturnUnsupportedByDefault(t *testing.T) {
	s := &Server{}

	t.Run("images_generations_explicit_flux3", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/v1/images/generations", strings.NewReader(`{"model":"flux-3","prompt":"a red apple"}`))
		w := httptest.NewRecorder()
		s.imageGenerations(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), imageGenerationUnsupportedMsg) {
			t.Fatalf("unexpected error body: %s", w.Body.String())
		}
	})

	t.Run("images_generations_omitted_model", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/v1/images/generations", strings.NewReader(`{"prompt":"a red apple"}`))
		w := httptest.NewRecorder()
		s.imageGenerations(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), imageGenerationUnsupportedMsg) {
			t.Fatalf("unexpected error body: %s", w.Body.String())
		}
	})

	t.Run("images_edits_valid_multipart", func(t *testing.T) {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		_ = writer.WriteField("prompt", "make it blue")
		part, err := writer.CreateFormFile("image", "test.png")
		if err != nil {
			t.Fatal(err)
		}
		// Minimal PNG signature + IHDR bytes so DetectContentType identifies image/png.
		_, _ = part.Write([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde"))
		_ = writer.Close()

		r := httptest.NewRequest(http.MethodPost, "/v1/images/edits", &body)
		r.Header.Set("Content-Type", writer.FormDataContentType())
		w := httptest.NewRecorder()
		s.imageEdits(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), imageGenerationUnsupportedMsg) {
			t.Fatalf("unexpected error body: %s", w.Body.String())
		}
	})

	t.Run("images_tasks", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/v1/images/tasks", strings.NewReader(`{"model":"flux-4","prompt":"a red apple"}`))
		w := httptest.NewRecorder()
		s.createImageTask(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), imageGenerationUnsupportedMsg) {
			t.Fatalf("unexpected error body: %s", w.Body.String())
		}
	})

	t.Run("chat_completions_image_models", func(t *testing.T) {
		for _, model := range []string{"flux-3", "flux-4", "dall-e-3", "gpt-image-2"} {
			r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"`+model+`","messages":[{"role":"user","content":"draw a cat"}]}`))
			w := httptest.NewRecorder()
			s.openaiChat(w, r)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("model=%s status=%d body=%s", model, w.Code, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), imageGenerationUnsupportedMsg) {
				t.Fatalf("model=%s unexpected body: %s", model, w.Body.String())
			}
		}
	})

	t.Run("responses_image_models_sync_and_stream", func(t *testing.T) {
		for _, stream := range []string{"false", "true"} {
			r := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"flux-3","stream":`+stream+`,"input":"draw a cat"}`))
			w := httptest.NewRecorder()
			s.responses(w, r)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("stream=%s status=%d body=%s", stream, w.Code, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), imageGenerationUnsupportedMsg) {
				t.Fatalf("stream=%s unexpected body: %s", stream, w.Body.String())
			}
		}
	})

	t.Run("anthropic_messages_image_models", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{"model":"flux-4","max_tokens":128,"messages":[{"role":"user","content":"draw a cat"}]}`))
		w := httptest.NewRecorder()
		s.anthropicMessages(w, r)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode error json: %v (%s)", err, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), imageGenerationUnsupportedMsg) {
			t.Fatalf("unexpected error body: %s", w.Body.String())
		}
	})
}

func TestImageGenerationOptInValidatesModelAndKeepsCatalogFocused(t *testing.T) {
	t.Setenv("M365_ENABLE_IMAGE_GENERATION", "true")
	s := &Server{}

	// Unknown/chat models are rejected before hitting upstream even when opted in.
	r := httptest.NewRequest(http.MethodPost, "/v1/images/generations", strings.NewReader(`{"model":"gpt-5.6-reasoning","prompt":"a red apple"}`))
	w := httptest.NewRecorder()
	s.imageGenerations(w, r)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "does not support image generation") {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}

	// Chat completions still rejects image models cleanly when opted in.
	rc := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"flux-3","messages":[{"role":"user","content":"draw a cat"}]}`))
	wc := httptest.NewRecorder()
	s.openaiChat(wc, rc)
	if wc.Code != http.StatusBadRequest || !strings.Contains(wc.Body.String(), "must use /v1/images/generations") {
		t.Fatalf("status=%d body=%s", wc.Code, wc.Body.String())
	}

	// Catalog still exposes only gpt-5.6-reasoning.
	if catalog := modelCatalog(); len(catalog) != 1 || catalog[0]["id"] != "gpt-5.6-reasoning" {
		t.Fatalf("unexpected catalog: %#v", catalog)
	}
}

func TestChatRequestsDisableImageGenByDefault(t *testing.T) {
	cfg := runtimeSettings{LicenseType: "Starter", Scenario: "OfficeWebIncludedCopilot", FirstTokenTimeoutSeconds: 40}
	routerReq := buildRouterRequest("route", "magic", oaiReq{}, cfg, chathubLocale{Locale: "zh-cn"})
	if !routerReq.DisableImageGen {
		t.Fatal("expected DisableImageGen=true on router request when image generation is disabled")
	}
	answerReq := buildAnswerRequest("[user]\nhi", "magic", oaiReq{}, agentLedger{}, "router", "", cfg, chathub.FeatureFlags{}, chathubLocale{}, false)
	if !answerReq.DisableImageGen {
		t.Fatal("expected DisableImageGen=true on answer request when image generation is disabled")
	}
	rulePrompt := applyDisabledImageGenRule("[user]\n生成图片 大海的风景")
	if !strings.Contains(rulePrompt, "IMAGE GENERATION RULE:") {
		t.Fatalf("expected IMAGE GENERATION RULE in prompt: %s", rulePrompt)
	}
	if applyDisabledImageGenRule(rulePrompt) != rulePrompt {
		t.Fatal("applyDisabledImageGenRule duplicated rule")
	}
	sysPrompt := applyDisabledImageGenRule("[system]\nYou are Codex.\n[user]\n生成图片 大海的风景")
	if !strings.HasPrefix(sysPrompt, "[system]\nIMAGE GENERATION RULE:") {
		t.Fatalf("expected IMAGE GENERATION RULE at top of [system]: %s", sysPrompt)
	}
	if applyDisabledImageGenRule(sysPrompt) != sysPrompt {
		t.Fatal("applyDisabledImageGenRule duplicated system rule")
	}
}

func TestDisabledImageGenerationFastPathAndFalsePositiveGuards(t *testing.T) {
	cases := []struct {
		name     string
		messages []oaiMsg
		want     bool
		wantSub  string
	}{
		{
			name:     "zh_codex_prompt",
			messages: []oaiMsg{{Role: "user", Content: "生成图片 大海的风景"}},
			want:     true,
			wantSub:  "当前不支持生图功能",
		},
		{
			name:     "zh_draw_apple",
			messages: []oaiMsg{{Role: "user", Content: "帮我画一只红苹果"}},
			want:     true,
			wantSub:  "当前不支持生图功能",
		},
		{
			name:     "zh_wallpaper",
			messages: []oaiMsg{{Role: "user", Content: "请生成一张高清日落海边风景壁纸"}},
			want:     true,
			wantSub:  "当前不支持生图功能",
		},
		{
			name:     "en_generate_image",
			messages: []oaiMsg{{Role: "user", Content: "Generate an image of ocean scenery"}},
			want:     true,
			wantSub:  "not supported",
		},
		{
			name:     "en_draw_apple",
			messages: []oaiMsg{{Role: "user", Content: "draw a red apple"}},
			want:     true,
			wantSub:  "not supported",
		},
		{
			name:     "ja_draw_prompt",
			messages: []oaiMsg{{Role: "user", Content: "赤いりんごの絵を描いて"}},
			want:     true,
			wantSub:  "対応していません",
		},
		{
			name: "codex_wrappers_around_image_prompt",
			messages: []oaiMsg{
				{Role: "system", Content: strings.Repeat("Codex instructions. ", 800)},
				{Role: "user", Content: "<environment_context>\n<cwd>C:\\Users\\demo</cwd>\n</environment_context>\n生成图片 大海的风景"},
				{Role: "user", Content: "<turn_aborted>\nprev\n</turn_aborted>"},
			},
			want:    true,
			wantSub: "当前不支持生图功能",
		},
		{
			name:     "python_pillow_coding_prompt",
			messages: []oaiMsg{{Role: "user", Content: "用 Python Pillow 写一个生成图片缩略图的函数，只返回代码块。"}},
			want:     false,
		},
		{
			name:     "html_svg_drawing",
			messages: []oaiMsg{{Role: "user", Content: "用 HTML 和 SVG 画一只红色的苹果"}},
			want:     false,
		},
		{
			name:     "mermaid_flowchart",
			messages: []oaiMsg{{Role: "user", Content: "帮我用 Mermaid 画一个系统流程图"}},
			want:     false,
		},
		{
			name:     "image_compression_tool",
			messages: []oaiMsg{{Role: "user", Content: "创建一个图片压缩工具"}},
			want:     false,
		},
		{
			name:     "why_cannot_generate_question",
			messages: []oaiMsg{{Role: "user", Content: "为什么现在不能生成图片了？"}},
			want:     false,
		},
		{
			name:     "prompt_writing_request",
			messages: []oaiMsg{{Role: "user", Content: "帮我写一段用于生成图片大海风景的提示词"}},
			want:     false,
		},
		{
			name:     "en_draw_flowchart",
			messages: []oaiMsg{{Role: "user", Content: "draw a flowchart showing the login sequence"}},
			want:     false,
		},
		{
			name:     "zh_geometry_math",
			messages: []oaiMsg{{Role: "user", Content: "画一个几何三角形证明全等"}},
			want:     false,
		},
		{
			name: "vision_ocr_with_attachment",
			messages: []oaiMsg{{
				Role: "user",
				Content: []any{
					map[string]any{"type": "input_text", "text": "帮我看看这张图片写了什么"},
					map[string]any{"type": "input_image", "image_url": "https://example.com/a.png"},
				},
			}},
			want: false,
		},
		{
			name: "tool_continuation_turn",
			messages: []oaiMsg{
				{Role: "user", Content: "生成图片"},
				{Role: "assistant", ToolCalls: []map[string]any{{"id": "call_1", "type": "function"}}},
				{Role: "tool", ToolCallID: "call_1", Content: "ok"},
			},
			want: false,
		},
		{
			name:     "long_prompt_skips_fast_path",
			messages: []oaiMsg{{Role: "user", Content: "生成图片 " + strings.Repeat("风景描写", 80)}},
			want:     false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ans, ok := disabledImageGenerationAnswer(tc.messages)
			if ok != tc.want {
				t.Fatalf("disabledImageGenerationAnswer() ok=%t, want %t (ans=%q)", ok, tc.want, ans)
			}
			if tc.want && !strings.Contains(ans, tc.wantSub) {
				t.Fatalf("answer=%q missing %q", ans, tc.wantSub)
			}
		})
	}

	t.Setenv("M365_ENABLE_IMAGE_GENERATION", "true")
	if ans, ok := disabledImageGenerationAnswer([]oaiMsg{{Role: "user", Content: "生成图片 大海的风景"}}); ok || ans != "" {
		t.Fatalf("expected fast path disabled when M365_ENABLE_IMAGE_GENERATION=true, got (%q, %t)", ans, ok)
	}
}

func TestCodexResponsesAndChatShortCircuitImagePromptLocally(t *testing.T) {
	t.Setenv("M365_DATA_DIR", t.TempDir())
	s := &Server{
		settings:         &settingsStore{v: defaultRuntimeSettings()},
		usage:            openUsageLog(),
		responseMessages: map[string]map[string]*RespNode{},
	}
	largeInst := "You are Codex CLI.\n" + strings.Repeat("Follow workspace and tool rules.\n", 600)

	t.Run("codex_responses_stream_large_instructions", func(t *testing.T) {
		payload := map[string]any{
			"model":        "gpt-5.6-reasoning",
			"stream":       true,
			"instructions": largeInst,
			"input": []any{
				map[string]any{
					"type": "message",
					"role": "user",
					"content": []any{
						map[string]any{"type": "input_text", "text": "<environment_context>\n<cwd>C:\\Users\\demo</cwd>\n</environment_context>"},
					},
				},
				map[string]any{
					"type": "message",
					"role": "user",
					"content": []any{
						map[string]any{"type": "input_text", "text": "生成图片 大海的风景"},
					},
				},
			},
			"tools": []any{
				map[string]any{
					"type":        "function",
					"name":        "exec_command",
					"description": "Run command",
					"parameters":  map[string]any{"type": "object"},
				},
			},
		}
		raw, _ := json.Marshal(payload)
		r := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(raw))
		w := httptest.NewRecorder()
		s.responses(w, r)
		body := w.Body.String()
		if w.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", w.Code, body)
		}
		if !strings.Contains(body, "当前不支持生图功能") || !strings.Contains(body, "event: response.completed") {
			t.Fatalf("expected immediate localized completion in responses stream, got: %s", body)
		}
		if strings.Contains(body, "event: response.failed") {
			t.Fatalf("unexpected response.failed: %s", body)
		}
	})

	t.Run("responses_non_stream", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.6-reasoning","input":"生成图片 大海的风景"}`))
		w := httptest.NewRecorder()
		s.responses(w, r)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "当前不支持生图功能") {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("chat_completions_non_stream", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"gpt-5.6-reasoning","messages":[{"role":"user","content":"画一只红苹果"}]}`))
		w := httptest.NewRecorder()
		s.openaiChat(w, r)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "当前不支持生图功能") {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("anthropic_messages_non_stream", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{"model":"gpt-5.6-reasoning","max_tokens":128,"messages":[{"role":"user","content":"Generate an image of sunset"}]}`))
		w := httptest.NewRecorder()
		s.anthropicMessages(w, r)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Image generation is not supported") {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
	})
}

