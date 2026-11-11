package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"code.feizaonet.com/ai/harness/internal/harness/standard"
	"code.feizaonet.com/ai/harness/internal/harness/standard/dict"
)

// LLMCaller invokes the LLM with a prompt and returns its raw text output. The
// engine stays LLM-free: the caller is injected by the command layer (which
// wires it to the shared review/agent LLM path), so Validate/Generate remain
// deterministic and unit-testable.
type LLMCaller func(ctx context.Context, prompt string) (string, error)

const (
	suggestMarkerOpen  = "<harness-standard>"
	suggestMarkerClose = "</harness-standard>"
)

// SuggestResult is the structured outcome of a suggest call: the LLM-proposed
// parameters, the engine-verified generated names, and any field problems
// (each with a nearest-dictionary-match suggestion).
type SuggestResult struct {
	OK          bool                   `json:"ok" yaml:"ok"`
	Params      standard.SuggestParams `json:"params,omitempty" yaml:"params,omitempty"`
	Generated   []standard.Generated   `json:"generated,omitempty" yaml:"generated,omitempty"`
	Issues      []standard.Issue       `json:"issues,omitempty" yaml:"issues,omitempty"`
	Suggestions []string               `json:"suggestions,omitempty" yaml:"suggestions,omitempty"`
}

// Suggest turns a natural-language description into a compliant name by asking
// the LLM for structured parameters, then re-checking every field against the
// deterministic engine before generating. The LLM proposes, the engine decides:
// no field is trusted until it passes the dictionary/format checks.
func Suggest(s *dict.Set, llm LLMCaller, desc string) (*SuggestResult, error) {
	raw, err := llm(context.Background(), buildSuggestPrompt(s, desc))
	if err != nil {
		return nil, fmt.Errorf("调用 LLM 失败：%w（可改用 `harness standard generate` 直接生成）", err)
	}
	params, err := parseSuggestParams(raw)
	if err != nil {
		return nil, err
	}
	return reconcile(s, params), nil
}

// reconcile validates every proposed field and, if clean, generates the names.
func reconcile(s *dict.Set, p standard.SuggestParams) *SuggestResult {
	out := &SuggestResult{Params: p}

	issues := checkSuggestInput(s, p)
	for i := range issues {
		out.Issues = append(out.Issues, issues[i])
		out.Suggestions = append(out.Suggestions, nearestFix(s, issues[i]))
	}
	if len(issues) > 0 {
		return out
	}

	req := standard.GenerateRequest{
		Kind:      p.Kind,
		BU:        p.BU,
		Subdomain: p.Subdomain,
		Scope:     p.Scope,
		Service:   p.Service,
		Env:       p.Env,
		Region:    p.Region,
		Type:      p.Type,
		Seq:       p.Seq,
	}
	gen, err := Generate(s, req)
	if err != nil {
		out.Issues = append(out.Issues, standard.Issue{Code: "generate", Message: err.Error()})
		return out
	}
	out.Generated = gen
	out.OK = true
	return out
}

// checkSuggestInput validates each proposed field against the dictionaries.
func checkSuggestInput(s *dict.Set, p standard.SuggestParams) []standard.Issue {
	d := &s.Dictionary
	var issues []standard.Issue

	if !p.Kind.Valid() {
		issues = append(issues, standard.Issue{
			Code:    CodeUnknownKind,
			Message: "类型「" + string(p.Kind) + "」无效",
			Fix:     "类型必须是 " + strings.Join(kindStrings(), "/"),
		})
	}
	if p.BU != "" && d.BUByID(p.BU) == nil {
		issues = append(issues, standard.Issue{
			Code:    CodeEnumBU,
			Message: "bu「" + p.BU + "」不在封闭集合中",
			Fix:     "合法取值：" + strings.Join(buIDs(d), ", "),
		})
	}
	if p.Subdomain != "" && p.BU != "" && d.BUByID(p.BU) != nil && !d.HasSubdomain(p.BU, p.Subdomain) {
		issues = append(issues, standard.Issue{
			Code:    CodeEnumSubdomain,
			Message: "子域「" + p.Subdomain + "」不属于 " + p.BU,
			Fix:     "子域必须在对应 BU 内唯一",
		})
	}
	if p.Env != "" {
		if _, ok := d.EnvByIDOrAlias(p.Env); !ok {
			issues = append(issues, standard.Issue{
				Code:    CodeEnumEnv,
				Message: "env「" + p.Env + "」不在环境字典中",
				Fix:     "合法取值：" + strings.Join(d.EnvIDs(), ", "),
			})
		}
	}
	if p.Region != "" && !contains(d.RegionIDs(), p.Region) {
		issues = append(issues, standard.Issue{
			Code:    CodeEnumRegion,
			Message: "region「" + p.Region + "」不在地域字典中",
			Fix:     "合法取值：" + strings.Join(d.RegionIDs(), ", "),
		})
	}
	if p.Type != "" && d.ResourceTypeByID(p.Type) == nil {
		issues = append(issues, standard.Issue{
			Code:    CodeEnumType,
			Message: "type「" + p.Type + "」不在组件类型字典中",
			Fix:     "合法取值：" + strings.Join(d.ResourceTypeIDs(), ", "),
		})
	}
	return issues
}

// nearestFix produces a "did you mean ..." suggestion for a failed field by
// matching the offending value against the closest dictionary entry.
func nearestFix(s *dict.Set, issue standard.Issue) string {
	d := &s.Dictionary
	value := valueOf(issue)
	switch issue.Code {
	case CodeEnumBU:
		if best, ok := nearest(value, buIDs(d)); ok {
			return "建议 bu：" + best
		}
	case CodeEnumEnv:
		if best, ok := nearest(value, d.EnvIDs()); ok {
			return "建议 env：" + best
		}
	case CodeEnumRegion:
		if best, ok := nearest(value, d.RegionIDs()); ok {
			return "建议 region：" + best
		}
	case CodeEnumType:
		if best, ok := nearest(value, d.ResourceTypeIDs()); ok {
			return "建议 type：" + best
		}
	}
	return issue.Fix
}

// valueOf extracts the offending value from an issue message ("…「x」…").
func valueOf(issue standard.Issue) string {
	if i := strings.Index(issue.Message, "「"); i >= 0 {
		if j := strings.Index(issue.Message[i:], "」"); j > 0 {
			return issue.Message[i+len("「") : i+j]
		}
	}
	return ""
}

// nearest returns the closest candidate to v by Levenshtein distance, or !ok
// when v is empty or there are no candidates.
func nearest(v string, candidates []string) (string, bool) {
	if v == "" || len(candidates) == 0 {
		return "", false
	}
	best := ""
	bestDist := 1 << 30
	for _, c := range candidates {
		if c == v {
			return c, true
		}
		if d := levenshtein(v, c); d < bestDist {
			bestDist = d
			best = c
		}
	}
	return best, best != ""
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	curr := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 0
			if ra[i-1] != rb[j-1] {
				cost = 1
			}
			curr[j] = min3(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[len(rb)]
}

func min3(a, b, c int) int {
	if a < b {
		if a < c {
			return a
		}
		return c
	}
	if b < c {
		return b
	}
	return c
}

func kindStrings() []string {
	out := make([]string, 0, len(standard.AllKinds))
	for _, k := range standard.AllKinds {
		out = append(out, string(k))
	}
	return out
}

// buildSuggestPrompt asks the LLM to extract strict JSON parameters from the
// description, providing the closed dictionaries so it can pick valid values.
func buildSuggestPrompt(s *dict.Set, desc string) string {
	d := &s.Dictionary
	var b strings.Builder
	b.WriteString("## Your Task: Extract structured naming parameters\n\n")
	b.WriteString("从下面的自然语言描述中提取企业 IT 命名所需的参数，输出一个 JSON 对象，")
	b.WriteString("用以下标记包裹：\n\n")
	b.WriteString(suggestMarkerOpen + "\n")
	b.WriteString(`{
  "kind": "resource",
  "bu": "qingshu",
  "subdomain": "pay",
  "scope": "user-api",
  "service": "user-api",
  "env": "prod",
  "region": "sh",
  "type": "mysql",
  "seq": "01"
}
` + suggestMarkerClose + "\n\n")
	b.WriteString("### 字段说明\n")
	b.WriteString("- kind：namespace/service/cmdb/resource/cluster 之一（默认 resource）。\n")
	b.WriteString("- bu：一级 BU；subdomain：子域；scope/service：服务标识（两者同义）。\n")
	b.WriteString("- env：环境；region：地域；type：资源类型；seq：零填充序号（如 01）。\n")
	b.WriteString("- 未知字段留空或省略，不要臆造。\n\n")
	b.WriteString("### 封闭字典（只能从这些取值中选择）\n")
	fmt.Fprintf(&b, "- bu：%s\n", strings.Join(buIDs(d), ", "))
	fmt.Fprintf(&b, "- env：%s\n", strings.Join(d.EnvIDs(), ", "))
	fmt.Fprintf(&b, "- region：%s\n", strings.Join(d.RegionIDs(), ", "))
	fmt.Fprintf(&b, "- type：%s\n\n", strings.Join(d.ResourceTypeIDs(), ", "))
	b.WriteString("### 描述\n\n")
	b.WriteString(desc + "\n\n")
	b.WriteString("只输出标记包裹的 JSON，不要输出其它内容。\n")
	return b.String()
}

// parseSuggestParams extracts and parses the wrapped JSON from the LLM output.
func parseSuggestParams(text string) (standard.SuggestParams, error) {
	start := strings.Index(text, suggestMarkerOpen)
	end := strings.Index(text, suggestMarkerClose)
	if start < 0 || end < 0 || end <= start {
		return standard.SuggestParams{}, fmt.Errorf("LLM 输出缺少参数标记；请重试或改用 `harness standard generate`")
	}
	jsonText := strings.TrimSpace(text[start+len(suggestMarkerOpen) : end])
	var p standard.SuggestParams
	if err := json.Unmarshal([]byte(jsonText), &p); err != nil {
		return standard.SuggestParams{}, fmt.Errorf("解析 LLM 参数 JSON 失败：%w", err)
	}
	return p, nil
}
