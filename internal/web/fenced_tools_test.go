package web

import (
	"encoding/json"
	"testing"
)

func TestFencedWorkspaceShellIsStructuredToolCall(t *testing.T) {
	tools := []map[string]any{{"type": "function", "function": map[string]any{"name": "workspace_shell"}}}
	calls := fencedToolCalls("```workspace_shell\n{\"command\":\"find /workspace -type f -o -type d | sort\"}\n```", tools, "auto")
	if len(calls) != 1 {
		t.Fatalf("expected one structured tool call, got %d", len(calls))
	}
	if calls[0].Name != "workspace_shell" {
		t.Fatalf("unexpected tool name %q", calls[0].Name)
	}
	if string(calls[0].Arguments) != `{"command":"find /workspace -type f -o -type d | sort"}` {
		t.Fatalf("unexpected arguments: %s", calls[0].Arguments)
	}
}

func TestFencedBashNotConvertedWhenUndeclared(t *testing.T) {
	// Issue #12: no bash tool declared -> code blocks must stay as text.
	calls := fencedToolCalls("```powershell\nGet-Process\n```", nil, "auto")
	if len(calls) != 0 {
		t.Fatalf("undeclared shell conversion must not happen, got %d calls", len(calls))
	}
}

func TestFencedBashConvertedWhenDeclared(t *testing.T) {
	tools := []map[string]any{{"type": "function", "function": map[string]any{"name": "bash"}}}
	calls := fencedToolCalls("```bash\nls -la\n```", tools, "auto")
	if len(calls) != 1 || calls[0].Name != "bash" {
		t.Fatalf("declared bash should convert, got %+v", calls)
	}
	if string(calls[0].Arguments) != `{"command":"ls -la"}` {
		t.Fatalf("unexpected arguments: %s", calls[0].Arguments)
	}
}

func TestFencedWriteFileMapsToCapitalizedWriteWithFilePath(t *testing.T) {
	tools := []map[string]any{{
		"type": "function",
		"function": map[string]any{
			"name": "Write",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"file_path": map[string]any{"type": "string"},
					"content":   map[string]any{"type": "string"},
				},
				"required": []any{"file_path", "content"},
			},
		},
	}}
	reply := "下面是一个可直接运行的贪吃蛇游戏。\n\n```write_file\npath: snake.html\n\n<!DOCTYPE html>\n<html><body>Snake</body></html>\n```"
	raw := fencedToolCalls(reply, tools, "auto")
	valid, rejected := validateDetectedToolCalls(raw, tools, "auto")
	if len(rejected) != 0 || len(valid) != 1 {
		t.Fatalf("valid=%+v rejected=%+v", valid, rejected)
	}
	if valid[0].Name != "Write" {
		t.Fatalf("got name=%q, want Write", valid[0].Name)
	}
	var gotArgs map[string]string
	if err := json.Unmarshal(valid[0].Arguments, &gotArgs); err != nil {
		t.Fatal(err)
	}
	if gotArgs["file_path"] != "snake.html" || gotArgs["content"] != "<!DOCTYPE html>\n<html><body>Snake</body></html>" {
		t.Fatalf("unexpected arguments: %#v", gotArgs)
	}
}
