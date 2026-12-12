package web

import (
	"fmt"
	"m365-copilot2api/internal/chathub"
	"strings"
)

// incrementalSliceStart picks the starting message index when reusing an
// upstream conversation. When the new suffix contains only tool results (or
// harness metadata) with no fresh user message, it rewinds back to the user
// turn that initiated the active tool sequence so the model retains the task
// objective alongside the tool outputs.
func incrementalSliceStart(messages []oaiMsg, historyLen int) int {
	if historyLen <= 0 || historyLen >= len(messages) {
		return historyLen
	}
	for i := historyLen; i < len(messages); i++ {
		m := messages[i]
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role == "" {
			role = "user"
		}
		if role == "user" && len(m.ToolCalls) == 0 {
			txt, files := parseContent(m.Content)
			if strings.TrimSpace(txt) != "" || len(files) > 0 {
				return historyLen
			}
		}
	}
	for i := historyLen - 1; i >= 0; i-- {
		m := messages[i]
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role == "" {
			role = "user"
		}
		if role == "user" && len(m.ToolCalls) == 0 {
			txt, files := parseContent(m.Content)
			if strings.TrimSpace(txt) != "" || len(files) > 0 {
				return i
			}
		}
	}
	return 0
}

func hasActionableTurn(flattened string) bool {
	return strings.Contains(flattened, "\n[user]\n") ||
		strings.HasPrefix(flattened, "[user]\n") ||
		strings.Contains(flattened, "\n[tool result id=") ||
		strings.HasPrefix(flattened, "[tool result id=")
}

func flattenPromptMessagesBudgeted(messages []oaiMsg, attachments []chathub.Attachment, budget int) (string, []chathub.Attachment, bool, error) {
	truncatedMsgs, truncated, err := slidingWindow(messages, budget)
	if err != nil {
		return "", attachments, false, err
	}
	prompt, atts := flattenPromptMessages(truncatedMsgs, attachments)
	return prompt, atts, truncated, nil
}

// flattenAtoms delegates to context_budget flattenAtoms for atom-aware flattening.
func flattenAtomsAlias(atoms []contextAtom, attachments []chathub.Attachment) (string, []chathub.Attachment) {
	return flattenAtoms(atoms, attachments)
}

func flattenPromptMessages(messages []oaiMsg, attachments []chathub.Attachment) (string, []chathub.Attachment) {
	var systemParts []string
	var rest []oaiMsg
	lastRealUserText := ""
	for _, m := range messages {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role == "system" || role == "developer" {
			txt, sysFiles := parseContent(m.Content)
			attachments = append(attachments, sysFiles...)
			txt = strings.TrimSpace(txt)
			if txt != "" {
				systemParts = append(systemParts, txt)
			}
		} else {
			rest = append(rest, m)
		}
	}
	var b strings.Builder
	if len(systemParts) > 0 {
		b.WriteString("\n[system]\n")
		b.WriteString(strings.Join(systemParts, "\n"))
		b.WriteString("\n")
	}
	lastRole := ""
	latestUserIdx := -1
	for idx := len(rest) - 1; idx >= 0; idx-- {
		r := strings.ToLower(strings.TrimSpace(rest[idx].Role))
		if r == "" {
			r = "user"
		}
		if r == "user" && len(rest[idx].ToolCalls) == 0 {
			latestUserIdx = idx
			break
		}
	}
	if latestUserIdx < 0 {
		latestUserIdx = 0
	}
	for idx, m := range rest {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role == "" {
			role = "user"
		}
		lastRole = role
		var txt string
		var files []chathub.Attachment
		if role == "tool" {
			switch v := m.Content.(type) {
			case nil:
			case string:
				txt = v
			case []any:
				txt, files = parseContent(v)
				if strings.TrimSpace(txt) == "" && len(files) == 0 {
					txt = mustJSON(v)
				}
			default:
				txt = mustJSON(v)
			}
		} else {
			txt, files = parseContent(m.Content)
		}
		inCurrentTurn := idx >= latestUserIdx
		for j := range files {
			files[j].FromCurrentTurn = inCurrentTurn
		}
		attachments = append(attachments, files...)
		txt = strings.TrimSpace(txt)
		if role == "user" && len(m.ToolCalls) == 0 && txt != "" {
			lastRealUserText = txt
		}
		if len(m.ToolCalls) > 0 {
			if txt != "" {
				b.WriteString(fmt.Sprintf("\n[%s]\n%s\n", role, txt))
			}
			b.WriteString(fmt.Sprintf("\n[%s tool_calls]\n%s\n", role, mustJSON(m.ToolCalls)))
			continue
		}
		if role == "tool" {
			txt = compactToolResult(txt, toolResultPromptLimit)
			b.WriteString(fmt.Sprintf("\n[tool result id=%s]\n%s\n", m.ToolCallID, txt))
			continue
		}
		if txt == "" {
			continue
		}
		b.WriteString(fmt.Sprintf("\n[%s]\n%s\n", role, txt))
	}
	if lastRole == "tool" {
		if lastRealUserText != "" {
			b.WriteString(fmt.Sprintf("\n[continuation]\nThe tool result above was returned by the caller's environment. Continue fulfilling the user's task (%s): invoke the next tool if more steps or error recovery are needed, or provide the final answer.\n", compactToolResult(lastRealUserText, 240)))
		} else {
			b.WriteString("\n[continuation]\nThe tool result above was returned by the caller's environment. Continue the task: invoke the next tool if more steps or error recovery are needed, or provide the final answer.\n")
		}
	}
	return strings.TrimSpace(b.String()), attachments
}
