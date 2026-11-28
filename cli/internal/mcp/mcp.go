// Package mcp serves Assayer to coding agents (Claude Code, Cursor, …) as a
// Model Context Protocol server over stdio: newline-delimited JSON-RPC 2.0.
package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"assayer/internal/audit"
	"assayer/internal/gas"
	"assayer/internal/report"
	"assayer/internal/rules"
)

const protocolVersion = "2025-06-18"

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Tool is one MCP tool.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func obj(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

// Tools lists what the server offers.
var Tools = []Tool{
	{
		Name: "audit_dir",
		Description: "Audit a local Gno package directory before deploy: deterministic logic-bug, state-layout, cost and quality rules " +
			"with file:line, plus measured gas per function when a bench config is given. Returns the markdown report and the scores.",
		InputSchema: obj(map[string]any{
			"dir":    str("Path to the package directory (the one with gnomod.toml)."),
			"config": str("Optional bench config JSON for gas measurement (see demo/bench/slowboard.json)."),
			"gas":    str("Gas mode when config is set: offline (default, needs the gno binary) or chain."),
		}, "dir"),
	},
	{
		Name:        "audit_realm",
		Description: "Fetch a deployed package by path (e.g. gno.land/r/demo/boards) from a gno.land RPC (default Onyx testnet) and run the static audit.",
		InputSchema: obj(map[string]any{
			"pkgpath": str("Package path, gno.land/r/... or gno.land/p/..."),
			"remote":  str("Optional RPC endpoint; default https://rpc.onyx.testnets.gno.land:443"),
		}, "pkgpath"),
	},
	{
		Name:        "estimate_gas",
		Description: "Measure how gas and storage of each realm function grow with state size, fit O(1)…O(n²) and forecast when a call stops fitting in the gas limit.",
		InputSchema: obj(map[string]any{
			"config": str("Bench config JSON path."),
			"dir":    str("Optional package dir; defaults to the config's dir."),
			"mode":   str("offline (default) or chain."),
		}, "config"),
	},
	{
		Name:        "explain_rule",
		Description: "Explain an Assayer rule (e.g. AS-S03): risk, attacker's view, what to check, and the fix. Omit rule to list all rules.",
		InputSchema: obj(map[string]any{"rule": str("Rule id such as AS-S01 or S01.")}),
	},
}

// Serve runs the server until in is closed.
func Serve(in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	var mu sync.Mutex
	enc := json.NewEncoder(out)
	send := func(r response) {
		mu.Lock()
		defer mu.Unlock()
		_ = enc.Encode(r)
	}
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			send(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
			continue
		}
		if len(req.ID) == 0 {
			continue // notification (e.g. notifications/initialized)
		}
		result, rerr := handle(req)
		send(response{JSONRPC: "2.0", ID: req.ID, Result: result, Error: rerr})
	}
	return sc.Err()
}

func handle(req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		v := protocolVersion
		if p.ProtocolVersion != "" {
			v = p.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "assayer", "version": report.Version},
			"instructions":    "Run audit_dir on a Gno realm before deploying it; explain_rule gives the fix for any finding.",
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": Tools}, nil
	case "tools/call":
		var p struct {
			Name      string            `json:"name"`
			Arguments map[string]string `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{-32602, "invalid params: " + err.Error()}
		}
		text, isErr := Call(p.Name, p.Arguments)
		return map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
			"isError": isErr,
		}, nil
	}
	return nil, &rpcError{-32601, "method not found: " + req.Method}
}

// Call runs one tool and returns its text and whether it failed.
func Call(name string, args map[string]string) (string, bool) {
	switch name {
	case "audit_dir", "audit_realm":
		target, remote := args["dir"], ""
		if name == "audit_realm" {
			target, remote = args["pkgpath"], args["remote"]
		}
		r, err := audit.Run(audit.Options{Target: target, Remote: remote, Config: args["config"], GasMode: args["gas"]})
		if err != nil {
			return "audit failed: " + err.Error(), true
		}
		return r.Markdown() + "\n\n<!-- scores: " + mustJSON(r.Scores) + " -->", false
	case "estimate_gas":
		var pkgDir string
		if d := args["dir"]; d != "" {
			pkgDir = d
		} else {
			cfg, err := gas.Load(args["config"])
			if err != nil {
				return err.Error(), true
			}
			pkgDir = cfg.SourceDir()
		}
		o := audit.Options{Config: args["config"], GasMode: args["mode"]}
		pkg, err := audit.Load(pkgDir, "")
		if err != nil && o.GasMode != "chain" {
			return "estimate_gas: " + err.Error(), true
		}
		results, info, err := audit.Measure(o, pkg)
		if err != nil {
			return "estimate_gas: " + err.Error(), true
		}
		rep := &report.Report{Funcs: results, Gas: info}
		if pkg != nil {
			rep.PkgPath = pkg.PkgPath
		}
		var b strings.Builder
		for _, f := range results {
			fmt.Fprintf(&b, "- %s\n", f.Sentence())
		}
		return b.String() + "\n" + rep.Markdown(), false
	case "explain_rule":
		id := args["rule"]
		if id == "" {
			var b strings.Builder
			for _, id := range rules.IDs() {
				r := rules.Catalog[id]
				fmt.Fprintf(&b, "- %s (%s, %s): %s\n", r.ID, r.Category, r.Severity, r.Title)
			}
			return b.String(), false
		}
		r, ok := rules.Lookup(id)
		if !ok {
			return "unknown rule " + id, true
		}
		return r.Card(), false
	}
	return "unknown tool " + name, true
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
