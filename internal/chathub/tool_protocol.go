package chathub

import (
	"encoding/json"
	"fmt"
	"strings"
)

// toolProtocolPrompt follows the community-compatible M365 convention:
// definitions are wrapped in <tools>, and calls are emitted as a fenced block
// whose info string is the exact tool name.
func toolProtocolPrompt(text string, tools []Tool, choice any, hasPlugins bool) string {
	if len(tools) == 0 || strings.EqualFold(fmt.Sprint(choice), "none") {
		if hasPlugins {
			return text
		}
		return fmt.Sprintf("Please answer the following request in full. Do not truncate or abbreviate your response.\n\n%s", text)
	}
	if hasPlugins {
		return text
	}
	var defs []string
	for _, t := range tools {
		var f struct {
			Name, Description string
			Parameters        json.RawMessage `json:"parameters"`
		}
		if json.Unmarshal(t.Function, &f) != nil || f.Name == "" {
			continue
		}
		params := strings.TrimSpace(string(f.Parameters))
		if params == "" || params == "null" {
			params = "{}"
		}
		defs = append(defs, fmt.Sprintf("%s — %s\n```%s\n%s\n```", f.Name, f.Description, f.Name, params))
	}
	if len(defs) == 0 {
		return text
	}
	return fmt.Sprintf("Execution and tool-calling rules:\n- The tools listed in <tools> below are real, active, and executed on the caller's environment.\n- Do NOT invoke any built-in code interpreter, Python sandbox, or cloud container, and do NOT emit ```python or ```code blocks for execution or claim files live in /mnt/data.\n- Whenever the task requires an external action or inspection, emit one or more fenced code blocks where the fence info string is the exact tool name from <tools> and the body is a JSON object matching that tool's parameters. Multiple independent calls may be emitted in one response.\n- Do not claim a tool is unavailable, do not wrap tool blocks in XML or prose quotes, and wait for the tool result before claiming completion.\n- Before each tool block, write one short single-line sentence stating what you are about to do without repeating yourself.\n\n<tools>\n%s\n</tools>\n\nUser request:\n%s", strings.Join(defs, "\n\n"), text)
}
