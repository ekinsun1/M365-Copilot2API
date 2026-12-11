package web

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var fencedToolCall = regexp.MustCompile("(?s)```([A-Za-z0-9_-]+)\\s*\\n(.*?)\\n```")

// declaredShell returns the shell-ish tool name the client actually
// declared (bash/sh/shell/powershell/cmd), or "" if none. Forcing an
// undeclared bash call on clients that don't support it (issue #12) makes
// them error out and loop, so conversion only happens for declared tools.
func declaredShell(allowed map[string]bool) string {
	for _, n := range []string{"bash", "sh", "shell", "powershell", "cmd"} {
		if allowed[n] {
			return n
		}
	}
	return ""
}

func isCommentOnlyShellBody(body string) bool {
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//") {
			continue
		}
		return false
	}
	return true
}

// allowAnswerFenceToolCapture reports whether the post-router answer phase may
// convert markdown code fences into executable tool calls. When the tool router
// already ran and selected no tool (or when no tools are active / tool_choice
// is "none"), markdown code blocks in the answer (such as ```bash run/deploy
// examples) are documentation for the user and must never be hijacked as live
// tool calls.
func allowAnswerFenceToolCapture(planningMode string, routerRan bool, hasTools bool, toolChoice any) bool {
	if !hasTools || fmt.Sprint(toolChoice) == "none" {
		return false
	}
	if planningMode == "router" && routerRan {
		return false
	}
	return true
}

func fencedToolCalls(text string, tools []map[string]any, choice any) []detectedToolCall {
	allowed := allowedToolNames(tools)
	shell := declaredShell(allowed)
	var out []detectedToolCall
	for _, m := range fencedToolCall.FindAllStringSubmatch(text, -1) {
		name := m[1]
		args := strings.TrimSpace(m[2])
		if args == "" {
			continue
		}
		var v any
		_ = json.Unmarshal([]byte(args), &v)
		// Support generic ```tool_call\n{"name":"...","arguments":{...}}\n``` blocks.
		if strings.EqualFold(name, "tool_call") {
			if obj, ok := v.(map[string]any); ok {
				if n, _ := obj["name"].(string); allowed[n] && toolChoiceAllows(choice, n) {
					rawArgs, exists := obj["arguments"]
					if !exists {
						rawArgs = obj["input"]
					}
					if rawArgs == nil {
						rawArgs = map[string]any{}
					}
					if argMap, ok := rawArgs.(map[string]any); ok {
						b, _ := json.Marshal(argMap)
						out = append(out, detectedToolCall{ID: callID(n, string(b), len(out)), Type: toolType(n, tools), Name: n, Arguments: b})
					}
				}
			}
			continue
		}
		// Auto-convert bash/shell code blocks to tool calls, but only when
		// the client declared the tool and the body has real executable content.
		if name == "bash" || name == "sh" || name == "shell" || name == "powershell" || name == "cmd" {
			converted := name
			if !allowed[name] {
				if shell == "" {
					continue
				}
				converted = shell
			}
			if !toolChoiceAllows(choice, converted) {
				continue
			}
			if obj, ok := v.(map[string]any); ok {
				if cmd, hasCmd := obj["command"]; hasCmd && cmd != "" {
					cmdBytes, _ := json.Marshal(map[string]any{"command": cmd, "timeout": obj["timeout"], "workdir": obj["workdir"]})
					out = append(out, detectedToolCall{ID: callID(converted, string(cmdBytes), len(out)), Type: "function", Name: converted, Arguments: cmdBytes})
					continue
				}
				if inputVal, hasInput := obj["input"]; hasInput && inputVal != "" {
					cmdBytes, _ := json.Marshal(map[string]any{"command": inputVal})
					out = append(out, detectedToolCall{ID: callID(converted, string(cmdBytes), len(out)), Type: "function", Name: converted, Arguments: cmdBytes})
					continue
				}
			}
			if v == nil && !isCommentOnlyShellBody(args) {
				cmdBytes, _ := json.Marshal(map[string]any{"command": args})
				out = append(out, detectedToolCall{ID: callID(converted, string(cmdBytes), len(out)), Type: "function", Name: converted, Arguments: cmdBytes})
				continue
			}
			continue
		}
		if !allowed[name] || !toolChoiceAllows(choice, name) {
			continue
		}
		obj, ok := v.(map[string]any)
		if !ok || obj == nil {
			continue
		}
		b, _ := json.Marshal(obj)
		out = append(out, detectedToolCall{ID: callID(name, string(b), len(out)), Type: toolType(name, tools), Name: name, Arguments: b})
	}
	// Also check for plain JSON objects with a "command" field (not in fenced blocks)
	if len(out) == 0 && shell != "" && toolChoiceAllows(choice, shell) {
		for i := 0; i < len(text); i++ {
			if text[i] != '{' {
				continue
			}
			end := strings.Index(text[i:], "\n")
			if end < 0 {
				end = len(text) - i
			}
			line := text[i : i+end]
			braceEnd := strings.LastIndex(line, "}")
			if braceEnd < 0 {
				continue
			}
			if !strings.Contains(line[:braceEnd+1], `"command"`) {
				continue
			}
			var obj map[string]any
			if json.Unmarshal([]byte(line[:braceEnd+1]), &obj) != nil {
				continue
			}
			if cmd, hasCmd := obj["command"]; hasCmd && cmd != "" {
				cmdBytes, _ := json.Marshal(map[string]any{"command": cmd, "timeout": obj["timeout"], "workdir": obj["workdir"]})
				out = append(out, detectedToolCall{ID: callID(shell, string(cmdBytes), len(out)), Type: "function", Name: shell, Arguments: cmdBytes})
				break
			}
		}
	}
	return out
}
