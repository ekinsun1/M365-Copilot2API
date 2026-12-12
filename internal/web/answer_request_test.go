package web

import (
	"encoding/json"
	"strings"
	"testing"

	"m365-copilot2api/internal/chathub"
)

func answerRequestTestBody() oaiReq {
	return oaiReq{
		ConversationID: "conversation-1",
		SessionID:      "session-1",
		Tools: []chathub.Tool{{
			Type:     "function",
			Function: json.RawMessage(`{"name":"read_file","parameters":{"type":"object"}}`),
		}},
		ToolChoice: "auto",
	}
}

func TestBuildAnswerRequestRouterOmitsNativePluginsAndDisablesSandbox(t *testing.T) {
	req := buildAnswerRequest("[user]\nhello", "magic", answerRequestTestBody(), agentLedger{}, "router", "", runtimeSettings{}, chathub.FeatureFlags{}, chathubLocale{}, false)
	if len(req.Tools) != 0 || req.ToolChoice != nil {
		t.Fatalf("router answer leaked native tools: tools=%d choice=%#v", len(req.Tools), req.ToolChoice)
	}
	if req.MCPServerURL != "" {
		t.Fatalf("router answer leaked MCP URL: %q", req.MCPServerURL)
	}
	if !req.DisableCodeInterpreter {
		t.Fatal("expected DisableCodeInterpreter=true when client declares tools")
	}
	if req.DisableWebSearch {
		t.Fatal("expected DisableWebSearch=false so built-in BingWebSearch remains active")
	}
	if req.Text != "[user]\nhello" {
		t.Fatalf("empty ledger changed answer prompt: %q", req.Text)
	}
}

func TestBuildAnswerRequestNativeForwardsTools(t *testing.T) {
	req := buildAnswerRequest("[user]\nhello", "magic", answerRequestTestBody(), agentLedger{}, "native", "", runtimeSettings{}, chathub.FeatureFlags{}, chathubLocale{}, false)
	if len(req.Tools) != 1 || req.ToolChoice != "auto" {
		t.Fatalf("native answer lost tools: tools=%d choice=%#v", len(req.Tools), req.ToolChoice)
	}
}

func TestBuildAnswerRequestAddsCompletedRuleWithoutLeakingEvidenceLedger(t *testing.T) {
	ledger := agentLedger{Completed: []toolEvidence{{ID: "call_1", Name: "read_file", Arguments: `{}`, Result: "ok"}}}
	req := buildAnswerRequest("[user]\nsummarize", "magic", answerRequestTestBody(), ledger, "router", "", runtimeSettings{}, chathub.FeatureFlags{}, chathubLocale{}, false)
	if strings.Contains(req.Text, "EVIDENCE_LEDGER:") {
		t.Fatalf("evidence ledger must not be duplicated into answer prompt: %s", req.Text)
	}
	if !strings.Contains(req.Text, "FINAL ANSWER RULE:") || !strings.Contains(req.Text, "search the web directly") || !strings.Contains(req.Text, "/mnt/data") {
		t.Fatalf("answer prompt missing expected final answer / anti-sandbox rule: %s", req.Text)
	}
}

func TestBuildAnswerRequestMCPForwardsTools(t *testing.T) {
	req := buildAnswerRequest("[user]\nhello", "magic", answerRequestTestBody(), agentLedger{}, "router", "http://127.0.0.1:4142/v1/mcp/sse", runtimeSettings{}, chathub.FeatureFlags{}, chathubLocale{}, false)
	if len(req.Tools) != 1 || req.ToolChoice != "auto" {
		t.Fatalf("MCP answer lost tools: tools=%d choice=%#v", len(req.Tools), req.ToolChoice)
	}
	if req.MCPServerURL != "http://127.0.0.1:4142/v1/mcp/sse" {
		t.Fatalf("MCP URL not set: %q", req.MCPServerURL)
	}
}
