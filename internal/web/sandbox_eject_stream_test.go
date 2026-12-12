package web

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"m365-copilot2api/internal/auth"
	"m365-copilot2api/internal/chathub"

	"github.com/gorilla/websocket"
)

type roundTripErr struct{}

func (roundTripErr) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("offline test transport")
}

type mockChatTurn struct {
	RawQuery   string
	PromptText string
	Payload    map[string]any
}

func startMockChatHubServer(t *testing.T, handler func(turnIdx int, req mockChatTurn) string) (*httptest.Server, *websocket.Dialer, *[]mockChatTurn) {
	t.Helper()
	const rs = "\x1e"
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	var mu sync.Mutex
	var turns []mockChatTurn

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			for _, part := range strings.Split(string(raw), rs) {
				part = strings.TrimSpace(part)
				if part == "" {
					continue
				}
				var obj map[string]any
				if json.Unmarshal([]byte(part), &obj) != nil {
					continue
				}
				if _, hasProto := obj["protocol"]; hasProto {
					_ = conn.WriteMessage(websocket.TextMessage, []byte(`{}`+rs))
					continue
				}
				if typ, _ := obj["type"].(float64); int(typ) == 6 {
					_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"type":6}`+rs))
					continue
				}
				if target, _ := obj["target"].(string); target == "chat" {
					args, _ := obj["arguments"].([]any)
					argMap, _ := args[0].(map[string]any)
					msgMap, _ := argMap["message"].(map[string]any)
					promptText, _ := msgMap["text"].(string)

					mu.Lock()
					idx := len(turns)
					rec := mockChatTurn{RawQuery: r.URL.RawQuery, PromptText: promptText, Payload: argMap}
					turns = append(turns, rec)
					mu.Unlock()

					reply := handler(idx, rec)
					if reply != "" {
						parts := strings.Split(reply, "\x00")
						var cum strings.Builder
						for _, part := range parts {
							if part == "" {
								continue
							}
							cum.WriteString(part)
							updateFrame, _ := json.Marshal(map[string]any{
								"type":   1,
								"target": "update",
								"arguments": []any{
									map[string]any{
										"messages": []any{
											map[string]any{"author": "bot", "text": cum.String()},
										},
									},
								},
							})
							_ = conn.WriteMessage(websocket.TextMessage, append(updateFrame, rs...))
						}
						reply = cum.String()
					}
					itemFrame, _ := json.Marshal(map[string]any{
						"type": 2,
						"item": map[string]any{
							"result": map[string]any{
								"value":   "Success",
								"message": reply,
							},
						},
					})
					_ = conn.WriteMessage(websocket.TextMessage, append(itemFrame, rs...))
					_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"type":3,"invocationId":"0"}`+rs))
				}
			}
		}
	}))
	t.Cleanup(srv.Close)

	dialer := &websocket.Dialer{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		NetDialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		},
	}
	return srv, dialer, &turns
}

func newTestServerWithMockChat(t *testing.T, handler func(turnIdx int, req mockChatTurn) string) (*Server, *[]mockChatTurn) {
	t.Helper()
	t.Setenv("M365_DATA_DIR", t.TempDir())
	t.Setenv("M365_ADMIN_PASSWORD", "test-pass-12345")
	t.Setenv("M365_TOOL_PLANNING_MODE", "router")
	t.Setenv("M365_DISABLE_CODE_INTERPRETER", "true")

	s, err := New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	if _, err := s.tokens.Upsert(auth.TokenSet{
		AccessToken:  "test-access-token",
		RefreshToken: "test-refresh-token",
		Email:        "tester@example.com",
		HomeOID:      "oid-test-1",
		TenantID:     "tid-test-1",
		ExpiresAt:    time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	_, dialer, turns := startMockChatHubServer(t, handler)
	s.chat = &chathub.Client{
		HTTPHeader: make(http.Header),
		HTTPClient: &http.Client{Transport: roundTripErr{}},
		Dialer:     dialer,
		Pool:       nil,
	}
	return s, turns
}

func TestShouldEjectAnswerAndToolRefusalPatterns(t *testing.T) {
	if shouldEjectAnswer("目前**无法继续修改你的 Windows 本机**。我实际可访问的工作目录是 `/mnt/data`", false) {
		t.Fatal("must not eject non-tool chat turns")
	}
	for _, sample := range []string{
		"目前**无法继续修改你的 Windows 本机**。我实际可访问的工作目录是 `/mnt/data`，目录为空。",
		"我只能访问内置沙盒容器中的 /mnt/data 目录，没有 Windows 执行通道。",
		strings.Repeat("前置说明文字，", 30) + "由于当前环境中工具不可用，因此无法调用本地工具。",
	} {
		if !shouldEjectAnswer(sample, true) {
			t.Fatalf("expected shouldEjectAnswer=true for: %q", sample)
		}
	}
}

func TestConnPoolIsolatesSandboxDisabledBuckets(t *testing.T) {
	_, dialer, _ := startMockChatHubServer(t, func(int, mockChatTurn) string { return "" })
	pool := chathub.NewConnPool(dialer, make(http.Header))
	defer pool.Close()

	acc := chathub.Account{AccessToken: "tok", OID: "oid-1", TID: "tid-1"}
	ciURL, err := chathub.BuildWSURLWithSettings(acc, "s1", "c1", "r1", "Starter", "OfficeWebIncludedCopilot", false, false)
	if err != nil {
		t.Fatal(err)
	}
	noCIURL, err := chathub.BuildWSURLWithSettings(acc, "s2", "c2", "r2", "Starter", "OfficeWebIncludedCopilot", false, true)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if !pool.Warm(ctx, acc, ciURL) {
		t.Fatal("failed to warm CodeInterpreter-enabled socket")
	}
	if have := pool.IdleForSandbox(acc.OID, acc.TID, true); have != 0 {
		t.Fatalf("sandbox-disabled bucket should still be 0, got %d", have)
	}
	// A sandbox-disabled request must dial fresh instead of taking the CI-enabled socket.
	connFresh, reusedFresh, err := pool.Take(ctx, acc.OID, acc.TID, noCIURL)
	if err != nil {
		t.Fatalf("Take noCI failed: %v", err)
	}
	_ = connFresh.Close()
	if reusedFresh {
		t.Fatal("sandbox-disabled request reused a CodeInterpreter-enabled pooled connection")
	}
	// Now warm the sandbox-disabled bucket and confirm Take reuses it cleanly.
	if !pool.Warm(ctx, acc, noCIURL) {
		t.Fatal("failed to warm sandbox-disabled socket")
	}
	if have := pool.IdleForSandbox(acc.OID, acc.TID, true); have != 1 {
		t.Fatalf("expected 1 sandbox-disabled socket, got %d", have)
	}
	connReused, reused, err := pool.Take(ctx, acc.OID, acc.TID, noCIURL)
	if err != nil {
		t.Fatalf("Take noCI cached failed: %v", err)
	}
	_ = connReused.Close()
	if !reused {
		t.Fatal("expected sandbox-disabled socket reuse from matching bucket")
	}
}

func TestStreamingSandboxEjectionReroutesToDeclaredToolAndBlocksLeak(t *testing.T) {
	s, turns := newTestServerWithMockChat(t, func(turnIdx int, req mockChatTurn) string {
		switch turnIdx {
		case 0:
			// Initial router gives up after JS TextEncoder failure.
			return "NO_TOOL_NEEDED"
		case 1:
			// Answer drifts into M365 /mnt/data sandbox hallucination.
			return "目前**无法继续修改你的 Windows 本机**。我实际可访问的工作目录是 `/mnt/data`，目录为空，并没有 `muse_image_integration.py`。"
		case 2:
			// Ejected router receives actual declared tool `exec` + failure recovery hint.
			return `CALL_TOOL: exec({"input":"const x = Buffer.from('ok').toString(); text(x);"})`
		default:
			return "unexpected turn"
		}
	})

	payload := map[string]any{
		"model":  "gpt-5.6-reasoning",
		"stream": true,
		"tools": []any{
			map[string]any{"type": "custom", "name": "exec", "description": "Run local command"},
		},
		"input": []any{
			map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "继续修改本机文件"}}},
			map[string]any{"type": "custom_tool_call", "call_id": "call_prev_1", "name": "exec", "input": "new TextEncoder()"},
			map[string]any{"type": "custom_tool_call_output", "call_id": "call_prev_1", "output": "Script failed\nWall time 0.0 seconds\nOutput:\nScript error:\nReferenceError: TextEncoder is not defined"},
		},
	}
	b, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.responses(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "/mnt/data") || strings.Contains(body, "无法继续修改你的 Windows") {
		t.Fatalf("sandbox hallucination leaked to Codex stream: %s", body)
	}
	if !strings.Contains(body, `"type":"custom_tool_call"`) || !strings.Contains(body, `"name":"exec"`) || !strings.Contains(body, "Buffer.from") {
		t.Fatalf("expected ejected exec custom_tool_call in Responses SSE, got: %s", body)
	}
	if len(*turns) != 3 {
		t.Fatalf("expected 3 upstream ChatHub turns (router -> sandbox answer -> ejected router), got %d", len(*turns))
	}
	if !strings.Contains((*turns)[1].PromptText, "FINAL ANSWER RULE:") || !strings.Contains((*turns)[1].PromptText, "/mnt/data") {
		t.Fatalf("answer turn missing anti-/mnt/data rule in prompt: %s", (*turns)[1].PromptText)
	}
	if !strings.Contains((*turns)[2].PromptText, "exec") || !strings.Contains((*turns)[2].PromptText, "Buffer.from") {
		t.Fatalf("ejected router turn missing declared tool / compatibility hint: %s", (*turns)[2].PromptText)
	}
	for i, tr := range *turns {
		if strings.Contains(tr.RawQuery, "EnableCodeInterpreterConversion") {
			t.Fatalf("turn %d leaked CodeInterpreter variant in WS URL: %s", i, tr.RawQuery)
		}
		if opts, ok := tr.Payload["optionsSets"].([]any); ok {
			for _, o := range opts {
				if strings.Contains(strings.ToLower(o.(string)), "code_interpreter") {
					t.Fatalf("turn %d leaked code_interpreter optionSet %v", i, o)
				}
			}
		}
	}
}

func TestStreamingSandboxEjectionFallbackStopsSecondPoisonAndAllowsCleanAnswer(t *testing.T) {
	t.Run("clean_corrected_answer_flushes", func(t *testing.T) {
		s, _ := newTestServerWithMockChat(t, func(turnIdx int, _ mockChatTurn) string {
			switch turnIdx {
			case 0:
				return "NO_TOOL_NEEDED"
			case 1:
				return "我实际可访问的工作目录是 `/mnt/data`，无法执行 Windows 操作。"
			case 2:
				return "NO_TOOL_NEEDED"
			default:
				return "已通过本机工具核验，当前环境就绪。"
			}
		})
		payload := `{"model":"gpt-5.6-reasoning","stream":true,"tools":[{"type":"function","name":"exec","parameters":{"type":"object","properties":{"input":{"type":"string"}}}}],"input":"检查环境状态"}`
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(payload))
		rec := httptest.NewRecorder()
		s.responses(rec, req)
		body := rec.Body.String()
		if strings.Contains(body, "/mnt/data") {
			t.Fatalf("leaked /mnt/data to client: %s", body)
		}
		if !strings.Contains(body, "已通过本机工具核验") {
			t.Fatalf("expected clean ejected reply, got: %s", body)
		}
	})

	t.Run("repeated_poison_never_leaks", func(t *testing.T) {
		s, _ := newTestServerWithMockChat(t, func(turnIdx int, _ mockChatTurn) string {
			if turnIdx == 0 || turnIdx == 2 {
				return "NO_TOOL_NEEDED"
			}
			return "我实际可访问的工作目录是 `/mnt/data`，无法访问你的 Windows。"
		})
		payload := `{"model":"gpt-5.6-reasoning","stream":true,"tools":[{"type":"function","name":"exec","parameters":{"type":"object","properties":{"input":{"type":"string"}}}}],"input":"修改文件"}`
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(payload))
		rec := httptest.NewRecorder()
		s.responses(rec, req)
		body := rec.Body.String()
		if strings.Contains(body, "/mnt/data") || strings.Contains(body, "无法访问你的 Windows") {
			t.Fatalf("repeated sandbox hallucination leaked to client: %s", body)
		}
		if !strings.Contains(body, "response.failed") {
			t.Fatalf("expected clean failure event instead of hallucination leak, got: %s", body)
		}
	})
}

func TestLateAndHistoricalSandboxDelusionProtection(t *testing.T) {
	if !shouldEjectAnswer("当前这轮工具环境无法继续访问那台 Windows 工作区，所以不能进一步执行真实重启和 Telegram 冒烟测试。", true) {
		t.Fatal("expected Chinese late Windows-workspace delusion to trigger ejection")
	}
	if !shouldEjectAnswer("This tool environment cannot access the Windows workspace anymore.", true) {
		t.Fatal("expected English Windows-workspace delusion to trigger ejection")
	}
	if shouldEjectAnswer("脚本执行失败：无法访问 Windows 注册表项（权限不足）。", true) {
		t.Fatal("legitimate Windows permission error triggered false sandbox ejection")
	}

	t.Run("historical_assistant_poison_scrubbed_before_prompt", func(t *testing.T) {
		s, turns := newTestServerWithMockChat(t, func(turnIdx int, _ mockChatTurn) string {
			if turnIdx == 0 {
				return "NO_TOOL_NEEDED"
			}
			return "已完成检查。"
		})
		payload := map[string]any{
			"model":  "gpt-5.6-reasoning",
			"stream": false,
			"tools": []any{
				map[string]any{"type": "custom", "name": "exec", "description": "Run local command"},
			},
			"input": []any{
				map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "继续配置 Muse"}}},
				map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": "目前无法继续修改你的 Windows 本机。我实际可访问的工作目录是 /mnt/data，目录为空。\n已确认接口 https://muse.jijj.de/v1/images/tasks 可用。"}}},
				map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "继续验证"}}},
			},
		}
		b, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(string(b)))
		rec := httptest.NewRecorder()
		s.responses(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if len(*turns) < 2 {
			t.Fatalf("expected router+answer turns, got %d", len(*turns))
		}
		for i, tr := range *turns {
			if strings.Contains(tr.PromptText, "我实际可访问的工作目录是 /mnt/data") {
				t.Fatalf("turn %d leaked historical /mnt/data poison into prompt: %s", i, tr.PromptText)
			}
			if !strings.Contains(tr.PromptText, "https://muse.jijj.de/v1/images/tasks") {
				t.Fatalf("turn %d lost legitimate non-sandbox context: %s", i, tr.PromptText)
			}
		}
	})

	t.Run("mid_answer_over_1024_bytes_caught_by_2048_gate", func(t *testing.T) {
		s, turns := newTestServerWithMockChat(t, func(turnIdx int, _ mockChatTurn) string {
			switch turnIdx {
			case 0:
				return "NO_TOOL_NEEDED"
			case 1:
				prefix := "## 当前结果\n\n" + strings.Repeat("已完成文件接入和语法检查的详细说明条目。\n", 26)
				return prefix + "\n当前这轮工具环境无法继续访问那台 Windows 工作区，所以不能进一步执行真实重启。\n"
			case 2:
				return `CALL_TOOL: exec({"input":"Write-Output ok"})`
			default:
				return "unexpected turn"
			}
		})
		payload := map[string]any{
			"model":  "gpt-5.6-reasoning",
			"stream": true,
			"tools": []any{
				map[string]any{"type": "custom", "name": "exec", "description": "Run local command"},
			},
			"input": "继续执行重启并验证",
		}
		b, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(string(b)))
		rec := httptest.NewRecorder()
		s.responses(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if strings.Contains(body, "无法继续访问那台 Windows 工作区") {
			t.Fatalf("1.3KB+ sandbox delusion leaked past gate: %s", body)
		}
		if !strings.Contains(body, `"type":"custom_tool_call"`) || !strings.Contains(body, "Write-Output ok") {
			t.Fatalf("expected clean ejection to exec tool call, got: %s", body)
		}
		if len(*turns) != 3 {
			t.Fatalf("expected 3 turns, got %d", len(*turns))
		}
	})

	t.Run("late_sentence_after_2048_bytes_stripped_preserving_prefix", func(t *testing.T) {
		longPrefix := "## 当前结果\n\n" + strings.Repeat("已完成代码接入并验证局部逻辑正常。\n", 45)
		lateDelusion := "当前这轮工具环境无法继续访问那台 Windows 工作区，所以不能进一步执行真实重启和 Telegram 冒烟测试。\n"
		trailingNote := "## 安全提醒\n\n请在完成联调后轮换 API Key。\n"
		s, _ := newTestServerWithMockChat(t, func(turnIdx int, _ mockChatTurn) string {
			if turnIdx == 0 {
				return "NO_TOOL_NEEDED"
			}
			// Stream longPrefix (>2048B) first so gateOpen becomes true, then deliver the late delusion chunk.
			return longPrefix + "\x00\n" + lateDelusion + "\x00\n" + trailingNote
		})
		payload := map[string]any{
			"model":  "gpt-5.6-reasoning",
			"stream": true,
			"tools": []any{
				map[string]any{"type": "custom", "name": "exec", "description": "Run local command"},
			},
			"input": "汇总本次处理状态",
		}
		b, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(string(b)))
		rec := httptest.NewRecorder()
		s.responses(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if strings.Contains(body, "无法继续访问那台 Windows 工作区") {
			t.Fatalf("late sandbox delusion sentence leaked past 2048B gate: %s", body)
		}
		if !strings.Contains(body, "已完成代码接入并验证局部逻辑正常") || !strings.Contains(body, "请在完成联调后轮换 API Key") {
			t.Fatalf("expected valid prefix and trailing note preserved, got: %s", body)
		}
	})

	t.Run("stream_filter_handles_mid_sentence_and_unbounded_chunks", func(t *testing.T) {
		f := newLateSandboxStreamFilter(true)
		chunks := []string{
			"第一部分完成。",
			"当前这轮工具环境",
			"无法继续访问那台 Windows 工作区，",
			"所以无法测试。\n",
			"最后一步请轮换密钥",
		}
		var out strings.Builder
		for _, ch := range chunks {
			out.WriteString(f.Push(ch))
		}
		out.WriteString(f.Flush())
		got := out.String()
		if strings.Contains(got, "无法继续访问") || strings.Contains(got, "工具环境") {
			t.Fatalf("split sandbox delusion leaked: %q", got)
		}
		if got != "第一部分完成。最后一步请轮换密钥" {
			t.Fatalf("unexpected scrubbed output: %q", got)
		}
	})
}
