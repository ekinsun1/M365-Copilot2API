package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var errRouterProseAbort = errors.New("router emitted prose without tool decision")

const (
	routerProseAbortBytes   = 1200
	routerNoToolRambleBytes = 300
)

func stripContinuationTail(prompt string) string {
	idx := strings.LastIndex(prompt, "\n[continuation]\n")
	if idx < 0 {
		if strings.HasPrefix(prompt, "[continuation]\n") {
			idx = 0
		} else {
			return prompt
		}
	}
	after := prompt[idx:]
	if strings.Contains(after, "\n[user]\n") || strings.Contains(after, "\n[tool result id=") {
		return prompt
	}
	head := strings.TrimSpace(prompt[:idx])
	for _, marker := range []string{
		"\nA completed call is already answered:",
		"\nEVIDENCE_LEDGER:",
	} {
		if m := strings.Index(after, marker); m >= 0 {
			tail := strings.TrimLeft(after[m:], "\n")
			if head == "" {
				return tail
			}
			return head + "\n" + tail
		}
	}
	return head
}

func extractToolNames(tools []map[string]any) []string {
	names := make([]string, 0, len(tools))
	for _, t := range tools {
		fn, _ := t["function"].(map[string]any)
		if name, _ := fn["name"].(string); strings.TrimSpace(name) != "" {
			names = append(names, strings.TrimSpace(name))
		}
	}
	return names
}

func containsToolCodeFence(s string, toolNames []string) bool {
	inFence := false
	rest := s
	for {
		idx := strings.Index(rest, "```")
		if idx < 0 {
			return false
		}
		rest = rest[idx+3:]
		if inFence {
			if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
				rest = rest[nl+1:]
			} else {
				return false
			}
			inFence = false
			continue
		}
		nl := strings.IndexByte(rest, '\n')
		info := rest
		afterLine := ""
		if nl >= 0 {
			info = rest[:nl]
			afterLine = rest[nl+1:]
		}
		lang := strings.ToLower(strings.TrimSpace(info))
		if lang == "json" || lang == "tool_call" || lang == "tool" {
			return true
		}
		for _, name := range toolNames {
			if strings.EqualFold(lang, name) {
				return true
			}
		}
		if lang == "" && strings.HasPrefix(strings.TrimSpace(afterLine), "{") {
			return true
		}
		if nl < 0 {
			return false
		}
		inFence = true
		rest = afterLine
	}
}

func shouldAbortRouterProse(streamed string, toolNames []string) bool {
	if callToolMarkerRe.MatchString(streamed) || strings.Contains(streamed, `"calls"`) {
		return false
	}
	if strings.Contains(strings.ToUpper(streamed), "NO_TOOL_NEEDED") {
		return len(streamed) >= routerNoToolRambleBytes
	}
	if containsToolCodeFence(streamed, toolNames) {
		return false
	}
	return len(streamed) >= routerProseAbortBytes
}

func modelToolRouterPrompt(prompt string, tools []map[string]any, choice any) string {
	defs, _ := json.Marshal(tools)
	mode := normalizedToolChoiceMode(choice)
	routerInput := stripContinuationTail(prompt)
	rules := `- If one or more tools are needed, emit one line per call: CALL_TOOL: tool_name({"arg1":"value1"})
- If no tool is needed, respond with: NO_TOOL_NEEDED
- Only use tools from the available list above
- Validate all arguments against the tool's schema
- Do not invent tools that are not in the list
- If the user asks to create, edit, inspect, run, or verify files/commands on their machine or workspace, you MUST emit CALL_TOOL: ... for the matching client tool rather than returning NO_TOOL_NEEDED
- Tools execute in the caller's environment; NEVER invoke or assume a built-in cloud Python/bash sandbox or /mnt/data container, and never refuse caller paths
- In generated code/scripts, avoid bare single-token "[Name]:" adjacent to ":" (e.g. "[Environment]::", "[Convert]::", or Python "-> Optional[str]:") because the upstream formatter strips "[word]:"; always use dotted .NET names ("[System.Environment]::", "[System.Convert]::", "[System.IO.File]::") and Python union or spaced types ("-> str | None:", "-> Union[str, None]:", or "-> Optional[str] :")
- If the user asks for fresh/online/real-time information: use a declared web-search/fetch tool if one exists in the list above; otherwise return NO_TOOL_NEEDED so the answering step can perform built-in web search
- Output ONLY CALL_TOOL: ... line(s) or NO_TOOL_NEEDED with no extra commentary`
	// Multi-turn: completed tool evidence (tool[...], tool_calls:) was already
	// acted upon, so re-invoking those tools would duplicate work.
	if strings.Contains(routerInput, "tool_calls:") || strings.Contains(routerInput, "tool[call_") {
		rules += `
- Completed evidence must not be repeated: tool_calls/tool[call_x] rows are prior results already delivered to the user, never re-invoke them
- Only start a new tool call when fresh unfinished work remains on the current request`
	}
	return fmt.Sprintf(`You are a tool selection assistant. Based on the user request, decide which tool to call next.

Available tools: %s

MODE: %s

Rules:
%s

User request and evidence:
%s

[ROUTER OUTPUT ONLY — DO NOT WRITE THE FINAL ANSWER]
- Output ONLY ` + "`CALL_TOOL: tool_name({\"arg\":\"value\"})`" + ` line(s) if another tool call is needed right now.
- Output ONLY ` + "`NO_TOOL_NEEDED`" + ` if no more tools are needed and you are ready to answer the user directly.
- NEVER write the user-facing answer, report, or explanation here; a separate answering step will generate the full reply after ` + "`NO_TOOL_NEEDED`" + `.`, defs, mode, rules, routerInput)
}

var callToolMarkerRe = regexp.MustCompile(`(?i)call_tool\s*:`)

func stripOuterCodeFence(text string) string {
	t := strings.TrimSpace(text)
	if !strings.HasPrefix(t, "```") {
		return t
	}
	nl := strings.IndexByte(t, '\n')
	if nl < 0 {
		return t
	}
	body := t[nl+1:]
	if end := strings.LastIndex(body, "```"); end >= 0 {
		body = body[:end]
	}
	return strings.TrimSpace(body)
}

// extractCallToolInvocations scans text for every CALL_TOOL: name({...})
// invocation using parenthesis balancing that respects JSON string literals,
// allowing leading prose, multiple calls per response, and parentheses inside values.
func extractCallToolInvocations(text string, tools []map[string]any, choice any) ([]detectedToolCall, bool) {
	locs := callToolMarkerRe.FindAllStringIndex(text, -1)
	if len(locs) == 0 {
		return nil, false
	}
	var out []detectedToolCall
	for _, loc := range locs {
		rest := text[loc[1]:]
		openIdx := strings.IndexByte(rest, '(')
		if openIdx <= 0 {
			continue
		}
		name := strings.TrimSpace(rest[:openIdx])
		name = strings.Trim(name, "`\"'")
		if name == "" || strings.ContainsAny(name, " \t\r\n") {
			continue
		}
		depth := 0
		inString := false
		escaped := false
		closeIdx := -1
		for i := openIdx; i < len(rest); i++ {
			ch := rest[i]
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' && inString {
				escaped = true
				continue
			}
			if ch == '"' {
				inString = !inString
				continue
			}
			if inString {
				continue
			}
			if ch == '(' {
				depth++
			} else if ch == ')' {
				depth--
				if depth == 0 {
					closeIdx = i
					break
				}
			}
		}
		if closeIdx <= openIdx {
			continue
		}
		argsStr := strings.TrimSpace(rest[openIdx+1 : closeIdx])
		if argsStr == "" {
			argsStr = "{}"
		}
		var args map[string]any
		if json.Unmarshal([]byte(argsStr), &args) != nil || args == nil {
			continue
		}
		if !toolChoiceAllows(choice, name) {
			continue
		}
		fn := toolFunction(name, tools)
		if fn == nil {
			continue
		}
		normalizeToolArgsForSchema(args, fn)
		if schemaValid(args, fn) != nil {
			continue
		}
		b, _ := json.Marshal(args)
		out = append(out, detectedToolCall{
			ID:        callID(name, string(b), len(out)),
			Type:      toolType(name, tools),
			Name:      name,
			Arguments: b,
		})
	}
	return out, true
}

func parseModelToolDecision(text string, tools []map[string]any, choice any) ([]detectedToolCall, bool) {
	trimmed := strings.TrimSpace(text)
	unwrapped := stripOuterCodeFence(trimmed)

	// 1. Natural CALL_TOOL: name({...}) format (single or multi-line, with or without prose).
	calls, sawCallMarker := extractCallToolInvocations(unwrapped, tools, choice)
	if len(calls) > 0 {
		return calls, true
	}

	// 2. JSON {"calls":[...]} envelope fallback.
	for _, candidate := range []string{unwrapped, trimmed} {
		if i := strings.Index(candidate, "```"); i >= 0 {
			candidate = stripOuterCodeFence(candidate[i:])
		}
		start, end := strings.Index(candidate, "{"), strings.LastIndex(candidate, "}")
		if start >= 0 && end > start {
			slice := candidate[start : end+1]
			var probe map[string]json.RawMessage
			if json.Unmarshal([]byte(slice), &probe) == nil {
				if _, ok := probe["calls"]; ok {
					var envelope struct {
						Calls []struct {
							Name      string         `json:"name"`
							Arguments map[string]any `json:"arguments"`
						} `json:"calls"`
					}
					if json.Unmarshal([]byte(slice), &envelope) == nil {
						out := make([]detectedToolCall, 0, len(envelope.Calls))
						for i, c := range envelope.Calls {
							fn := toolFunction(c.Name, tools)
							if fn == nil || c.Arguments == nil || !toolChoiceAllows(choice, c.Name) {
								continue
							}
							normalizeToolArgsForSchema(c.Arguments, fn)
							if schemaValid(c.Arguments, fn) != nil {
								continue
							}
							b, _ := json.Marshal(c.Arguments)
							out = append(out, detectedToolCall{
								ID:        callID(c.Name, string(b), i),
								Type:      toolType(c.Name, tools),
								Name:      c.Name,
								Arguments: b,
							})
						}
						return out, true
					}
				}
			}
		}
	}

	// 3. Explicit NO_TOOL_NEEDED only when no explicit CALL_TOOL attempt was present.
	// Check this before fenced fallback so NO_TOOL_NEEDED followed by an example
	// ```bash snippet is never converted into a live shell tool call.
	if !sawCallMarker && strings.Contains(strings.ToUpper(trimmed), "NO_TOOL_NEEDED") {
		return nil, true
	}

	// 4. Fenced ```tool_name {...}``` fallback in case the router model used fenced blocks.
	if fenced := fencedToolCalls(trimmed, tools, choice); len(fenced) > 0 {
		if valid, _ := validateDetectedToolCalls(fenced, tools, choice); len(valid) > 0 {
			return valid, true
		}
	}
	return nil, false
}
