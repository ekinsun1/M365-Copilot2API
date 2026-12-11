package web

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"m365-copilot2api/internal/chathub"
)

func TestModelToolRouterPromptStripsContinuationAndAppendsClosingRule(t *testing.T) {
	rawPrompt := "[user]\n请审核这份合同\n[tool result id=call_1]\nok\n\n[continuation]\nThe tool result above was returned by the caller's environment. Continue fulfilling the user's task (请审核这份合同): invoke the next tool if more steps or error recovery are needed, or provide the final answer."
	out := modelToolRouterPrompt(rawPrompt, testTools(), "auto")
	if strings.Contains(out, "[continuation]") || strings.Contains(out, "or provide the final answer.") {
		t.Fatalf("continuation block was not stripped: %s", out)
	}
	if !strings.Contains(out, "请审核这份合同") || !strings.Contains(out, "[tool result id=call_1]") {
		t.Fatalf("conversation context lost: %s", out)
	}
	closingIdx := strings.Index(out, "[ROUTER OUTPUT ONLY")
	if closingIdx < 0 || !strings.HasSuffix(strings.TrimSpace(out), "after `NO_TOOL_NEEDED`.") {
		t.Fatalf("missing closing router reminder: %s", out)
	}

	ledger := buildAgentLedger([]oaiMsg{
		{Role: "assistant", ToolCalls: []map[string]any{{"id": "c1", "type": "function", "function": map[string]any{"name": "get_weather", "arguments": "{\"city\":\"Beijing\"}"}}}},
		{Role: "tool", ToolCallID: "c1", Content: "sunny"},
	})
	withLedger := modelToolRouterPrompt(rawPrompt+"\n"+ledger.RouterContext(), testTools(), "auto")
	if strings.Contains(withLedger, "[continuation]") {
		t.Fatalf("continuation block survived ledger concatenation: %s", withLedger)
	}
	ledgerIdx := strings.Index(withLedger, "EVIDENCE_LEDGER:")
	closingIdx2 := strings.Index(withLedger, "[ROUTER OUTPUT ONLY")
	if ledgerIdx < 0 || closingIdx2 < ledgerIdx {
		t.Fatalf("expected EVIDENCE_LEDGER before closing reminder: %s", withLedger)
	}
}

func TestAgentLedgerRouterContextBoundsLargeHistory(t *testing.T) {
	msgs := make([]oaiMsg, 0, 100)
	for i := 0; i < 47; i++ {
		id := fmt.Sprintf("call_%02d", i)
		args := fmt.Sprintf(`{"idx":%d,"pad":%q}`, i, strings.Repeat("a", 500))
		msgs = append(msgs,
			oaiMsg{Role: "assistant", ToolCalls: []map[string]any{{"id": id, "type": "function", "function": map[string]any{"name": "read_file", "arguments": args}}}},
			oaiMsg{Role: "tool", ToolCallID: id, Content: strings.Repeat("z", 4000)},
		)
	}
	for i := 47; i < 50; i++ {
		id := fmt.Sprintf("call_%02d", i)
		msgs = append(msgs,
			oaiMsg{Role: "assistant", ToolCalls: []map[string]any{{"id": id, "type": "function", "function": map[string]any{"name": "exec_cmd", "arguments": `{"cmd":"bad"}`}}}},
			oaiMsg{Role: "tool", ToolCallID: id, Content: "exit code 1: failed"},
		)
	}
	l := buildAgentLedger(msgs)
	ctx := l.RouterContext()
	if len(ctx) >= 25000 {
		t.Fatalf("RouterContext too large: %d bytes", len(ctx))
	}
	if !strings.Contains(ctx, `"omitted_earlier_completed":26`) {
		t.Fatalf("missing omitted_earlier_completed count in: %s", ctx)
	}
	if strings.Contains(ctx, `"call_00"`) {
		t.Fatalf("oldest completed call should have been omitted: %s", ctx)
	}
	if !strings.Contains(ctx, `"call_49"`) {
		t.Fatalf("most recent call missing from RouterContext: %s", ctx)
	}
	if !l.RepeatedFailure || !strings.Contains(ctx, "change strategy") {
		t.Fatalf("expected RepeatedFailure hint preserved: repeated=%t ctx=%s", l.RepeatedFailure, ctx)
	}
}

func TestShouldAbortRouterProse(t *testing.T) {
	toolNames := []string{"write_file", "read_file", "bash"}
	cases := []struct {
		name string
		text string
		want bool
	}{
		{name: "short_prose", text: strings.Repeat("a", 800), want: false},
		{name: "long_prose", text: strings.Repeat("合", 500), want: true},
		{name: "large_call_tool", text: fmt.Sprintf("CALL_TOOL: write_file({\"content\":%q})", strings.Repeat("x", 3000)), want: false},
		{name: "preamble_then_call_tool", text: fmt.Sprintf("Writing file now.\nCALL_TOOL: write_file({\"content\":%q})", strings.Repeat("x", 3000)), want: false},
		{name: "large_json_calls", text: fmt.Sprintf(`{"calls":[{"name":"write_file","arguments":{"content":%q}}]}`, strings.Repeat("x", 3000)), want: false},
		{name: "fenced_tool_call", text: "```write_file\n" + fmt.Sprintf(`{"content":%q}`, strings.Repeat("x", 3000)) + "\n```", want: false},
		{name: "exact_no_tool", text: "NO_TOOL_NEEDED", want: false},
		{name: "no_tool_plus_ramble", text: "NO_TOOL_NEEDED\n" + strings.Repeat(" explanation", 40), want: true},
		{name: "no_tool_plus_bash_fence_ramble", text: "NO_TOOL_NEEDED\n" + strings.Repeat("说明文字", 30) + "\n```bash\nnpm run dev\n```\n", want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldAbortRouterProse(tc.text, toolNames); got != tc.want {
				t.Fatalf("shouldAbortRouterProse(%s) = %t, want %t (len=%d)", tc.name, got, tc.want, len(tc.text))
			}
		})
	}
}

func TestWriteToolResponseSSEWorksAfterPrecommittedKeepalive(t *testing.T) {
	rec := httptest.NewRecorder()
	sw := newSSEWriter(rec, nil)
	if err := sw.raw(": keepalive\n\n"); err != nil {
		t.Fatal(err)
	}
	calls := []detectedToolCall{{
		ID:        "call_1",
		Type:      "function",
		Name:      "read_file",
		Arguments: json.RawMessage(`{"path":"contract.docx"}`),
	}}
	if err := writeToolResponseSSE(sw, "chatcmpl-test", "gpt-5.6-reasoning", true, calls, chathub.Result{}); err != nil {
		t.Fatal(err)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}
	if xab := rec.Header().Get("X-Accel-Buffering"); xab != "no" {
		t.Fatalf("X-Accel-Buffering = %q, want no", xab)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, ": keepalive\n\n") {
		t.Fatalf("expected leading keepalive, got %q", body)
	}
	for _, want := range []string{`"tool_calls"`, `"finish_reason":"tool_calls"`, `"usage"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in SSE body: %s", want, body)
		}
	}
	if !strings.HasSuffix(body, "data: [DONE]\n\n") {
		t.Fatalf("expected trailing [DONE], got %q", body)
	}
}

func TestMarkAccountResultTreatsRouterProseAbortAsHealthy(t *testing.T) {
	s := &Server{accountPool: newAccountHealth()}
	s.markAccountResult("acc-1", errRouterProseAbort)
	if !s.accountPool.Available("acc-1") {
		t.Fatal("expected account to remain available after errRouterProseAbort")
	}
}

func TestConvCacheDisabledWhenTTLZeroOrAfterResponse(t *testing.T) {
	clearEnv := func(t *testing.T) {
		t.Helper()
		t.Setenv("M365_CONV_CACHE", "")
		t.Setenv("M365_SESSION_TTL_MINUTES", "")
		t.Setenv("M365_CONTEXT_TTL_MINUTES", "")
		t.Setenv("M365_CLEANUP_MODE", "")
	}

	disabledCases := []struct {
		name string
		key  string
		val  string
	}{
		{name: "session_ttl_zero", key: "M365_SESSION_TTL_MINUTES", val: "0"},
		{name: "context_ttl_zero", key: "M365_CONTEXT_TTL_MINUTES", val: "0"},
		{name: "cleanup_after_response", key: "M365_CLEANUP_MODE", val: "after_response"},
		{name: "conv_cache_false", key: "M365_CONV_CACHE", val: "false"},
	}

	for _, tc := range disabledCases {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv(tc.key, tc.val)
			s := &Server{convCache: newConversationCache()}
			if s.convCacheEnabled() {
				t.Fatalf("expected convCacheEnabled()=false when %s=%s", tc.key, tc.val)
			}
			s.storeConvCache("acc1", "gpt-5.6-reasoning", chathub.Result{ConversationID: "conv1", SessionID: "sess1"}, "Gpt_5_6_Reasoning", []oaiMsg{{Role: "user", Content: "hi"}}, false)
			if got := s.convCache.Lookup("acc1", "gpt-5.6-reasoning"); got != nil {
				t.Fatalf("expected Lookup()=nil when disabled, got %+v", got)
			}
		})
	}

	t.Run("enabled_with_positive_ttl", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("M365_SESSION_TTL_MINUTES", "120")
		t.Setenv("M365_CONTEXT_TTL_MINUTES", "120")
		t.Setenv("M365_CLEANUP_MODE", "max_age")
		t.Setenv("M365_SESSION_CACHE", filepath.Join(t.TempDir(), "sessions.json"))
		s := &Server{
			convCache:       newConversationCache(),
			sessionResolver: openSessionResolver(),
		}
		if !s.convCacheEnabled() {
			t.Fatal("expected convCacheEnabled()=true when positive TTL configured")
		}
		s.storeConvCache("acc1", "gpt-5.6-reasoning", chathub.Result{ConversationID: "conv1", SessionID: "sess1"}, "Gpt_5_6_Reasoning", []oaiMsg{{Role: "user", Content: "hi"}}, false)
		got := s.convCache.Lookup("acc1", "gpt-5.6-reasoning")
		if got == nil || got.ConversationID != "conv1" {
			t.Fatalf("expected stored conversation conv1, got %+v", got)
		}
	})
}

func TestAllowAnswerFenceToolCapture(t *testing.T) {
	cases := []struct {
		name         string
		planningMode string
		routerRan    bool
		hasTools     bool
		toolChoice   any
		want         bool
	}{
		{name: "router_ran_blocks_answer_fences", planningMode: "router", routerRan: true, hasTools: true, toolChoice: "auto", want: false},
		{name: "router_without_tools_disallowed", planningMode: "router", routerRan: false, hasTools: false, toolChoice: "auto", want: false},
		{name: "router_choice_none_disallowed", planningMode: "router", routerRan: false, hasTools: true, toolChoice: "none", want: false},
		{name: "native_with_tools_allowed", planningMode: "native", routerRan: false, hasTools: true, toolChoice: "auto", want: true},
		{name: "native_choice_none_disallowed", planningMode: "native", routerRan: false, hasTools: true, toolChoice: "none", want: false},
		{name: "native_without_tools_disallowed", planningMode: "native", routerRan: false, hasTools: false, toolChoice: "auto", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := allowAnswerFenceToolCapture(tc.planningMode, tc.routerRan, tc.hasTools, tc.toolChoice); got != tc.want {
				t.Fatalf("allowAnswerFenceToolCapture(%q, %t, %t, %v) = %t, want %t", tc.planningMode, tc.routerRan, tc.hasTools, tc.toolChoice, got, tc.want)
			}
		})
	}
}

func TestParseModelToolDecisionNoToolNeededBeatsFencedBash(t *testing.T) {
	tools := []map[string]any{{
		"type": "function",
		"function": map[string]any{
			"name": "bash",
			"parameters": map[string]any{
				"type":       "object",
				"properties": map[string]any{"command": map[string]any{"type": "string"}},
				"required":   []any{"command"},
			},
		},
	}}

	raw := "NO_TOOL_NEEDED\n\n本地运行：\n```bash\nnpm install\nnpm run dev\n```\n"
	calls, ok := parseModelToolDecision(raw, tools, "auto")
	if !ok || len(calls) != 0 {
		t.Fatalf("expected NO_TOOL_NEEDED with example bash fence to parse as 0 calls, got ok=%v calls=%#v", ok, calls)
	}
}
