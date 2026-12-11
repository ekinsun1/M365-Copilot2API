package web

import (
	"encoding/json"
	"strings"
	"testing"

	"m365-copilot2api/internal/chathub"
)

func TestBuiltinWebSearchToolsInProtocolCompatAndNormalize(t *testing.T) {
	anth := anthropicRequest{
		Model:    "claude-sonnet",
		Messages: []anthropicMessage{{Role: "user", Content: "latest Go release news"}},
		Tools: []anthropicTool{
			{Type: "web_search_20250305", Name: "web_search"},
			{Name: "read_file", Description: "read", InputSchema: map[string]any{"type": "object"}},
		},
	}
	o, err := anth.openAI()
	if err != nil {
		t.Fatalf("anthropic openAI failed: %v", err)
	}
	if !o.ForceWebSearch {
		t.Fatal("expected ForceWebSearch=true for anthropic web_search tool")
	}
	if len(o.Tools) != 1 {
		t.Fatalf("expected only read_file in client tools, got %#v", o.Tools)
	}

	resp := responsesRequest{
		Model: "gpt-5.6-sol",
		Input: "today's weather",
		Tools: []map[string]any{
			{"type": "web_search_preview"},
			{"type": "function", "name": "bash", "parameters": map[string]any{"type": "object"}},
		},
	}
	ro, err := resp.openAI()
	if err != nil {
		t.Fatalf("responses openAI failed: %v", err)
	}
	if !ro.ForceWebSearch || len(ro.Tools) != 1 {
		t.Fatalf("unexpected responses conversion: force=%t tools=%d", ro.ForceWebSearch, len(ro.Tools))
	}

	direct := oaiReq{
		Model: "gpt-5.6-sol",
		Tools: []chathub.Tool{
			{Type: "web_search"},
			{Type: "function", Function: json.RawMessage(`{"name":"bash"}`)},
		},
	}
	normalizeLegacyTools(&direct)
	if !direct.ForceWebSearch || len(direct.Tools) != 1 {
		t.Fatalf("normalizeLegacyTools did not filter builtin web_search: force=%t tools=%d", direct.ForceWebSearch, len(direct.Tools))
	}
}

func TestIncrementalSliceStartRewindsOnToolOnlySuffix(t *testing.T) {
	msgs := []oaiMsg{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "create hello.txt"},
		{Role: "assistant", ToolCalls: []map[string]any{{"id": "c1", "type": "function", "function": map[string]any{"name": "bash", "arguments": "{}"}}}},
		{Role: "tool", ToolCallID: "c1", Content: "exit code 1"},
	}
	if got := incrementalSliceStart(msgs, 3); got != 1 {
		t.Fatalf("incrementalSliceStart=%d want 1 (rewind to user turn)", got)
	}
	flat, _ := flattenPromptMessages(msgs[1:], nil)
	if !hasActionableTurn(flat) || !strings.Contains(flat, "create hello.txt") || !strings.Contains(flat, "[continuation]") {
		t.Fatalf("unexpected flattened continuation prompt: %s", flat)
	}

	nextUserMsgs := append(append([]oaiMsg(nil), msgs...), oaiMsg{Role: "user", Content: "now verify"})
	if got := incrementalSliceStart(nextUserMsgs, 4); got != 4 {
		t.Fatalf("incrementalSliceStart with new user turn=%d want 4", got)
	}
}

func TestBuildRouterRequestDisablesSandboxAndWebSearch(t *testing.T) {
	cfg := runtimeSettings{
		LicenseType:              "Starter",
		Scenario:                 "OfficeWebIncludedCopilot",
		FirstTokenTimeoutSeconds: 40,
	}
	req := buildRouterRequest("route this", "magic", oaiReq{}, cfg, chathubLocale{Locale: "zh-cn"})
	if !req.DisableCodeInterpreter || !req.DisableWebSearch || !req.DisableMemory {
		t.Fatalf("router request flags incorrect: %+v", req)
	}
}

func TestPublicIdentityStreamFilterFlushPreservesUnpunctuatedTail(t *testing.T) {
	t.Setenv("M365_PUBLIC_IDENTITY_POLICY", "true")
	f := newPublicIdentityStreamFilter("gpt-5.6-sol")
	var out strings.Builder
	out.WriteString(f.Push("Hello world. "))
	out.WriteString(f.Push("final tail without punctuation"))
	out.WriteString(f.Flush())
	if got := out.String(); got != "Hello world. final tail without punctuation" {
		t.Fatalf("stream flush lost tail: %q", got)
	}
}

func TestFencedToolCallsIgnoresCommentOnlyShellAndSupportsGenericToolCall(t *testing.T) {
	tools := []map[string]any{
		{"type": "function", "function": map[string]any{"name": "bash"}},
		{"type": "function", "function": map[string]any{"name": "read_file"}},
	}
	if calls := fencedToolCalls("```bash\n# just a comment\n```", tools, "auto"); len(calls) != 0 {
		t.Fatalf("comment-only shell block should not emit tool call: %#v", calls)
	}
	calls := fencedToolCalls("```tool_call\n{\"name\":\"read_file\",\"arguments\":{\"file_path\":\"go.mod\"}}\n```", tools, "auto")
	if len(calls) != 1 || calls[0].Name != "read_file" {
		t.Fatalf("generic tool_call fence failed: %#v", calls)
	}
}
