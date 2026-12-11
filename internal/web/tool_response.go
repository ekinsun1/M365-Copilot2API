package web

import (
	"m365-copilot2api/internal/chathub"
	"net/http"
	"time"
	"unicode/utf8"
)

func toolResponseTokenUsage(calls []detectedToolCall, res chathub.Result) (int64, int64) {
	pt := EstimateTokens(res.Text)
	for _, tc := range calls {
		pt += EstimateTokens(string(tc.Arguments))
	}
	ct := EstimateTokens(res.Text)
	return pt, ct
}

func writeToolResponseSSE(sw *sseWriter, id, model string, sendUsage bool, calls []detectedToolCall, res chathub.Result) error {
	pt, ct := toolResponseTokenUsage(calls, res)
	emit := func(v any) {
		_ = sw.data(mustJSON(v))
	}
	base := func(delta map[string]any, finish any) map[string]any {
		return map[string]any{"id": id, "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": model, "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
	}
	firstDelta := map[string]any{"role": "assistant", "content": nil}
	if reasoning := sanitizePublicReasoningText(res.Reasoning); reasoning != "" {
		firstDelta["reasoning_content"] = reasoning
	}
	emit(base(firstDelta, nil))
	const chunkSize = 512
	for i, tc := range calls {
		typ := tc.Type
		if typ == "" {
			typ = "function"
		}
		isLast := i == len(calls)-1
		emit(base(map[string]any{"tool_calls": []any{map[string]any{"index": i, "id": tc.ID, "type": typ, "function": map[string]any{"name": tc.Name, "arguments": ""}}}}, nil))
		args := string(tc.Arguments)
		for off := 0; off < len(args); {
			end := off + chunkSize
			if end > len(args) {
				end = len(args)
			}
			for end < len(args) && !utf8.RuneStart(args[end]) {
				end++
			}
			argChunk := args[off:end]
			isLastArgChunk := end >= len(args)
			var finish any
			if isLast && isLastArgChunk {
				finish = "tool_calls"
			}
			emit(base(map[string]any{"tool_calls": []any{map[string]any{"index": i, "function": map[string]any{"arguments": argChunk}}}}, finish))
			off = end
		}
		if len(args) == 0 && isLast {
			emit(base(map[string]any{}, "tool_calls"))
		}
	}
	if sendUsage {
		usageChunk := map[string]any{"id": id, "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": model, "choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": nil}}, "usage": map[string]any{"prompt_tokens": pt, "completion_tokens": ct, "total_tokens": pt + ct}}
		_ = sw.data(mustJSON(usageChunk))
	}
	_ = sw.raw("data: [DONE]\n\n")
	return nil
}

func writeToolResponse(w http.ResponseWriter, id, model string, stream bool, sendUsage bool, calls []detectedToolCall, res chathub.Result) error {
	if stream {
		flusher, _ := w.(http.Flusher)
		return writeToolResponseSSE(newSSEWriter(w, flusher), id, model, sendUsage, calls, res)
	}
	toolCalls := toolCallMaps(calls)
	msg := map[string]any{"role": "assistant", "content": nil, "tool_calls": toolCalls}
	if res.Reasoning != "" {
		if reasoning := sanitizePublicReasoningText(res.Reasoning); reasoning != "" {
			msg["reasoning_content"] = reasoning
		}
	}
	pt, ct := toolResponseTokenUsage(calls, res)
	jsonOut(w, map[string]any{"id": id, "object": "chat.completion", "created": time.Now().Unix(), "model": model, "choices": []any{map[string]any{"index": 0, "message": msg, "finish_reason": "tool_calls"}}, "m365": compatM365Metadata(res), "usage": map[string]any{"prompt_tokens": pt, "completion_tokens": ct, "total_tokens": pt + ct}})
	return nil
}
