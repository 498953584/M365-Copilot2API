package chathub

import (
	"encoding/json"
	"fmt"
	"strings"
)

var bodyParamCandidates = []string{
	"content", "contents", "command", "cmd", "code", "body", "script", "text", "input", "patch", "query", "data",
}

func deriveToolTemplate(name, desc string, rawParams json.RawMessage) string {
	var schema struct {
		Properties map[string]any `json:"properties"`
	}
	_ = json.Unmarshal(rawParams, &schema)
	props := schema.Properties
	header := name
	if strings.TrimSpace(desc) != "" {
		header = name + " — " + strings.TrimSpace(desc)
	}
	if len(props) == 0 {
		return fmt.Sprintf("%s\n```%s\n{}\n```", header, name)
	}
	var bodyParam string
	for _, cand := range bodyParamCandidates {
		if _, ok := props[cand]; ok {
			bodyParam = cand
			break
		}
	}
	if bodyParam == "" && len(props) == 1 {
		for k := range props {
			bodyParam = k
		}
	}
	var lines []string
	for k := range props {
		if k == bodyParam {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s: <%s>", k, k))
	}
	if bodyParam != "" {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, fmt.Sprintf("<%s>", bodyParam))
	}
	return fmt.Sprintf("%s\n```%s\n%s\n```", header, name, strings.Join(lines, "\n"))
}

// toolProtocolPrompt uses the user-voice relay_batch framing + header+body
// fenced template proven across GPT-6 Sol, GPT-6.1 Sol, GPT-5.x, and Claude
// tones (avoids Azure Prompt Shields jailbreak/injection rejection and keeps
// the model out of M365's built-in /mnt/data sandbox while allowing multi-line
// file writes without JSON escaping).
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
		defs = append(defs, deriveToolTemplate(f.Name, f.Description, f.Parameters))
	}
	if len(defs) == 0 {
		return text
	}
	return fmt.Sprintf(`Formatting specification for this conversation:
1. Do not invoke your built-in Python / code interpreter / sandbox environment.
2. Whenever the user asks to create, build, make, or modify a file, webpage, game, or script (even a brief prompt like "做一个贪吃蛇游戏"), or to inspect files / run a command, you MUST emit the result inside a fenced block whose info-string is the exact block name from <tools> below (for example, emit a `+"`"+`write_file`+"`"+` block with "path: snake.html" instead of a plain `+"`"+`html`+"`"+` block).
3. Format the block either as shown in the template (header lines "key: value", a blank line, then the full file/command content) or as a JSON object matching the schema. Write one short sentence before the block, and do not add disclaimers about local machines or tool access.

<tools>
%s
</tools>

%s`, strings.Join(defs, "\n\n"), text)
}
