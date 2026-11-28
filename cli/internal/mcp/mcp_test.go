package mcp

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestServe(t *testing.T) {
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"audit_dir","arguments":{"dir":"../../../demo/r/leakyvault"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"explain_rule","arguments":{"rule":"s01"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"nope"}`,
	}, "\n")
	var out bytes.Buffer
	if err := Serve(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("want 5 responses (notification gets none), got %d:\n%s", len(lines), out.String())
	}
	var resp []map[string]any
	for _, l := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatal(err)
		}
		resp = append(resp, m)
	}
	tools := resp[1]["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 4 {
		t.Errorf("want 4 tools, got %d", len(tools))
	}
	text := resp[2]["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, "AS-S01") || !strings.Contains(text, "49/100") {
		t.Errorf("audit_dir text: %.300s", text)
	}
	if !strings.Contains(resp[3]["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string), "Attacker") {
		t.Error("explain_rule should return the card")
	}
	if resp[4]["error"] == nil {
		t.Error("unknown method must be an error")
	}
}
