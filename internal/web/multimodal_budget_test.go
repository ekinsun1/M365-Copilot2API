package web

import (
	"strings"
	"testing"
)

func TestSlidingWindowDoesNotCountLargeBase64ImageAsTextTokens(t *testing.T) {
	largeDataURL := "data:image/jpeg;base64," + strings.Repeat("A", 1200000)
	msgs := []oaiMsg{
		{
			Role: "user",
			Content: []any{
				map[string]any{"type": "input_text", "text": "describe this photo"},
				map[string]any{"type": "input_image", "image_url": largeDataURL},
			},
		},
	}

	got, truncated, err := slidingWindow(msgs, 8192)
	if err != nil {
		t.Fatalf("slidingWindow failed on image payload: %v", err)
	}
	if truncated || len(got) != 1 {
		t.Fatalf("unexpected truncation: truncated=%v len=%d", truncated, len(got))
	}
	if tok := estimateMessageTokens(msgs[0], estimateBudgetTokens); tok >= 2000 {
		t.Fatalf("image message estimated too high: %d", tok)
	}
}

func TestResponsesUsageDoesNotCountBase64ImagePayloadAsTextTokens(t *testing.T) {
	largeDataURL := "data:image/jpeg;base64," + strings.Repeat("B", 1200000)
	msgs := []oaiMsg{
		{
			Role: "user",
			Content: []any{
				map[string]any{"type": "input_text", "text": "describe"},
				map[string]any{"type": "input_image", "image_url": largeDataURL},
			},
		},
	}

	est := estimateResponsesUsage("gpt-5.6-reasoning", msgs, nil, nil, "")
	in, _ := est.Values["input_tokens"].(int)
	if in <= 0 || in >= 2000 {
		t.Fatalf("unexpected input_tokens=%d for image message", in)
	}
}

func TestFlattenPromptMessagesPreservesToolImageAttachmentsAndStructuredJSON(t *testing.T) {
	imgURL := "data:image/png;base64," + strings.Repeat("C", 1200)
	msgs := []oaiMsg{
		{Role: "user", Content: "inspect results"},
		{
			Role: "assistant",
			ToolCalls: []map[string]any{
				{"id": "call_img", "type": "function", "function": map[string]any{"name": "view_image", "arguments": `{}`}},
				{"id": "call_arr", "type": "function", "function": map[string]any{"name": "list_items", "arguments": `{}`}},
				{"id": "call_map", "type": "function", "function": map[string]any{"name": "stat", "arguments": `{}`}},
			},
		},
		{
			Role:       "tool",
			ToolCallID: "call_img",
			Content: []any{
				map[string]any{"type": "input_text", "text": "loaded preview"},
				map[string]any{"type": "input_image", "image_url": imgURL},
			},
		},
		{
			Role:       "tool",
			ToolCallID: "call_arr",
			Content:    []any{map[string]any{"status": "ok"}},
		},
		{
			Role:       "tool",
			ToolCallID: "call_map",
			Content:    map[string]any{"count": 2},
		},
	}

	prompt, atts := flattenPromptMessages(msgs, nil)
	if len(atts) != 1 || atts[0].Type != "image" || atts[0].URL != imgURL {
		t.Fatalf("unexpected attachments: %#v", atts)
	}
	if !strings.Contains(prompt, "loaded preview") {
		t.Fatalf("missing tool text in prompt: %s", prompt)
	}
	if strings.Contains(prompt, "base64,") {
		t.Fatalf("raw base64 leaked into prompt text")
	}
	if !strings.Contains(prompt, `[{"status":"ok"}]`) || !strings.Contains(prompt, `{"count":2}`) {
		t.Fatalf("structured JSON tool output lost: %s", prompt)
	}
}

func TestFlattenPromptMessagesBudgetedToolImageEndToEnd(t *testing.T) {
	largeDataURL := "data:image/jpeg;base64," + strings.Repeat("D", 1200000)
	req := responsesRequest{
		Model: "gpt-5.6-reasoning",
		Input: []any{
			map[string]any{"role": "user", "content": "read image"},
			map[string]any{"type": "custom_tool_call", "call_id": "call_exec_img", "name": "view_image", "input": "photo.jpg"},
			map[string]any{
				"type":    "custom_tool_call_output",
				"call_id": "call_exec_img",
				"output": []any{
					map[string]any{"type": "input_text", "text": "image attached"},
					map[string]any{"type": "input_image", "image_url": largeDataURL},
				},
			},
		},
	}
	oai, err := req.openAI()
	if err != nil {
		t.Fatalf("openAI failed: %v", err)
	}
	prompt, atts, truncated, err := flattenPromptMessagesBudgeted(oai.Messages, oai.Attachments, 8192)
	if err != nil {
		t.Fatalf("flattenPromptMessagesBudgeted failed: %v", err)
	}
	if truncated {
		t.Fatalf("unexpected truncation")
	}
	if len(atts) != 1 || atts[0].URL != largeDataURL {
		t.Fatalf("expected 1 image attachment preserved, got %d", len(atts))
	}
	if strings.Contains(prompt, strings.Repeat("D", 100)) {
		t.Fatalf("base64 payload leaked into prompt")
	}
}

func TestFlattenPromptMessagesMarksCurrentTurnAttachments(t *testing.T) {
	msgs := []oaiMsg{
		{
			Role: "user",
			Content: []any{
				map[string]any{"type": "input_text", "text": "first"},
				map[string]any{"type": "input_image", "image_url": "data:image/jpeg;base64,AAAA"},
			},
		},
		{Role: "assistant", Content: "first answer"},
		{
			Role: "user",
			Content: []any{
				map[string]any{"type": "input_text", "text": "second"},
				map[string]any{"type": "input_image", "image_url": "data:image/jpeg;base64,BBBB"},
			},
		},
	}
	_, atts := flattenPromptMessages(msgs, nil)
	if len(atts) != 2 {
		t.Fatalf("expected 2 attachments, got %d", len(atts))
	}
	if atts[0].FromCurrentTurn {
		t.Fatalf("expected earlier turn attachment FromCurrentTurn=false")
	}
	if !atts[1].FromCurrentTurn {
		t.Fatalf("expected current turn attachment FromCurrentTurn=true")
	}
}
