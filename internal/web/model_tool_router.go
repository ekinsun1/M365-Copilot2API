package web

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

func modelToolRouterPrompt(prompt string, tools []map[string]any, choice any) string {
	defs, _ := json.Marshal(tools)
	mode := normalizedToolChoiceMode(choice)
	rules := `- If one or more tools are needed, emit one line per call: CALL_TOOL: tool_name({"arg1":"value1"})
- If no tool is needed, respond with: NO_TOOL_NEEDED
- Only use tools from the available list above
- Validate all arguments against the tool's schema
- Do not invent tools that are not in the list
- If the user asks to create, edit, inspect, run, or verify files/commands on their machine or workspace, you MUST emit CALL_TOOL: ... for the matching client tool rather than returning NO_TOOL_NEEDED
- Tools execute in the caller's environment; NEVER invoke or assume a built-in cloud Python/bash sandbox or /mnt/data container, and never refuse caller paths
- If the user asks for fresh/online/real-time information: use a declared web-search/fetch tool if one exists in the list above; otherwise return NO_TOOL_NEEDED so the answering step can perform built-in web search
- Output ONLY CALL_TOOL: ... line(s) or NO_TOOL_NEEDED with no extra commentary`
	// Multi-turn: completed tool evidence (tool[...], tool_calls:) was already
	// acted upon, so re-invoking those tools would duplicate work.
	if strings.Contains(prompt, "tool_calls:") || strings.Contains(prompt, "tool[call_") {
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
%s`, defs, mode, rules, prompt)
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

	// 3. Fenced ```tool_name {...}``` fallback in case the router model used fenced blocks.
	if fenced := fencedToolCalls(trimmed, tools, choice); len(fenced) > 0 {
		if valid, _ := validateDetectedToolCalls(fenced, tools, choice); len(valid) > 0 {
			return valid, true
		}
	}

	// 4. Explicit NO_TOOL_NEEDED only when no failed CALL_TOOL attempt was present.
	if !sawCallMarker && strings.Contains(strings.ToUpper(trimmed), "NO_TOOL_NEEDED") {
		return nil, true
	}
	return nil, false
}
