package web

import (
	"encoding/json"
	"regexp"
	"strings"
)

var fencedToolCall = regexp.MustCompile("(?s)```([A-Za-z0-9_-]+)\\s*\\n(.*?)\\n```")

// declaredShell returns the shell-ish tool name the client actually
// declared (Bash/bash/sh/shell/powershell/cmd/exec...), or "" if none.
func declaredShell(allowed map[string]bool) string {
	candidates := []string{"bash", "Bash", "sh", "shell", "Shell", "powershell", "PowerShell", "cmd", "exec_command", "run_command", "execute_command", "run_shell_command", "exec", "Exec"}
	for _, n := range candidates {
		if allowed[n] {
			return n
		}
	}
	for declared := range allowed {
		low := strings.ToLower(declared)
		for _, n := range candidates {
			if low == strings.ToLower(n) {
				return declared
			}
		}
	}
	return ""
}

// resolveDeclaredToolName maps a model-emitted fence info-string (such as
// "write_file", "write", "read_file", "edit_file", or case variants like
// "write" vs "Write") to the exact tool name declared by the client.
func resolveDeclaredToolName(name string, allowed map[string]bool) (string, bool) {
	if allowed[name] {
		return name, true
	}
	low := strings.ToLower(strings.TrimSpace(name))
	for declared := range allowed {
		if strings.ToLower(declared) == low {
			return declared, true
		}
	}
	aliasGroups := [][]string{
		{"write", "write_file", "create_file", "write_to_file", "save_file"},
		{"read", "read_file", "view_file", "cat_file"},
		{"edit", "edit_file", "str_replace", "replace_in_file"},
		{"glob", "find_files", "list_files"},
		{"grep", "search_files", "ripgrep"},
	}
	for _, group := range aliasGroups {
		inGroup := false
		for _, g := range group {
			if low == g {
				inGroup = true
				break
			}
		}
		if !inGroup {
			continue
		}
		for declared := range allowed {
			dLow := strings.ToLower(declared)
			for _, g := range group {
				if dLow == g {
					return declared, true
				}
			}
		}
	}
	return "", false
}

func declaredWriteTool(tools []map[string]any) (string, string, string) {
	for _, t := range tools {
		fn, _ := t["function"].(map[string]any)
		if fn == nil {
			continue
		}
		name, _ := fn["name"].(string)
		low := strings.ToLower(name)
		if low != "write_file" && low != "write" && low != "create_file" && low != "write_to_file" && low != "save_file" {
			continue
		}
		params, _ := fn["parameters"].(map[string]any)
		props, _ := params["properties"].(map[string]any)
		pathKey, contentKey := "", ""
		for _, pk := range []string{"path", "file_path", "filePath", "filepath", "filename", "file", "target_file"} {
			if _, ok := props[pk]; ok {
				pathKey = pk
				break
			}
		}
		for _, ck := range []string{"content", "contents", "text", "body", "code", "data"} {
			if _, ok := props[ck]; ok {
				contentKey = ck
				break
			}
		}
		if pathKey != "" && contentKey != "" {
			return name, pathKey, contentKey
		}
	}
	return "", "", ""
}

var filenameHintPattern = regexp.MustCompile(`(?i)\b([A-Za-z0-9_./\\-]+\.(?:html|htm|js|ts|tsx|jsx|py|css|json|md|txt))\b`)

// buildShellToolArgs constructs the JSON arguments for a shell-like or custom
// execution tool according to the parameter names declared in its schema
// ("input" for Codex custom exec, "cmd" for exec_command, or "command" by default).
func buildShellToolArgs(toolName string, tools []map[string]any, cmd string, extra map[string]any) ([]byte, string) {
	fn := toolFunction(toolName, tools)
	typ := toolType(toolName, tools)
	key := "command"
	allowExtra := true
	if fn != nil {
		if params, ok := fn["parameters"].(map[string]any); ok {
			if ap, ok := params["additionalProperties"].(bool); ok && !ap {
				allowExtra = false
			}
			if props, ok := params["properties"].(map[string]any); ok {
				if _, hasCommand := props["command"]; hasCommand {
					key = "command"
				} else if _, hasCmd := props["cmd"]; hasCmd {
					key = "cmd"
				} else if _, hasInput := props["input"]; hasInput {
					key = "input"
				}
			}
		}
	}
	payload := map[string]any{key: cmd}
	if allowExtra && extra != nil && key == "command" {
		if extra["timeout"] != nil {
			payload["timeout"] = extra["timeout"]
		}
		if extra["workdir"] != nil {
			payload["workdir"] = extra["workdir"]
		}
	}
	b, _ := json.Marshal(payload)
	return b, typ
}

var bodyParamOrder = []string{
	"content", "contents", "command", "cmd", "code", "body", "script", "text", "input", "patch", "query", "data",
}

// matchDeclaredPropKey resolves a header key written by the model (e.g. "path")
// to the property name declared in the tool's schema (e.g. "file_path").
func matchDeclaredPropKey(key string, props map[string]any, bodyParam string) (string, bool) {
	if _, ok := props[key]; ok && key != bodyParam {
		return key, true
	}
	low := strings.ToLower(key)
	for k := range props {
		if k != bodyParam && strings.ToLower(k) == low {
			return k, true
		}
	}
	pathAliases := map[string]bool{"path": true, "file_path": true, "filepath": true, "filename": true, "file": true, "target_file": true}
	if pathAliases[low] {
		for _, cand := range []string{"file_path", "path", "filePath", "filepath", "filename", "file", "target_file"} {
			if _, ok := props[cand]; ok && cand != bodyParam {
				return cand, true
			}
		}
	}
	return "", false
}

// parseHeaderBodyToolArgs parses the escaping-free fenced tool format:
//
//	path: D:\test_projects\m365\snake\snake.html
//
//	<!DOCTYPE html>
//	...
//
// according to the tool's declared JSON schema properties.
func parseHeaderBodyToolArgs(toolName string, tools []map[string]any, raw string) (map[string]any, bool) {
	fn := toolFunction(toolName, tools)
	if fn == nil {
		return nil, false
	}
	params, _ := fn["parameters"].(map[string]any)
	if params == nil {
		return nil, false
	}
	props, _ := params["properties"].(map[string]any)
	if len(props) == 0 {
		return nil, false
	}
	var bodyParam string
	for _, cand := range bodyParamOrder {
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
	raw = strings.TrimPrefix(raw, "\r\n")
	raw = strings.TrimPrefix(raw, "\n")
	lines := strings.Split(raw, "\n")
	out := map[string]any{}
	i := 0
	for ; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		if strings.TrimSpace(line) == "" {
			i++
			break
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			break
		}
		key := strings.TrimSpace(line[:colon])
		val := strings.TrimSpace(line[colon+1:])
		mappedKey, ok := matchDeclaredPropKey(key, props, bodyParam)
		if !ok {
			break
		}
		val = strings.Trim(val, `"'`)
		out[mappedKey] = val
	}
	rest := strings.TrimRight(strings.Join(lines[i:], "\n"), "\r\n")
	if bodyParam != "" && (len(out) > 0 || len(props) == 1) {
		out[bodyParam] = rest
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

func fencedToolCalls(text string, tools []map[string]any, choice any) []detectedToolCall {
	allowed := allowedToolNames(tools)
	shell := declaredShell(allowed)
	var out []detectedToolCall
	for _, m := range fencedToolCall.FindAllStringSubmatch(text, -1) {
		name := m[1]
		args := strings.TrimSpace(m[2])
		var v any
		_ = json.Unmarshal([]byte(args), &v)
		lowName := strings.ToLower(name)
		// Auto-convert bash/shell/exec code blocks to tool calls, but only when
		// the client declared a shell tool.
		if lowName == "bash" || lowName == "sh" || lowName == "shell" || lowName == "powershell" || lowName == "pwsh" || lowName == "cmd" || lowName == "exec" || lowName == "exec_command" || lowName == "run_command" {
			converted := name
			if !allowed[name] {
				if shell == "" {
					continue
				}
				converted = shell
			}
			if obj, ok := v.(map[string]any); ok {
				for _, k := range []string{"command", "cmd", "input"} {
					if cmd, ok := obj[k].(string); ok && strings.TrimSpace(cmd) != "" {
						cmdBytes, typ := buildShellToolArgs(converted, tools, cmd, obj)
						out = append(out, detectedToolCall{ID: callID(converted, string(cmdBytes), len(out)), Type: typ, Name: converted, Arguments: cmdBytes})
						break
					}
				}
				continue
			}
			if v == nil && args != "" {
				if hb, ok := parseHeaderBodyToolArgs(converted, tools, args); ok {
					b, _ := json.Marshal(hb)
					out = append(out, detectedToolCall{ID: callID(converted, string(b), len(out)), Type: toolType(converted, tools), Name: converted, Arguments: b})
					continue
				}
				cmdBytes, typ := buildShellToolArgs(converted, tools, args, nil)
				out = append(out, detectedToolCall{ID: callID(converted, string(cmdBytes), len(out)), Type: typ, Name: converted, Arguments: cmdBytes})
				continue
			}
			continue
		}
		resolvedName, isAllowed := resolveDeclaredToolName(name, allowed)
		if !isAllowed || !toolChoiceAllows(choice, resolvedName) {
			continue
		}
		name = resolvedName
		if v == nil {
			if hb, ok := parseHeaderBodyToolArgs(name, tools, m[2]); ok {
				b, _ := json.Marshal(hb)
				out = append(out, detectedToolCall{ID: callID(name, string(b), len(out)), Type: toolType(name, tools), Name: name, Arguments: b})
				continue
			}
			// Support raw-input custom tools (e.g. apply_patch) emitted as a
			// fenced block whose body is the raw patch/input text.
			if toolType(name, tools) == "custom" && args != "" {
				b, _ := json.Marshal(map[string]any{"input": args})
				out = append(out, detectedToolCall{ID: callID(name, string(b), len(out)), Type: "custom", Name: name, Arguments: b})
			}
			continue
		}
		if obj, ok := v.(map[string]any); ok {
			if fn := toolFunction(name, tools); fn != nil {
				normalizeToolArgsForSchema(obj, fn)
				v = obj
			}
		}
		b, _ := json.Marshal(v)
		out = append(out, detectedToolCall{ID: callID(name, string(b), len(out)), Type: toolType(name, tools), Name: name, Arguments: b})
	}
	// Also check for plain JSON objects with a "command" field (not in fenced blocks)
	if len(out) == 0 && shell != "" {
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
			if cmd, ok := obj["command"].(string); ok && cmd != "" {
				cmdBytes, typ := buildShellToolArgs(shell, tools, cmd, obj)
				out = append(out, detectedToolCall{ID: callID(shell, string(cmdBytes), len(out)), Type: typ, Name: shell, Arguments: cmdBytes})
				break
			}
		}
	}
	// Fallback: if the caller declared a write_file tool and the model still
	// emitted a full ```html block (with <!DOCTYPE html> or <html) instead of
	// addressing the tool name, convert the block into a write_file call.
	if len(out) == 0 && toolChoiceAllows(choice, "") {
		if writeTool, pathKey, contentKey := declaredWriteTool(tools); writeTool != "" && toolChoiceAllows(choice, writeTool) {
			for _, m := range fencedToolCall.FindAllStringSubmatch(text, -1) {
				lang := strings.ToLower(strings.TrimSpace(m[1]))
				body := strings.TrimSpace(m[2])
				if lang == "html" && len(body) > 80 && (strings.Contains(strings.ToLower(body), "<!doctype html") || strings.Contains(strings.ToLower(body), "<html")) {
					targetPath := "index.html"
					if fm := filenameHintPattern.FindStringSubmatch(text); len(fm) > 1 && strings.HasSuffix(strings.ToLower(fm[1]), ".html") {
						targetPath = fm[1]
					} else if strings.Contains(body, "贪吃蛇") || strings.Contains(strings.ToLower(body), "snake") {
						targetPath = "snake.html"
					}
					b, _ := json.Marshal(map[string]any{pathKey: targetPath, contentKey: body})
					out = append(out, detectedToolCall{ID: callID(writeTool, string(b), len(out)), Type: toolType(writeTool, tools), Name: writeTool, Arguments: b})
					break
				}
			}
		}
	}
	return out
}
