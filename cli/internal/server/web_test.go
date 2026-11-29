package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWebMode drives the handlers the way the browser build does: no file
// system for uploads, demos with gas measured at build time, and a clear
// answer for what needs the local app.
func TestWebMode(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "cmd", "assayer-web", "demos.json"))
	if err != nil {
		t.Fatal(err)
	}
	var demos []WebDemo
	if err := json.Unmarshal(raw, &demos); err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{Web: true, WebDemos: demos, Networks: []Network{{ID: "testnet", Name: "Testnet", RPC: "127.0.0.1:1", ChainID: "onyx-1", Board: "gno.land/r/x/board"}}})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	if _, cfg := get(t, ts, "/api/config"); cfg["web"] != true || cfg["gno"] != false {
		t.Errorf("config should say web and no gno: %v", cfg)
	}

	src := "package up\n\nvar posts []string\n\nfunc Add(cur realm, s string) { posts = append(posts, s) }\n"
	code, out := post(t, ts, "/api/audit", map[string]any{"source": "files", "files": []map[string]string{{"name": "up.gno", "body": src}}, "bench": `{"sizes":[1,2,3]}`, "gas": "offline"})
	if code != 200 {
		t.Fatalf("upload audit: %d %v", code, out)
	}
	rep := out["report"].(map[string]any)
	if rep["funcs"] != nil || !strings.Contains(strings.Join(toStrings(rep["notes"]), " "), "local app") {
		t.Errorf("an upload gets the static audit and a note about gas: %v", rep["notes"])
	}

	var slow WebDemo
	for _, d := range demos {
		if d.Name == "slowboard" {
			slow = d
		}
	}
	code, out = post(t, ts, "/api/audit", map[string]any{"source": "demo", "demo": "slowboard", "bench": slow.Bench, "gas": "offline"})
	if code != 200 {
		t.Fatalf("demo audit: %d %v", code, out)
	}
	if funcs, _ := out["report"].(map[string]any)["funcs"].([]any); len(funcs) != 4 {
		t.Errorf("slowboard with its bench should carry the 4 measured functions, got %d", len(funcs))
	}

	for _, p := range []string{"/api/verify", "/api/submit-dev", "/api/fund-dev"} {
		if code, out := post(t, ts, p, map[string]any{}); code != 400 || !strings.Contains(out["error"].(string), "local app") {
			t.Errorf("%s should answer that it runs in the local app: %d %v", p, code, out)
		}
	}
}

func get(t *testing.T, ts *httptest.Server, path string) (int, map[string]any) {
	t.Helper()
	res, err := ts.Client().Get(ts.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func toStrings(v any) []string {
	var out []string
	for _, x := range toSlice(v) {
		out = append(out, x.(string))
	}
	return out
}

func toSlice(v any) []any {
	s, _ := v.([]any)
	return s
}
