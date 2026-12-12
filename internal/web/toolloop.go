package web

import (
	"encoding/json"
	"fmt"
	"log"
	"m365-copilot2api/internal/chathub"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

type detectedToolCall struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func toolType(name string, tools []map[string]any) string {
	for _, t := range tools {
		f, _ := t["function"].(map[string]any)
		if n, _ := f["name"].(string); n == name {
			if typ, _ := t["type"].(string); typ != "" {
				return typ
			}
		}
	}
	return "function"
}

func allowedToolNames(tools []map[string]any) map[string]bool {
	out := map[string]bool{}
	for _, t := range tools {
		if f, ok := t["function"].(map[string]any); ok {
			if n, ok := f["name"].(string); ok && n != "" {
				out[n] = true
			}
		}
	}
	return out
}

type rejectedToolCall struct {
	Name   string
	Reason string
}

var (
	strippedPSEnvMethodRe     = regexp.MustCompile(`(?i)(^|[\s=(,;{|&'"]):((?:GetEnvironmentVariable|SetEnvironmentVariable|ExpandEnvironmentVariables|GetFolderPath|GetCommandLineArgs)\()`)
	strippedPSConvertMethodRe = regexp.MustCompile(`(?i)(^|[\s=(,;{|&'"]):((?:FromBase64String|ToBase64String)\()`)
)

// repairUpstreamStrippedBracketColons restores PowerShell static type qualifiers
// like [System.Environment]:: or [System.Convert]:: when M365 ChatHub's server
// citation scrubber strips bare single-token "[Environment]:" / "[Convert]:".
func repairUpstreamStrippedBracketColons(s string) string {
	if !strings.ContainsRune(s, ':') {
		return s
	}
	s = strippedPSEnvMethodRe.ReplaceAllString(s, "${1}[System.Environment]::${2}")
	s = strippedPSConvertMethodRe.ReplaceAllString(s, "${1}[System.Convert]::${2}")
	return s
}

// normalizeToolArgsForSchema maps common synonymous argument keys
// (e.g. "cmd" -> "command", "path" -> "file_path") when a tool's schema
// declares one specific key, supplies default metadata like "description"
// when required alongside action arguments, and strips undeclared extra keys
// when additionalProperties is false so valid tool calls are not discarded
// over minor parameter-naming mismatches.
func normalizeToolArgsForSchema(args map[string]any, fn map[string]any) bool {
	if args == nil || fn == nil {
		return false
	}
	params, ok := fn["parameters"].(map[string]any)
	if !ok || params == nil {
		return false
	}
	props, _ := params["properties"].(map[string]any)
	if props == nil {
		return false
	}
	changed := false
	aliasGroups := [][]string{
		{"input", "command", "cmd", "code", "script", "patch", "patchText"},
		{"file_path", "path", "filePath", "filepath", "filename", "file", "target_file"},
		{"content", "contents", "text", "body", "data"},
		{"old_string", "old_str", "old", "search", "target"},
		{"new_string", "new_str", "new", "replace", "replacement"},
		{"query", "q", "search_query", "keyword"},
		{"url", "uri", "link"},
		{"skill", "skill_name", "name"},
	}
	for _, group := range aliasGroups {
		var targetKey string
		for _, k := range group {
			if _, declared := props[k]; declared {
				targetKey = k
				break
			}
		}
		if targetKey == "" {
			continue
		}
		if _, alreadySet := args[targetKey]; alreadySet {
			continue
		}
		for _, k := range group {
			if k == targetKey {
				continue
			}
			if val, exists := args[k]; exists && val != nil {
				if _, isDeclared := props[k]; !isDeclared {
					args[targetKey] = val
					delete(args, k)
					changed = true
					break
				}
			}
		}
	}
	if reqList, ok := params["required"].([]any); ok {
		for _, rawReq := range reqList {
			reqKey, _ := rawReq.(string)
			if strings.EqualFold(reqKey, "description") {
				if _, exists := args[reqKey]; !exists && len(args) > 0 {
					args[reqKey] = "Execute tool action"
					changed = true
				}
			}
		}
	}
	if ap, ok := params["additionalProperties"].(bool); ok && !ap {
		for k := range args {
			if _, declared := props[k]; !declared {
				delete(args, k)
				changed = true
			}
		}
	}
	for _, key := range []string{"input", "command", "cmd", "code", "script"} {
		if raw, ok := args[key].(string); ok {
			if repaired := repairUpstreamStrippedBracketColons(raw); repaired != raw {
				args[key] = repaired
				changed = true
			}
		}
	}
	return changed
}

// validateDetectedToolCalls is the final trust boundary before a model-selected
// call is serialized to the client. ChatHub/native events and model-generated
// routing text are both untrusted: an undeclared name such as "unknown_tool"
// must never escape to Claude Code, Codex, or another local tool runner.
func validateDetectedToolCalls(calls []detectedToolCall, tools []map[string]any, choice any) ([]detectedToolCall, []rejectedToolCall) {
	valid := make([]detectedToolCall, 0, len(calls))
	rejected := make([]rejectedToolCall, 0)
	for _, call := range calls {
		fn := toolFunction(call.Name, tools)
		if fn == nil {
			rejected = append(rejected, rejectedToolCall{Name: call.Name, Reason: "tool was not declared by the client"})
			continue
		}
		if !toolChoiceAllows(choice, call.Name) {
			rejected = append(rejected, rejectedToolCall{Name: call.Name, Reason: "tool_choice does not allow this tool"})
			continue
		}
		args := map[string]any{}
		if len(call.Arguments) == 0 || string(call.Arguments) == "null" {
			call.Arguments = json.RawMessage(`{}`)
		} else if err := json.Unmarshal(call.Arguments, &args); err != nil {
			rejected = append(rejected, rejectedToolCall{Name: call.Name, Reason: "arguments are not a JSON object"})
			continue
		}
		if normalizeToolArgsForSchema(args, fn) {
			if b, err := json.Marshal(args); err == nil {
				call.Arguments = b
			}
		}
		if err := schemaValid(args, fn); err != nil {
			rejected = append(rejected, rejectedToolCall{Name: call.Name, Reason: err.Error()})
			continue
		}
		if call.ID == "" {
			call.ID = callID(call.Name, string(call.Arguments), len(valid))
		}
		if call.Type == "" {
			call.Type = toolType(call.Name, tools)
		}
		valid = append(valid, call)
	}
	return valid, rejected
}

func toolChoiceAllows(choice any, name string) bool {
	if choice == nil {
		return true
	}
	if s, ok := choice.(string); ok {
		return s != "none" && (s != "required" || name != "")
	}
	if m, ok := choice.(map[string]any); ok {
		if f, ok := m["function"].(map[string]any); ok {
			n, _ := f["name"].(string)
			return n == name
		}
		if n, ok := m["name"].(string); ok {
			return n == name
		}
	}
	return true
}

// callID returns a globally unique tool call id. Content hashes previously
// collided when the same tool+arguments was invoked again (duplicate tool call
// id errors from clients), so uniqueness must not depend on call content.
func callID(name, args string, index int) string {
	return "call_" + strings.ReplaceAll(uuid.NewString(), "-", "")
}

func extractToolCalls(text string, tools []map[string]any, choice any) ([]detectedToolCall, bool) {
	allowed := allowedToolNames(tools)
	var out []detectedToolCall
	remaining := text
	for {
		start := strings.Index(remaining, "<m365-tool-call>")
		if start < 0 {
			break
		}
		end := strings.Index(remaining[start:], "</m365-tool-call>")
		if end < 0 {
			break
		}
		end += start
		content := remaining[start+len("<m365-tool-call>") : end]
		remaining = remaining[end+len("</m365-tool-call>"):]
		var raw any
		if json.Unmarshal([]byte(content), &raw) != nil {
			continue
		}
		items := []any{raw}
		if arr, ok := raw.([]any); ok {
			items = arr
		}
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			n, _ := m["name"].(string)
			if !allowed[n] || !toolChoiceAllows(choice, n) {
				continue
			}
			a, _ := json.Marshal(m["arguments"])
			out = append(out, detectedToolCall{ID: callID(n, string(a), len(out)), Type: toolType(n, tools), Name: n, Arguments: a})
		}
	}
	return out, len(out) > 0
}

func validateToolResult(messages []oaiMsg, known map[string]bool) error {
	for _, m := range messages {
		if m.Role == "tool" {
			if m.ToolCallID == "" {
				return fmt.Errorf("tool_call_id required")
			}
			if len(known) > 0 && !known[m.ToolCallID] {
				return fmt.Errorf("unknown tool_call_id: %s", m.ToolCallID)
			}
		}
	}
	return nil
}

var toolRefusalPatterns = []string{
	"tools are not available",
	"tool is not available",
	"not actually registered",
	"not actually available",
	"not available in this session",
	"工具不可用",
	"工具未暴露",
	"没有可用的工具",
	"无法调用本地工具",
}

func isToolRefusal(text string) bool {
	if len(text) >= 1200 {
		return false
	}
	low := strings.ToLower(text)
	for _, p := range toolRefusalPatterns {
		if strings.Contains(low, strings.ToLower(p)) {
			return true
		}
	}
	return false
}

func isContentPolicyBlock(text string) bool {
	return chathub.IsContentPolicyBlock(text)
}

var strictSandboxHallucinationLiterals = []string{
	"/mnt/data",
	"实际可访问的工作目录",
	"当前工作目录为 /mnt",
	"only have access to /mnt",
	"只提供 linux 容器",
	"cannot access the windows path",
	"no windows execution",
	"don't have a windows",
	"cannot execute on windows",
	"no execution channel",
	"没有 windows 执行通道",
	"没有执行通道",
	"无法继续修改你的 windows",
	"无法访问你的 windows",
	"无法修改你的 windows",
	"无法继续访问那台 windows",
	"无法访问那台 windows",
	"无法继续访问你的 windows",
	"工具环境无法继续访问",
	"当前这轮工具环境无法",
	"no access to your windows",
	"cannot access the windows workspace",
	"cannot access that windows",
	"unable to access your windows",
	"unable to continue accessing",
	"this tool environment cannot access",
	"内置沙盒",
	"云端沙盒",
}

var strictSandboxHallucinationRe = regexp.MustCompile(`(?i)(?:` +
	`(?:当前这轮)?工具环境无法(?:继续)?(?:访问|修改|操作|连接)|` +
	`无法(?:继续)?(?:访问|修改|操作)(?:(?:你的|那台)\s*windows|(?:\s*当前)?\s*windows\s*(?:本机|工作区|环境|机器))|` +
	`实际可访问的工作目录是?\s*/mnt|` +
	`(?:(?:lost|no)\s+access\s+to|cannot\s+access|unable\s+to\s+(?:continue\s+)?access(?:ing)?)\s+(?:your|the|that)\s+windows\s*(?:workspace|machine|host|environment)|` +
	`this\s+tool\s+environment\s+(?:cannot|can\s+no\s+longer)\s+access` +
	`)`)

var sandboxHallucinationPatterns = []string{
	"I can run that for you",
	"I'll run that",
	"let me run that",
	"let me execute",
	"running in sandbox",
	"executing in sandbox",
	"code interpreter",
	"python sandbox",
	"sandbox environment",
	"linux container",
	"linux sandbox",
	"cloud sandbox",
	"execution environment has changed",
	"only provides Linux",
	"cannot run commands on",
	"don't have command execution",
	"无法执行命令",
	"执行环境已经切换",
	"I don't have SSH access tools",
	"I don't have any tools",
	"none of which can reach",
}

func isStrictSandboxDelusion(text string) bool {
	if text == "" {
		return false
	}
	low := strings.ToLower(text)
	for _, p := range strictSandboxHallucinationLiterals {
		if strings.Contains(low, p) {
			return true
		}
	}
	return strictSandboxHallucinationRe.MatchString(text)
}

func isSandboxHallucination(text string) bool {
	if isStrictSandboxDelusion(text) {
		return true
	}
	low := strings.ToLower(text)
	for _, p := range sandboxHallucinationPatterns {
		if strings.Contains(low, strings.ToLower(p)) {
			return true
		}
	}
	return false
}

func shouldEjectAnswer(text string, hasTools bool) bool {
	return hasTools && (isSandboxHallucination(text) || isToolRefusal(text))
}

func nextSandboxSegmentEnd(s string) (int, bool) {
	for i := 0; i < len(s); {
		if s[i] == '\n' {
			return i + 1, true
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		if r == '。' || r == '！' || r == '？' {
			end := i + sz
			if end < len(s) && s[end] == '\r' {
				end++
			}
			if end < len(s) && s[end] == '\n' {
				end++
			}
			return end, true
		}
		if (r == '.' || r == '!' || r == '?') && i+sz < len(s) {
			next := s[i+sz]
			if next == ' ' || next == '\t' || next == '\r' || next == '\n' {
				return i + sz + 1, true
			}
		}
		i += sz
	}
	return 0, false
}

func filterStrictSandboxSegments(text string, collapseBlanks bool, logDrops bool) string {
	if text == "" {
		return text
	}
	var out strings.Builder
	rest := text
	for rest != "" {
		end, ok := nextSandboxSegmentEnd(rest)
		if !ok {
			if isStrictSandboxDelusion(rest) {
				if logDrops {
					log.Printf("[sandbox-eject] late stripped final sandbox delusion len=%d", len(rest))
				}
			} else {
				out.WriteString(rest)
			}
			break
		}
		seg := rest[:end]
		rest = rest[end:]
		if isStrictSandboxDelusion(seg) {
			if logDrops {
				log.Printf("[sandbox-eject] late stripped sandbox delusion len=%d", len(seg))
			}
			continue
		}
		out.WriteString(seg)
	}
	res := out.String()
	if collapseBlanks {
		for strings.Contains(res, "\n\n\n") {
			res = strings.ReplaceAll(res, "\n\n\n", "\n\n")
		}
		return strings.TrimSpace(res)
	}
	return res
}

func stripStrictSandboxDelusions(text string) string {
	if !isStrictSandboxDelusion(text) {
		return text
	}
	return filterStrictSandboxSegments(text, true, false)
}

// scrubHistoricalSandboxClaims removes prior assistant /mnt/data or
// lost-Windows-workspace delusions from flattened history when caller tools
// are active, preventing long sessions from parroting old sandbox turns.
func scrubHistoricalSandboxClaims(messages []oaiMsg) []oaiMsg {
	if len(messages) == 0 {
		return messages
	}
	out := make([]oaiMsg, len(messages))
	copy(out, messages)
	for i, m := range out {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if role != "assistant" || len(m.ToolCalls) > 0 {
			continue
		}
		switch v := m.Content.(type) {
		case string:
			if isStrictSandboxDelusion(v) {
				m.Content = stripStrictSandboxDelusions(v)
				out[i] = m
			}
		case []any:
			changed := false
			copied := make([]any, len(v))
			for j, raw := range v {
				pm, ok := raw.(map[string]any)
				if !ok {
					copied[j] = raw
					continue
				}
				if txt, ok := pm["text"].(string); ok && isStrictSandboxDelusion(txt) {
					nm := make(map[string]any, len(pm))
					for k, val := range pm {
						nm[k] = val
					}
					nm["text"] = stripStrictSandboxDelusions(txt)
					copied[j] = nm
					changed = true
					continue
				}
				copied[j] = pm
			}
			if changed {
				m.Content = copied
				out[i] = m
			}
		}
	}
	return out
}

type lateSandboxStreamFilter struct {
	enabled bool
	pending string
}

func lastSandboxBoundaryPos(s string) int {
	pos := 0
	for {
		end, ok := nextSandboxSegmentEnd(s[pos:])
		if !ok {
			return pos
		}
		pos += end
	}
}

func newLateSandboxStreamFilter(enabled bool) *lateSandboxStreamFilter {
	return &lateSandboxStreamFilter{enabled: enabled}
}

func (f *lateSandboxStreamFilter) Push(chunk string) string {
	if f == nil || !f.enabled {
		return chunk
	}
	if chunk == "" {
		return ""
	}
	f.pending += chunk
	var out strings.Builder
	if cutPos := lastSandboxBoundaryPos(f.pending); cutPos > 0 {
		ready := f.pending[:cutPos]
		f.pending = f.pending[cutPos:]
		out.WriteString(filterStrictSandboxSegments(ready, false, true))
	}
	const maxUnboundedLineBytes = 1536
	const keepTailBytes = 256
	if len(f.pending) > maxUnboundedLineBytes {
		cut := len(f.pending) - keepTailBytes
		for cut > 0 && !utf8.RuneStart(f.pending[cut]) {
			cut--
		}
		if sp := strings.LastIndexByte(f.pending[:cut], ' '); sp > maxUnboundedLineBytes/2 {
			cut = sp + 1
		}
		if cut > 0 {
			head := f.pending[:cut]
			f.pending = f.pending[cut:]
			if isStrictSandboxDelusion(head) {
				log.Printf("[sandbox-eject] late stripped unpunctuated sandbox delusion len=%d", len(head))
			} else {
				out.WriteString(head)
			}
		}
	}
	return out.String()
}

func (f *lateSandboxStreamFilter) Flush() string {
	if f == nil {
		return ""
	}
	rest := f.pending
	f.pending = ""
	if !f.enabled || rest == "" {
		return rest
	}
	return filterStrictSandboxSegments(rest, false, true)
}
