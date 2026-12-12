package chathub

import (
	"encoding/json"
	"strings"
	"testing"
)

func extractChatArg(t *testing.T, frame string) map[string]any {
	t.Helper()
	parts := strings.Split(frame, rs)
	if len(parts) == 0 || parts[0] == "" {
		t.Fatalf("missing chat frame in payload")
	}
	var envelope struct {
		Arguments []map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal([]byte(parts[0]), &envelope); err != nil {
		t.Fatalf("unmarshal chat frame: %v", err)
	}
	if len(envelope.Arguments) == 0 {
		t.Fatalf("missing chat arguments")
	}
	return envelope.Arguments[0]
}

func toStringSlice(t *testing.T, v any) []string {
	t.Helper()
	raw, ok := v.([]any)
	if !ok {
		t.Fatalf("expected []any, got %T", v)
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		s, _ := item.(string)
		out = append(out, s)
	}
	return out
}

func TestChatPayloadDisablesSandboxOnToolAndRouterTurns(t *testing.T) {
	flags := FeatureFlags{
		SystemPromptOverride: true,
		SydneyReconnect:      true,
	}
	sandboxFlags := []string{
		"cwc_code_interpreter",
		"cwc_code_interpreter_amsfix",
		"cwc_code_interpreter_citation_fix",
		"code_interpreter_interactive_charts",
		"cwc_code_interpreter_interactive_charts_inline_image",
		"code_interpreter_matplotlib_patching",
		"cwc_fileupload_odb",
		"cwc_code_interpreter_citation_sourceannotations",
		"cdxcwc_code_interpreter_hallucinated_url_filter",
	}

	assertNoSandbox := func(name string, req Request) {
		t.Helper()
		arg := extractChatArg(t, chatPayload(req, "req-1", true))
		opts := toStringSlice(t, arg["optionsSets"])
		seen := make(map[string]bool, len(opts))
		for _, o := range opts {
			seen[o] = true
		}
		for _, bad := range sandboxFlags {
			if seen[bad] {
				t.Fatalf("%s: unexpected sandbox optionSet %q", name, bad)
			}
		}
	}

	assertNoSandbox("DisableCodeInterpreter", Request{
		Text:                   "hello",
		DisableCodeInterpreter: true,
		FeatureFlags:           flags,
	})
	assertNoSandbox("WithTools", Request{
		Text:         "write a file",
		Tools:        []Tool{{Type: "function", Function: json.RawMessage(`{"name":"bash","parameters":{"type":"object"}}`)}},
		FeatureFlags: flags,
	})
	assertNoSandbox("RouterPrompt", Request{
		Text:         "You are a tool selection assistant. Based on the user request...",
		FeatureFlags: flags,
	})

	for _, disabled := range []bool{true, false} {
		arg := extractChatArg(t, chatPayload(Request{Text: "hello", DisableCodeInterpreter: disabled, FeatureFlags: flags}, "req-amt", true))
		allowed := strings.Join(toStringSlice(t, arg["allowedMessageTypes"]), ",")
		hasGenCode := strings.Contains(allowed, "GeneratedCode")
		if disabled && hasGenCode {
			t.Fatalf("expected GeneratedCode omitted from allowedMessageTypes when DisableCodeInterpreter=true: %s", allowed)
		}
		if !disabled && !hasGenCode {
			t.Fatalf("expected GeneratedCode present when DisableCodeInterpreter=false: %s", allowed)
		}
		ws, err := BuildWSURLWithSettings(Account{AccessToken: "tok", OID: "oid", TID: "tid"}, "sid", "cid", "rid", "Starter", "OfficeWebIncludedCopilot", false, disabled)
		if err != nil {
			t.Fatalf("BuildWSURLWithSettings error: %v", err)
		}
		for _, ciVar := range []string{"EnableCodeInterpreterConversion", "agt_module_attr_enableReferencesForCodeInterpreter", "agt_module_enableCodeInterpreterHallucinatedUrlFilter"} {
			if disabled && strings.Contains(ws, ciVar) {
				t.Fatalf("WS URL leaked CodeInterpreter variant %q when disabled: %s", ciVar, ws)
			}
			if !disabled && !strings.Contains(ws, ciVar) {
				t.Fatalf("WS URL missing CodeInterpreter variant %q when enabled: %s", ciVar, ws)
			}
		}
	}

	normalArg := extractChatArg(t, chatPayload(Request{Text: "hello", FeatureFlags: flags}, "req-2", true))
	normalOpts := strings.Join(toStringSlice(t, normalArg["optionsSets"]), ",")
	for _, expected := range []string{"cwc_code_interpreter", "enable_system_prompt_override", "enable_sydney_reconnect"} {
		if !strings.Contains(normalOpts, expected) {
			t.Fatalf("normal request missing expected optionSet %q", expected)
		}
	}
	for _, removed := range []string{"update_memory_plugin", "enable_deep_work", "enable_computer_use", "enable_realtime_voice", "enable_designer_image_gen_4o", "feature.enableCodeCanvas"} {
		if strings.Contains(normalOpts, removed) {
			t.Fatalf("normal request leaked removed feature flag %q", removed)
		}
	}
}

func TestClientPluginsPreservesBingWebSearchWithToolsAndHidesAPIWithoutMCP(t *testing.T) {
	tools := []Tool{{
		Type:     "function",
		Function: json.RawMessage(`{"name":"read_file","description":"read","parameters":{"type":"object"}}`),
	}}

	withTools := clientPlugins(tools, "", false)
	if len(withTools) != 1 {
		t.Fatalf("expected only BingWebSearch when mcpServerURL is empty, got %d: %#v", len(withTools), withTools)
	}
	first, _ := withTools[0].(map[string]any)
	if first["Id"] != "BingWebSearch" || first["Source"] != "BuiltIn" {
		t.Fatalf("expected BingWebSearch BuiltIn plugin, got %#v", first)
	}

	disabled := clientPlugins(tools, "", true)
	if len(disabled) != 0 {
		t.Fatalf("expected empty plugins when web search disabled and no MCP, got %#v", disabled)
	}

	withMCP := clientPlugins(tools, "http://127.0.0.1:4141/v1/mcp/sse", false)
	if len(withMCP) != 3 {
		t.Fatalf("expected BingWebSearch + mcp-gateway + API tool, got %d: %#v", len(withMCP), withMCP)
	}
}

func TestToolUnmarshalJSONSupportsNestedFlatAnthropicAndCustom(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantType string
		wantName string
		wantReq  string
	}{
		{
			name:     "openai_nested",
			raw:      `{"type":"function","function":{"name":"bash","description":"run","parameters":{"type":"object","properties":{"command":{"type":"string"}}}}}`,
			wantType: "function",
			wantName: "bash",
		},
		{
			name:     "responses_flat",
			raw:      `{"type":"function","name":"read_file","description":"read","parameters":{"type":"object","properties":{"file_path":{"type":"string"}}}}`,
			wantType: "function",
			wantName: "read_file",
		},
		{
			name:     "anthropic_input_schema",
			raw:      `{"name":"glob","description":"find","input_schema":{"type":"object","properties":{"pattern":{"type":"string"}}}}`,
			wantType: "function",
			wantName: "glob",
		},
		{
			name:     "custom_tool",
			raw:      `{"type":"custom","name":"apply_patch","description":"patch"}`,
			wantType: "custom",
			wantName: "apply_patch",
			wantReq:  "input",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var tool Tool
			if err := json.Unmarshal([]byte(tc.raw), &tool); err != nil {
				t.Fatalf("unmarshal failed: %v", err)
			}
			if tool.Type != tc.wantType {
				t.Fatalf("type=%q want %q", tool.Type, tc.wantType)
			}
			var fn map[string]any
			if err := json.Unmarshal(tool.Function, &fn); err != nil {
				t.Fatalf("unmarshal fn: %v", err)
			}
			if fn["name"] != tc.wantName {
				t.Fatalf("name=%v want %q", fn["name"], tc.wantName)
			}
			if tc.wantReq != "" {
				params, _ := fn["parameters"].(map[string]any)
				reqList, _ := params["required"].([]any)
				if len(reqList) == 0 || reqList[0] != tc.wantReq {
					t.Fatalf("expected required=%q, got %#v", tc.wantReq, params)
				}
			}
		})
	}
}

func TestToolProtocolPromptNeutralAndActiveWithBingSearch(t *testing.T) {
	tools := []Tool{{
		Type:     "function",
		Function: json.RawMessage(`{"name":"bash","description":"run command","parameters":{"type":"object","properties":{"command":{"type":"string"}}}}`),
	}}
	// BingWebSearch is not a native tool plugin; hasPlugins passed from chatPayload is false.
	out := toolProtocolPrompt("list files", tools, "auto", false)
	if !strings.Contains(out, "<tools>") || !strings.Contains(out, "```bash") {
		t.Fatalf("expected <tools> and ```bash block in prompt, got: %s", out)
	}
	if strings.Contains(out, "Windows PowerShell 5.1") {
		t.Fatalf("prompt should stay platform-neutral, got: %s", out)
	}
	if !strings.Contains(out, "/mnt/data") {
		t.Fatalf("prompt should explicitly forbid /mnt/data sandbox, got: %s", out)
	}
}

func TestChatPayloadAndWSURLAlwaysStripImageGen(t *testing.T) {
	arg := extractChatArg(t, chatPayload(Request{
		Text: "生成图片 大海的风景",
	}, "req-img-off", true))
	opts := strings.Join(toStringSlice(t, arg["optionsSets"]), ",")
	for _, forbidden := range []string{
		"cwc_flux_image",
		"cwc_flux_v3",
		"flux_v3_progress_messages",
		"enable_gg_gpt",
		"flux_v3_image_gen_enable_dimensions",
		"enable_designer_image_gen_4o",
	} {
		if strings.Contains(opts, forbidden) {
			t.Fatalf("payload leaked image-gen optionSet %q", forbidden)
		}
	}
	if !strings.Contains(opts, "cwcfluxgptv") {
		t.Fatalf("payload unexpectedly stripped vision input flag: %s", opts)
	}
	allowed := strings.Join(toStringSlice(t, arg["allowedMessageTypes"]), ",")
	if strings.Contains(allowed, "GenerateGraphicArt") {
		t.Fatalf("payload leaked GenerateGraphicArt in allowedMessageTypes: %s", allowed)
	}

	wsURL, err := BuildWSURL(Account{AccessToken: "tok", OID: "oid", TID: "tid"}, "sid", "cid", "rid", "Starter", "OfficeWebIncludedCopilot")
	if err != nil {
		t.Fatalf("BuildWSURL error: %v", err)
	}
	for _, forbidden := range []string{"cdximagen", "bizchatfluxv3", "enableGenerateGraphicArtOptionsSet", "enableCodeCanvas", ",feature.EnableRemoveEmptySourceAttributions"} {
		if strings.Contains(wsURL, forbidden) {
			t.Fatalf("BuildWSURL leaked %q in %s", forbidden, wsURL)
		}
	}
	if !strings.Contains(wsURL, "-feature.EnableRemoveEmptySourceAttributions") {
		t.Fatalf("BuildWSURL missing negated -feature.EnableRemoveEmptySourceAttributions: %s", wsURL)
	}
}

