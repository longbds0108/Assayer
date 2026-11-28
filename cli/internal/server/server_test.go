package server

import (
	"assayer/internal/audit"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func newTest(t *testing.T) *httptest.Server {
	t.Helper()
	ws, _ := filepath.Abs(filepath.Join("..", "..", ".."))
	s, err := New(Config{Workspace: ws, Networks: []Network{{ID: "local", Name: "Local", RPC: "127.0.0.1:1", ChainID: "dev", Board: "gno.land/r/assayer/board"}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func post(t *testing.T, ts *httptest.Server, path string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	res, err := http.Post(ts.URL+path, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestStaticAndConfig(t *testing.T) {
	ts := newTest(t)
	for _, p := range []string{"/", "/app.js", "/app.css", "/api/config", "/api/rules", "/api/demos"} {
		res, err := http.Get(ts.URL + p)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("GET %s: %v %v", p, err, res.StatusCode)
		}
	}
}

func TestAuditDemoAndUpload(t *testing.T) {
	ts := newTest(t)
	code, out := post(t, ts, "/api/audit", map[string]any{"source": "demo", "demo": "leakyvault"})
	if code != 200 {
		t.Fatalf("demo audit: %d %v", code, out)
	}
	rep := out["report"].(map[string]any)
	if rep["scores"].(map[string]any)["overall"].(float64) != 49 {
		t.Errorf("leakyvault overall: %v", rep["scores"])
	}
	// Upload without gnomod.toml: package path derived from the package clause.
	code, out = post(t, ts, "/api/audit", map[string]any{"source": "files", "files": []map[string]string{
		{"name": "x.gno", "body": "package counter\n\nvar n int\n\n// Inc adds one.\nfunc Inc(cur realm) { n++ }\n"},
	}})
	if code != 200 || out["report"].(map[string]any)["pkgpath"] != "gno.land/r/demo/counter" {
		t.Fatalf("upload: %d %v", code, out)
	}
	// Path traversal and bad paths are rejected.
	code, out = post(t, ts, "/api/audit", map[string]any{"source": "files", "pkgpath": "evil.com/x",
		"files": []map[string]string{{"name": "a.gno", "body": "package a"}}})
	if code != 400 || !strings.Contains(out["error"].(string), "invalid package path") {
		t.Errorf("bad pkgpath: %d %v", code, out)
	}
	code, _ = post(t, ts, "/api/audit", map[string]any{"source": "files", "files": []map[string]string{{"name": "../../etc/x.txt", "body": "x"}}})
	if code != 400 {
		t.Errorf("non-gno upload must be rejected, got %d", code)
	}
}

func TestSubmitArgsAndDevKeyGuard(t *testing.T) {
	ts := newTest(t)
	_, out := post(t, ts, "/api/audit", map[string]any{"source": "demo", "demo": "fastboard"})
	rep := out["report"]
	code, sa := post(t, ts, "/api/submit-args", map[string]any{"report": rep, "network": "local"})
	if code != 200 || sa["func"] != "Submit" || len(sa["args"].([]any)) != 7 {
		t.Fatalf("submit-args: %d %v", code, sa)
	}
	code, _ = post(t, ts, "/api/submit-dev", map[string]any{"report": rep, "network": "local"})
	if code != http.StatusForbidden {
		t.Errorf("no dev key configured: want 403, got %d", code)
	}
}

func TestSuggest(t *testing.T) {
	ts := newTest(t)
	code, out := post(t, ts, "/api/suggest", map[string]any{"source": "demo", "demo": "slowboard"})
	if code != 200 || !strings.Contains(out["bench"].(string), `"func": "AddPost"`) || len(out["funcs"].([]any)) == 0 {
		t.Fatalf("suggest: %d %v", code, out)
	}
}

// TestWebAndCLIAgree: the dApp and the CLI audit the same source into the
// same bytes for the board (findings, scores, tool), so a report published
// from either can be re-run with the other.
func TestWebAndCLIAgree(t *testing.T) {
	ts := newTest(t)
	_, out := post(t, ts, "/api/audit", map[string]any{"source": "demo", "demo": "slowboard"})
	_, sa := post(t, ts, "/api/submit-args", map[string]any{"report": out["report"], "network": "local"})
	web, _ := sa["args"].([]any)
	dir, _ := filepath.Abs(filepath.Join("..", "..", "..", "demo", "r", "slowboard"))
	r, err := audit.Run(audit.Options{Target: dir})
	if err != nil {
		t.Fatal(err)
	}
	scores, funcs, findings, _ := r.SubmitArgs()
	cli := []string{r.PkgPath, r.SourceHash, r.ToolString(), scores, funcs, findings, r.WorkloadString()}
	if len(web) != len(cli) {
		t.Fatalf("web %v\ncli %v", web, cli)
	}
	for i := range cli {
		if web[i] != cli[i] {
			t.Errorf("arg %d differs:\nweb %v\ncli %v", i, web[i], cli[i])
		}
	}
}
