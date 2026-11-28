// Package ai writes the AI-assisted review of a report: a summary, a
// false-positive opinion and a short fix per finding, and optimizations
// grounded in the measured gas numbers.
//
// Ground rules: the AI never changes a score and never adds or removes a
// finding. Its output is matched back to the existing findings by index and
// everything it says is labeled "AI-generated".
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"assayer/internal/report"
	"assayer/internal/rules"
	"assayer/internal/source"
)

// Defaults; override with ASSAYER_MODEL.
const (
	AnthropicModel = "claude-opus-5-5"
	GroqModel      = "llama-3.3-70b-versatile"
	anthropicURL   = "https://api.anthropic.com/v1/messages"
	groqURL        = "https://api.groq.com/openai/v1/chat/completions"
)

// FindingReview is the AI's opinion on one finding.
type FindingReview struct {
	Index               int    `json:"index"`
	Rule                string `json:"rule"`
	Loc                 string `json:"loc"`
	LikelyFalsePositive bool   `json:"likely_false_positive"`
	Reason              string `json:"reason"`
	Fix                 string `json:"fix"`
}

// Review is the AI output (review.json).
type Review struct {
	Label         string          `json:"label"` // always "AI-generated"
	Provider      string          `json:"provider"`
	Model         string          `json:"model"`
	Summary       string          `json:"summary"`
	Findings      []FindingReview `json:"findings"`
	Optimizations []string        `json:"optimizations"`
}

// Provider picks the backend from the environment: ANTHROPIC_API_KEY first,
// then GROQ_API_KEY. It returns "" when neither is set.
func Provider() string {
	switch {
	case os.Getenv("ANTHROPIC_API_KEY") != "":
		return "anthropic"
	case os.Getenv("GROQ_API_KEY") != "":
		return "groq"
	}
	return ""
}

const system = `You review the output of Assayer, a deterministic pre-deploy analyzer for Gno.land realms (.gno files, Go syntax, Gno v1.8 semantics: crossing functions take "cur realm" and are called with cross(cur); the caller is cur.Previous().Address(); package-level slices and maps are persisted whole on every write while avl.Tree persists only changed nodes).

You get the source files, the findings (each with an index, rule, location and code line) and the measured gas per function.

Rules:
- Do not add findings and do not drop any: return exactly one entry per given finding index.
- Never comment on or change the scores.
- likely_false_positive is true only when the code clearly makes the rule's concern impossible; explain why in one or two sentences.
- fix is a short unified-diff-style snippet (lines starting with - and +) against the shown code, at most 12 lines.
- optimizations must cite the measured numbers (gas per extra item, complexity, breaking point) and name concrete changes such as avl.Tree, pager.Of or a secondary index.
- Be concise and concrete.`

// schema of the structured output.
var schema = map[string]any{
	"type":                 "object",
	"additionalProperties": false,
	"required":             []string{"summary", "findings", "optimizations"},
	"properties": map[string]any{
		"summary": map[string]any{"type": "string"},
		"findings": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"index", "likely_false_positive", "reason", "fix"},
				"properties": map[string]any{
					"index":                 map[string]any{"type": "integer"},
					"likely_false_positive": map[string]any{"type": "boolean"},
					"reason":                map[string]any{"type": "string"},
					"fix":                   map[string]any{"type": "string"},
				},
			},
		},
		"optimizations": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
	},
}

// Prompt builds the user message.
func Prompt(r *report.Report, pkg *source.Package) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Package %s\n\n", r.PkgPath)
	if pkg != nil {
		for _, f := range pkg.Sources() {
			fmt.Fprintf(&b, "## %s\n```go\n%s\n```\n\n", f.Name, numbered(f.Body))
		}
	}
	b.WriteString("# Findings\n\n")
	for i, f := range r.Findings {
		fmt.Fprintf(&b, "[%d] %s (%s, %s) at %s in %s: %s\n    code: %s\n", i, f.Rule, f.Severity,
			rules.Catalog[f.Rule].Title, f.Loc(), f.Func, f.Message, f.Code)
		if f.Verdict != "" {
			fmt.Fprintf(&b, "    measurement: %s\n", f.Verdict)
		}
	}
	if len(r.Funcs) > 0 {
		b.WriteString("\n# Measured gas\n\n")
		for _, f := range r.Funcs {
			if f.Err != "" {
				fmt.Fprintf(&b, "- %s: not measured (%s)\n", f.Name, f.Err)
				continue
			}
			fmt.Fprintf(&b, "- %s (%s): %s; points %v; storage per call %d bytes\n", f.Name, f.Kind(), f.Sentence(), f.Points, f.StorageBytes)
		}
	}
	b.WriteString("\nReturn the JSON review.")
	return b.String()
}

func numbered(body string) string {
	lines := strings.Split(body, "\n")
	for i := range lines {
		lines[i] = fmt.Sprintf("%3d  %s", i+1, lines[i])
	}
	return strings.Join(lines, "\n")
}

// Run asks the configured provider for a review.
func Run(ctx context.Context, r *report.Report, pkg *source.Package) (*Review, error) {
	prov := Provider()
	if prov == "" {
		return nil, errors.New("no ANTHROPIC_API_KEY or GROQ_API_KEY set")
	}
	model := os.Getenv("ASSAYER_MODEL")
	prompt := Prompt(r, pkg)
	var raw string
	var err error
	switch prov {
	case "anthropic":
		if model == "" {
			model = AnthropicModel
		}
		raw, err = callAnthropic(ctx, model, prompt)
	case "groq":
		if model == "" {
			model = GroqModel
		}
		raw, err = callGroq(ctx, model, prompt)
	}
	if err != nil {
		return nil, err
	}
	var out struct {
		Summary  string `json:"summary"`
		Findings []struct {
			Index               int    `json:"index"`
			LikelyFalsePositive bool   `json:"likely_false_positive"`
			Reason              string `json:"reason"`
			Fix                 string `json:"fix"`
		} `json:"findings"`
		Optimizations []string `json:"optimizations"`
	}
	if err := json.Unmarshal([]byte(extractJSON(raw)), &out); err != nil {
		return nil, fmt.Errorf("AI returned invalid JSON: %w", err)
	}
	rev := &Review{Label: "AI-generated", Provider: prov, Model: model, Summary: out.Summary, Optimizations: out.Optimizations}
	// Keep exactly one entry per existing finding: drop unknown indexes,
	// fill in missing ones from the explain card.
	byIdx := map[int]FindingReview{}
	for _, f := range out.Findings {
		if f.Index < 0 || f.Index >= len(r.Findings) {
			continue
		}
		if _, dup := byIdx[f.Index]; dup {
			continue
		}
		byIdx[f.Index] = FindingReview{Index: f.Index, LikelyFalsePositive: f.LikelyFalsePositive, Reason: f.Reason, Fix: f.Fix}
	}
	for i, f := range r.Findings {
		fr, ok := byIdx[i]
		if !ok {
			fr = FindingReview{Index: i, Reason: "(no AI comment) " + rules.Catalog[f.Rule].Fix}
		}
		fr.Rule, fr.Loc = f.Rule, f.Loc()
		rev.Findings = append(rev.Findings, fr)
	}
	return rev, nil
}

// extractJSON tolerates a fenced or chatty answer from providers without
// schema enforcement.
func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "{"); i > 0 {
		s = s[i:]
	}
	if j := strings.LastIndex(s, "}"); j >= 0 && j < len(s)-1 {
		s = s[:j+1]
	}
	return s
}

var httpClient = &http.Client{Timeout: 10 * time.Minute}

func post(ctx context.Context, url string, headers map[string]string, body any) ([]byte, error) {
	buf, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("%s: HTTP %d: %s", url, resp.StatusCode, truncate(string(raw), 400))
	}
	return raw, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// callAnthropic uses the Messages API over plain HTTP (the CLI is stdlib
// only): structured output via output_config.format, server-side refusal
// fallback enabled.
func callAnthropic(ctx context.Context, model, prompt string) (string, error) {
	body := map[string]any{
		"model":      model,
		"max_tokens": 16000,
		"system":     system,
		"messages":   []map[string]any{{"role": "user", "content": prompt}},
		"output_config": map[string]any{
			"effort": "high",
			"format": map[string]any{"type": "json_schema", "schema": schema},
		},
		"fallbacks": "default",
	}
	raw, err := post(ctx, anthropicURL, map[string]string{
		"x-api-key":         os.Getenv("ANTHROPIC_API_KEY"),
		"anthropic-version": "2026-10-21",
		"anthropic-beta":    "server-side-fallback-2026-07-01",
	}, body)
	if err != nil {
		return "", err
	}
	var resp struct {
		StopReason  string `json:"stop_reason"`
		StopDetails *struct {
			Category    string `json:"category"`
			Explanation string `json:"explanation"`
		} `json:"stop_details"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", err
	}
	switch resp.StopReason {
	case "refusal":
		msg := "the model declined the request"
		if resp.StopDetails != nil && resp.StopDetails.Explanation != "" {
			msg += ": " + resp.StopDetails.Explanation
		}
		return "", errors.New(msg)
	case "max_tokens":
		return "", errors.New("the review hit max_tokens; try a smaller package")
	}
	var text strings.Builder
	for _, c := range resp.Content {
		if c.Type == "text" {
			text.WriteString(c.Text)
		}
	}
	return text.String(), nil
}

// callGroq uses Groq's OpenAI-compatible API (free tier) in JSON mode.
func callGroq(ctx context.Context, model, prompt string) (string, error) {
	schemaJSON, _ := json.Marshal(schema)
	body := map[string]any{
		"model": model,
		"messages": []map[string]any{
			{"role": "system", "content": system + "\n\nAnswer with one JSON object matching this JSON Schema:\n" + string(schemaJSON)},
			{"role": "user", "content": prompt},
		},
		"temperature":     0.2,
		"response_format": map[string]string{"type": "json_object"},
	}
	url := groqURL
	if u := os.Getenv("ASSAYER_OPENAI_BASE_URL"); u != "" {
		url = strings.TrimSuffix(u, "/") + "/chat/completions"
	}
	raw, err := post(ctx, url, map[string]string{"Authorization": "Bearer " + os.Getenv("GROQ_API_KEY")}, body)
	if err != nil {
		return "", err
	}
	var resp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", err
	}
	if len(resp.Choices) == 0 {
		return "", errors.New("empty response")
	}
	return resp.Choices[0].Message.Content, nil
}

// Markdown renders the review, clearly labeled.
func (rv *Review) Markdown(r *report.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# AI review: `%s`\n\n", r.PkgPath)
	fmt.Fprintf(&b, "> 🤖 **AI-generated** by %s (%s). It does not change the score (%d/100) or the list of findings; verify every suggestion.\n\n",
		rv.Model, rv.Provider, r.Scores.Overall)
	b.WriteString("## Summary\n\n" + rv.Summary + "\n\n")
	if len(rv.Findings) > 0 {
		b.WriteString("## Findings\n\n")
		for _, f := range rv.Findings {
			fp := ""
			if f.LikelyFalsePositive {
				fp = " · ⚠ likely false positive"
			}
			fmt.Fprintf(&b, "### %s at `%s`%s\n\n%s\n\n", f.Rule, f.Loc, fp, f.Reason)
			if strings.TrimSpace(f.Fix) != "" {
				fmt.Fprintf(&b, "```diff\n%s\n```\n\n", strings.TrimSpace(f.Fix))
			}
		}
	}
	if len(rv.Optimizations) > 0 {
		b.WriteString("## Optimizations (from measured gas)\n\n")
		for _, o := range rv.Optimizations {
			fmt.Fprintf(&b, "- %s\n", o)
		}
	}
	return b.String()
}

// Offline is what `assayer review` prints without an API key: the explain
// card of every rule that fired.
func Offline(r *report.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Explain cards: `%s`\n\n", r.PkgPath)
	b.WriteString("> No ANTHROPIC_API_KEY or GROQ_API_KEY set: showing the deterministic explain cards instead of an AI review.\n\n")
	seen := map[string]bool{}
	for _, f := range r.Findings {
		if seen[f.Rule] {
			continue
		}
		seen[f.Rule] = true
		var locs []string
		for _, g := range r.Findings {
			if g.Rule == f.Rule {
				locs = append(locs, "`"+g.Loc()+"`")
			}
		}
		b.WriteString(rules.Catalog[f.Rule].Card())
		fmt.Fprintf(&b, "\nSeen at: %s\n\n", strings.Join(locs, ", "))
	}
	return b.String()
}
