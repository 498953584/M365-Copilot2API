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
	return fmt.Sprintf("You are an execution agent on the caller's local machine. The tools below are real, active, and callable right now. Windows paths like D:\\ and relative workspace paths are directly accessible through these tools. Do NOT use any built-in code interpreter, Python sandbox, or cloud execution environment. Do NOT emit backtick-backtick-backtick-python or backtick-backtick-backtick-code blocks for execution. Do NOT mention Linux containers, /mnt/data, cloud sandboxes, or claim that you lack file-editing tools or only have web search / Python / page tools.\nWhen the user's request asks you to inspect, create, modify, or enhance files/code, act immediately by emitting a fenced tool block instead of writing a long plan. Each tool block's info string is the exact tool name and its body is a JSON object of arguments matching the schema below. Do not analyze whether tools are registered or available — they are. Wait for the tool result before claiming completion.\nBefore each fenced tool block, write one short sentence saying what you are about to do, so the user can follow along in real time.\n\n<tools>\n%s\n</tools>\n\nUser request:\n%s", strings.Join(defs, "\n\n"), text)
}
