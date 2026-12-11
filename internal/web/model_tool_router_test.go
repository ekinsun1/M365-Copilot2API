package web

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseModelToolDecisionAutoAndParallel(t *testing.T) {
	calls, ok := parseModelToolDecision(`{"calls":[{"name":"get_weather","arguments":{"city":"Beijing"}},{"name":"get_time","arguments":{"city":"Beijing"}}]}`, testTools(), "auto")
	if !ok || len(calls) != 2 {
		t.Fatalf("calls=%v ok=%v", calls, ok)
	}
}

func TestParseModelToolDecisionNoCall(t *testing.T) {
	calls, ok := parseModelToolDecision(`{"calls":[]}`, testTools(), "auto")
	if !ok || len(calls) != 0 {
		t.Fatalf("calls=%v ok=%v", calls, ok)
	}
}

func TestModelToolRouterPromptMarksCompletedResults(t *testing.T) {
	p := modelToolRouterPrompt(`assistant tool_calls: [...]
tool[call_x]: 2026-07-18`, testTools(), "auto")
	if !strings.Contains(p, "Completed evidence must not be repeated") || !strings.Contains(p, "tool[call_x]: 2026-07-18") || !strings.Contains(p, "unfinished work remains") {
		t.Fatalf("missing multi-turn evidence constraint: %s", p)
	}
	if !strings.Contains(p, "/mnt/data") || !strings.Contains(p, "NO_TOOL_NEEDED") {
		t.Fatalf("missing anti-sandbox or web-search routing rule: %s", p)
	}
}

func TestParseModelToolDecisionRejectsBadSchema(t *testing.T) {
	calls, ok := parseModelToolDecision("```json\n{\"calls\":[{\"name\":\"get_weather\",\"arguments\":{\"city\":2}}]}\n```", testTools(), "auto")
	if !ok || len(calls) != 0 {
		t.Fatalf("calls=%v ok=%v", calls, ok)
	}
}

func TestParseModelToolDecisionMultiCallProseParensAndAliases(t *testing.T) {
	tools := []map[string]any{
		{
			"type": "function",
			"function": map[string]any{
				"name": "bash",
				"parameters": map[string]any{
					"type":                 "object",
					"properties":           map[string]any{"command": map[string]any{"type": "string"}, "description": map[string]any{"type": "string"}},
					"required":             []any{"command", "description"},
					"additionalProperties": false,
				},
			},
		},
		{
			"type": "function",
			"function": map[string]any{
				"name": "read_file",
				"parameters": map[string]any{
					"type":       "object",
					"properties": map[string]any{"file_path": map[string]any{"type": "string"}},
					"required":   []any{"file_path"},
				},
			},
		},
	}

	raw := "Sure, let's check both:\n- CALL_TOOL: bash({\"cmd\":\"echo (hello world)\",\"extra\":1})\n- CALL_TOOL: read_file({\"path\":\"D:/Workspace/a.txt\"})\nNO_TOOL_NEEDED"
	calls, ok := parseModelToolDecision(raw, tools, "auto")
	if !ok || len(calls) != 2 {
		t.Fatalf("expected 2 calls, got ok=%v calls=%#v", ok, calls)
	}
	if calls[0].Name != "bash" {
		t.Fatalf("first call=%q want bash", calls[0].Name)
	}
	var bashArgs map[string]any
	if err := json.Unmarshal(calls[0].Arguments, &bashArgs); err != nil {
		t.Fatalf("unmarshal bash args: %v", err)
	}
	if bashArgs["command"] != "echo (hello world)" || bashArgs["description"] != "Execute tool action" {
		t.Fatalf("unexpected normalized bash args: %#v", bashArgs)
	}
	if _, hasExtra := bashArgs["extra"]; hasExtra {
		t.Fatalf("additionalProperties=false should strip extra key: %#v", bashArgs)
	}
	var readArgs map[string]any
	if err := json.Unmarshal(calls[1].Arguments, &readArgs); err != nil {
		t.Fatalf("unmarshal read args: %v", err)
	}
	if readArgs["file_path"] != "D:/Workspace/a.txt" {
		t.Fatalf("expected path->file_path alias normalization, got %#v", readArgs)
	}
}

func TestParseModelToolDecisionFencedFallbackAndNoToolNeeded(t *testing.T) {
	tools := []map[string]any{{
		"type": "function",
		"function": map[string]any{
			"name": "read_file",
			"parameters": map[string]any{
				"type":       "object",
				"properties": map[string]any{"file_path": map[string]any{"type": "string"}},
				"required":   []any{"file_path"},
			},
		},
	}}

	calls, ok := parseModelToolDecision("```read_file\n{\"path\":\"README.md\"}\n```", tools, "auto")
	if !ok || len(calls) != 1 || calls[0].Name != "read_file" {
		t.Fatalf("fenced fallback failed: ok=%v calls=%#v", ok, calls)
	}

	noneCalls, noneOK := parseModelToolDecision("To answer this real-time query without local tools:\nNO_TOOL_NEEDED", tools, "auto")
	if !noneOK || len(noneCalls) != 0 {
		t.Fatalf("expected NO_TOOL_NEEDED to parse as empty, got ok=%v calls=%#v", noneOK, noneCalls)
	}
}
