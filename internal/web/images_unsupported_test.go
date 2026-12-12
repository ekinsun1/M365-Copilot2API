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
}


