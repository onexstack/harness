// Package engine implements the deterministic naming & grading rules of the
// fz-new enterprise IT standards. It is the "judge": pure regex + dictionary
// enumeration, no LLM, so it is safe to run in CI and as a read-only MCP tool.
//
// The single entry point is Validate, which performs the spec's "double-layer
// validation" (00a §7): a regex checks the *format*, then each segment is
// checked against the closed dictionaries so a name that is well-formed but
// misspelled is still rejected.
package engine

import (
	"regexp"
	"strings"

	"code.feizaonet.com/ai/harness/internal/harness/standard"
	"code.feizaonet.com/ai/harness/internal/harness/standard/dict"
)

// Stable issue codes. LLMs and CI branch on these without parsing prose.
const (
	CodeFormat        = "format"          // name does not match the kind's regex
	CodeLength        = "length"          // name exceeds the hard length budget
	CodeEnumBU        = "enum.bu"         // first-level BU segment not in the closed set
	CodeEnumSubdomain = "enum.subdomain"  // subdomain segment not under the BU
	CodeEnumEnv       = "enum.env"        // env segment not in the env dictionary
	CodeEnumRegion    = "enum.region"     // region segment not in the region dictionary
	CodeEnumType      = "enum.type"       // type segment not in the resource-type dictionary
	CodeEnumRole      = "enum.role"       // role segment not in the middleware-role dictionary
	CodeEnumService   = "enum.service"    // s segment not in the subdomain's service registry
	CodeEnumSuffix    = "enum.suffix"     // ZKE env var does not end with a known suffix
	CodeSeqRequired   = "seq.required"    // seq segment is missing for a type that requires it
	CodeSeqForbidden  = "seq.forbidden"   // seq segment is present for a seq-exempt type
	CodeRegionReq     = "region.required" // globally-unique resource missing the region salt
	CodeUnknownKind   = "unknown.kind"    // kind is not supported
)

// Validate runs the double-layer validation for name against the dictionary
// set s. The returned Result.Valid is true iff no blocking Issue was found;
// non-blocking recommendations are surfaced in Suggestions instead.
func Validate(s *dict.Set, kind standard.Kind, name string) standard.Result {
	res := standard.Result{Kind: kind, Name: name, Segments: standard.Segments{}}

	if !kind.Valid() {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeUnknownKind,
			Message: "未知的命名类型",
			Fix:     "类型必须是 namespace/service/cmdb/resource/cluster/topic/zke-env 之一",
		})
		return res
	}

	formula, ok := s.Formulas.Kinds[string(kind)]
	if !ok {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeUnknownKind,
			Message: "该命名类型缺少公式配置",
			Fix:     "请在 formulas.yaml 中补充该类型的公式与正则",
		})
		return res
	}

	switch kind {
	case standard.KindNamespace:
		validateNamespace(&s.Dictionary, formula, name, &res)
	case standard.KindService:
		validateService(&s.Dictionary, formula, name, &res)
	case standard.KindCMDB:
		validateCMDB(&s.Dictionary, formula, name, &res)
	case standard.KindResource:
		validateResource(&s.Dictionary, formula, name, &res)
	case standard.KindCluster:
		validateCluster(&s.Dictionary, formula, name, &res)
	case standard.KindTopic:
		validateTopic(&s.Dictionary, formula, name, &res)
	case standard.KindZKEEnv:
		validateZKEEnv(&s.Dictionary, formula, name, &res)
	}

	res.Valid = len(res.Issues) == 0
	return res
}

// matchRegex reports whether name matches pattern; a non-compilable pattern
// reports false (the pattern authoring is validated separately by config
// validate, so this never happens with the embedded tables).
func matchRegex(pattern, name string) bool {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false
	}
	return re.MatchString(name)
}

// addLength records a blocking length issue when name exceeds max, and a
// non-blocking recommendation when it exceeds rec (but not max).
func addLength(res *standard.Result, name string, max, rec int, what string) {
	if max > 0 && len(name) > max {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeLength,
			Message: what + "长度超过上限（" + itoa(max) + " 字符）",
			Fix:     "请缩短到 ≤ " + itoa(max) + " 字符",
		})
		return
	}
	if rec > 0 && len(name) > rec {
		res.Suggestions = append(res.Suggestions, what+"长度超过推荐值（推荐 ≤ "+itoa(rec)+" 字符）")
	}
}

// itoa is a tiny int→string helper to avoid importing strconv at every site.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func validateNamespace(d *dict.Dictionary, f dict.Formula, name string, res *standard.Result) {
	if !matchRegex(f.Regex, name) {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeFormat,
			Message: "命名空间格式不符合规范",
			Fix:     "应为 {一级}-{子域} 两段，如 infra-mw；正则 " + f.Regex,
		})
		return
	}
	addLength(res, name, f.MaxLen, f.RecLen, "命名空间")

	parts := strings.SplitN(name, "-", 2)
	bu, sub := parts[0], parts[1]
	res.Segments["bu"] = bu
	res.Segments["subdomain"] = sub

	if d.BUByID(bu) == nil {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeEnumBU,
			Message: "一级 BU 段「" + bu + "」不在封闭集合中",
			Fix:     "合法一级取值：" + strings.Join(buIDs(d), ", "),
		})
		return
	}
	if !d.HasSubdomain(bu, sub) {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeEnumSubdomain,
			Message: "子域段「" + sub + "」不属于 " + bu + " 的子域集合",
			Fix:     "子域必须在对应 BU 内唯一；可用 harness standard dict -d bu 查询",
		})
	}
}

func validateService(d *dict.Dictionary, f dict.Formula, name string, res *standard.Result) {
	if !matchRegex(f.Regex, name) {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeFormat,
			Message: "服务名格式不符合规范",
			Fix:     "应为小写 kebab-case，{s} 或 {s}-{角色}；正则 " + f.Regex,
		})
		return
	}
	addLength(res, name, f.MaxLen, f.RecLen, "服务名")

	// A trailing role segment is optional; when present it must be a known role.
	idx := strings.LastIndex(name, "-")
	if idx >= 0 {
		tail := name[idx+1:]
		if contains(d.Role, tail) {
			res.Segments["s"] = name[:idx]
			res.Segments["role"] = tail
		} else {
			res.Segments["s"] = name
		}
	} else {
		res.Segments["s"] = name
	}
	// The s segment's membership in the CMDB registry is a soft check (the
	// registry is external); surface it as a non-blocking note.
	res.Suggestions = append(res.Suggestions, "服务名 s 段的 CMDB 注册表归属为软校验，未在此强制")
}

func validateCMDB(d *dict.Dictionary, f dict.Formula, name string, res *standard.Result) {
	if !matchRegex(f.Regex, name) {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeFormat,
			Message: "CMDB 编码格式不符合规范",
			Fix:     "应为 {一级}.{子域}.{微服务}，如 infra.mw.kafka；正则 " + f.Regex,
		})
		return
	}

	parts := strings.Split(name, ".")
	b, a, s := parts[0], parts[1], parts[2]
	res.Segments["b"] = b
	res.Segments["a"] = a
	res.Segments["s"] = s

	if d.BUByID(b) == nil {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeEnumBU,
			Message: "b 段「" + b + "」不在封闭集合中",
			Fix:     "合法一级取值：" + strings.Join(buIDs(d), ", "),
		})
		return
	}
	if !d.HasSubdomain(b, a) {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeEnumSubdomain,
			Message: "a 段「" + a + "」不属于 " + b + " 的子域集合",
			Fix:     "子域必须在对应 BU 内唯一；可用 harness standard dict -d bu 查询",
		})
		return
	}
	// The s segment: hard-enumerate when the subdomain declares a service
	// registry, otherwise keep it a soft-check (the CMDB registry is external).
	if services := d.ServicesFor(b, a); len(services) > 0 {
		if !contains(services, s) {
			res.Issues = append(res.Issues, standard.Issue{
				Code:    CodeEnumService,
				Message: "s 段「" + s + "」不在 " + b + "." + a + " 的服务注册表中",
				Fix:     "合法服务：" + strings.Join(services, ", "),
			})
		}
	} else {
		res.Suggestions = append(res.Suggestions, "s 段的 CMDB 注册表归属为软校验，未在此强制")
	}
}

func validateResource(d *dict.Dictionary, f dict.Formula, name string, res *standard.Result) {
	multi := matchRegex(f.RegexMulti, name)
	single := matchRegex(f.RegexSingle, name)
	if !multi && !single {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeFormat,
			Message: "资源名格式不符合规范",
			Fix:     "应为 {scope}-{env}-[{region}-]{type}-{seq}；单地域 " + f.RegexSingle + "；多地域 " + f.RegexMulti,
		})
		return
	}

	scope, env, region, typ, seq, ok := parseResource(name, multi)
	if !ok {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeFormat,
			Message: "资源名段解析失败",
			Fix:     "请检查 scope/env/region/type/seq 各段是否完整",
		})
		return
	}
	res.Segments["scope"] = scope
	res.Segments["env"] = env
	res.Segments["type"] = typ
	if region != "" {
		res.Segments["region"] = region
	}
	if seq != "" {
		res.Segments["seq"] = seq
	}

	// scope stripped-length budget (00a §6.2 / 06-v2 §5): ≤ 24 after removing
	// hyphens, to fit Azure storage account and other globally-unique names.
	if f.ScopeStripped > 0 {
		if stripped := strings.ReplaceAll(scope, "-", ""); len(stripped) > f.ScopeStripped {
			res.Issues = append(res.Issues, standard.Issue{
				Code:    CodeLength,
				Message: "scope 段去连字符后超过上限（" + itoa(f.ScopeStripped) + " 字符）",
				Fix:     "请缩短 scope，或使用短名适配器（去连字符取前 8 字符）",
			})
		}
	}

	// Double-layer enum checks.
	if _, ok := d.EnvByIDOrAlias(env); !ok {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeEnumEnv,
			Message: "env 段「" + env + "」不在环境字典中",
			Fix:     "合法环境取值：" + strings.Join(d.EnvIDs(), ", "),
		})
	}
	if region != "" && !contains(d.RegionIDs(), region) {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeEnumRegion,
			Message: "region 段「" + region + "」不在地域字典中",
			Fix:     "合法地域取值：" + strings.Join(d.RegionIDs(), ", "),
		})
	}

	rt := d.ResourceTypeByID(typ)
	if rt == nil {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeEnumType,
			Message: "type 段「" + typ + "」不在组件类型字典中",
			Fix:     "合法类型取值：" + strings.Join(d.ResourceTypeIDs(), ", "),
		})
		return
	}

	// seq rules (00a §7 exemption list): vpc/nat are seq-exempt, all others require seq.
	if rt.SeqExempt {
		if seq != "" {
			res.Issues = append(res.Issues, standard.Issue{
				Code:    CodeSeqForbidden,
				Message: "type「" + typ + "」为单实例语义（seq 豁免），不应带序号",
				Fix:     "去掉序号段，如 " + scope + "-" + env + "-" + typ,
			})
		}
	} else if seq == "" {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeSeqRequired,
			Message: "type「" + typ + "」必须带序号段",
			Fix:     "补充零填充序号（01 起），如 " + scope + "-" + env + "-" + typ + "-01",
		})
	}

	// Globally-unique resources (oss/cert/dns) must always carry a region salt.
	if rt.GlobalUnique && region == "" {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeRegionReq,
			Message: "type「" + typ + "」为全局唯一资源，必须带地域盐",
			Fix:     "走多地域公式：{scope}-{env}-{region}-{type}-{seq}，如 " + scope + "-" + env + "-sh-" + typ + "-01",
		})
	}
}

// parseResource splits a resource name whose format already matched the single
// or multi regex into its segments, from the right.
func parseResource(name string, multi bool) (scope, env, region, typ, seq string, ok bool) {
	parts := strings.Split(name, "-")
	// Rightmost optional seq (2–3 digits).
	if n := len(parts); n > 0 && isDigits(parts[n-1]) {
		seq = parts[n-1]
		parts = parts[:n-1]
	}
	if len(parts) == 0 {
		return "", "", "", "", "", false
	}
	typ = parts[len(parts)-1]
	parts = parts[:len(parts)-1]
	if multi {
		if len(parts) < 2 {
			return "", "", "", "", "", false
		}
		region = parts[len(parts)-1]
		parts = parts[:len(parts)-1]
		env = parts[len(parts)-1]
		parts = parts[:len(parts)-1]
	} else {
		if len(parts) < 1 {
			return "", "", "", "", "", false
		}
		env = parts[len(parts)-1]
		parts = parts[:len(parts)-1]
	}
	scope = strings.Join(parts, "-")
	if scope == "" {
		return "", "", "", "", "", false
	}
	return scope, env, region, typ, seq, true
}

func validateCluster(d *dict.Dictionary, f dict.Formula, name string, res *standard.Result) {
	if !matchRegex(f.Regex, name) {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeFormat,
			Message: "K8s 集群名格式不符合规范",
			Fix:     "应为 cls-{环境}-{地域}-{序号}，如 cls-prod-sh-01；正则 " + f.Regex,
		})
		return
	}
	// The regex already encodes the env/region enums; extract them for display.
	parts := strings.Split(name, "-")
	res.Segments["env"] = parts[1]
	res.Segments["region"] = parts[2]
	res.Segments["seq"] = parts[3]
}

// topicDLQSuffix is the platform's derived dead-letter suffix: every topic has a
// sibling "<topic>.dlq" (onex internal/pkg/kafka.DLQTopicFor). Kept as a literal
// because the two repositories do not share a package.
const topicDLQSuffix = ".dlq"

func validateTopic(d *dict.Dictionary, f dict.Formula, name string, res *standard.Result) {
	if !matchRegex(f.Regex, name) {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeFormat,
			Message: "Kafka topic 名格式不符合规范",
			Fix: "应为 [env].[业务线].[应用].<domain>.<event>（env/业务线/应用 整组可省，" +
				"故段数只能是 2 或 5；仅小写字母/数字/下划线，段间用 .，不许 -）；正则 " + f.Regex,
		})
		return
	}
	addLength(res, name, f.MaxLen, f.RecLen, "topic 名")

	// Strip the optional dead-letter suffix before splitting, so it does not
	// consume the event segment.
	base := strings.TrimSuffix(name, topicDLQSuffix)
	if base != name {
		res.Segments["dlq"] = "true"
	}
	parts := strings.Split(base, ".")

	// Two segments: the optional env/business-line/application group was omitted.
	if len(parts) == 2 {
		res.Segments["domain"] = parts[0]
		res.Segments["event"] = parts[1]
		return
	}

	// Five segments: the group is present. domain/event are free-form; the
	// three leading segments are double-layer enum-checked below.
	env, bl, app := parts[0], parts[1], parts[2]
	res.Segments["env"] = env
	res.Segments["business_line"] = bl
	res.Segments["application_name"] = app
	res.Segments["domain"] = parts[3]
	res.Segments["event"] = parts[4]

	// The regex already pins env to the canonical ids; re-checking against the
	// dictionary mirrors validateResource and yields the legal-value list.
	if _, ok := d.EnvByIDOrAlias(env); !ok {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeEnumEnv,
			Message: "env 段「" + env + "」不在环境字典中",
			Fix:     "合法环境取值：" + strings.Join(d.EnvIDs(), ", "),
		})
	}
	if d.BUByID(bl) == nil {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeEnumBU,
			Message: "business_line 段「" + bl + "」不在封闭集合中",
			Fix:     "合法业务线取值：" + strings.Join(buIDs(d), ", "),
		})
		return
	}
	if !d.HasSubdomain(bl, app) {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeEnumSubdomain,
			Message: "application_name 段「" + app + "」不属于 " + bl + " 的子域集合",
			Fix:     "应用标识必须是该业务线下的子域；合法取值：" + strings.Join(d.SubdomainIDsFor(bl), ", "),
		})
	}
}

func validateZKEEnv(d *dict.Dictionary, f dict.Formula, name string, res *standard.Result) {
	if !matchRegex(f.Regex, name) {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeFormat,
			Message: "ZKE 环境变量名格式不符合规范",
			Fix:     "应为 ZKE_[模块]_[实体]_[后缀]，全大写下划线；正则 " + f.Regex,
		})
		return
	}
	suffix := ""
	for _, s := range f.Suffix {
		if strings.HasSuffix(name, s) {
			suffix = s
			break
		}
	}
	if suffix == "" {
		res.Issues = append(res.Issues, standard.Issue{
			Code:    CodeEnumSuffix,
			Message: "ZKE 环境变量名缺少合法的后缀字典",
			Fix:     "合法后缀：" + strings.Join(f.Suffix, "、"),
		})
		return
	}
	res.Segments["suffix"] = suffix
	res.Segments["name"] = strings.TrimSuffix(name, suffix)
}

// ---------------------------------------------------------------------------
// small shared helpers
// ---------------------------------------------------------------------------

func buIDs(d *dict.Dictionary) []string {
	out := make([]string, 0, len(d.BU))
	for _, b := range d.BU {
		out = append(out, b.ID)
	}
	return out
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
