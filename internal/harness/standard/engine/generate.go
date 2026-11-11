package engine

import (
	"fmt"
	"strings"

	"code.feizaonet.com/ai/harness/internal/harness/standard"
	"code.feizaonet.com/ai/harness/internal/harness/standard/dict"
)

// Generate implements the IaC naming module (06-v2 §8) and the full-family
// mode matching the runbook #17 chains. It normalises the input via the
// transforms, enum-checks every segment, assembles the name from the formula,
// and attaches the mandatory tag/label set (05 §5 labels, 06-v2 §7 tags).
//
// When req.Kind is set it generates exactly that kind (erroring on missing
// required inputs). When req.Kind is empty (req.All()) it generates every kind
// for which the required inputs are present.
func Generate(s *dict.Set, req standard.GenerateRequest) ([]standard.Generated, error) {
	normalizeReq(s, &req)

	if req.All() {
		return generateAll(s, req)
	}
	g, err := generateOne(s, req.Kind, req)
	if err != nil {
		return nil, err
	}
	return []standard.Generated{g}, nil
}

// normalizeReq canonicalises inputs through the transforms: env aliases, region
// Chinese names → ids, scope kebab-case + length cap. scope and service are
// treated as interchangeable (the resource scope is the CMDB s segment).
func normalizeReq(s *dict.Set, req *standard.GenerateRequest) {
	if req.Scope == "" {
		req.Scope = req.Service
	}
	if req.Service == "" {
		req.Service = req.Scope
	}
	if env, ok := s.Dictionary.EnvByIDOrAlias(req.Env); ok {
		req.Env = env
	}
	req.Region = applyTransforms(s, "region", req.Region, 0)
	req.Scope = applyTransforms(s, "scope", req.Scope, 20)
	req.Seq = normalizeSeq(req.Seq)
}

func generateAll(s *dict.Set, req standard.GenerateRequest) ([]standard.Generated, error) {
	var out []standard.Generated
	var errs []string
	// Order matches runbook #17: identity (namespace/cmdb/service) first,
	// then physical resources and cluster.
	for _, kind := range []standard.Kind{
		standard.KindNamespace,
		standard.KindCMDB,
		standard.KindService,
		standard.KindResource,
		standard.KindCluster,
	} {
		// Absent inputs → this kind was not requested, skip silently.
		if !hasRequired(kind, req) {
			continue
		}
		// Present but invalid inputs → the caller clearly wanted this kind, so
		// surface the reason instead of dropping it silently.
		g, err := generateOne(s, kind, req)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", kind, err))
			continue
		}
		out = append(out, g)
	}

	switch {
	case len(errs) > 0 && len(out) > 0:
		// Partial success: return the valid names alongside the failures so the
		// caller can render both and explain exactly which kinds were skipped.
		return out, fmt.Errorf("部分生成失败：%s", strings.Join(errs, "；"))
	case len(errs) > 0:
		return nil, fmt.Errorf("生成失败：%s", strings.Join(errs, "；"))
	case len(out) == 0:
		return nil, fmt.Errorf("没有足够输入可生成任何名称；至少需要 --bu/--subdomain/--service/--scope/--env/--region/--type/--seq 中的一组")
	default:
		return out, nil
	}
}

// hasRequired reports whether req has the inputs a kind needs.
func hasRequired(kind standard.Kind, req standard.GenerateRequest) bool {
	switch kind {
	case standard.KindNamespace:
		return req.BU != "" && req.Subdomain != ""
	case standard.KindCMDB:
		return req.BU != "" && req.Subdomain != "" && req.Service != ""
	case standard.KindService:
		return req.Service != ""
	case standard.KindResource:
		return req.Scope != "" && req.Env != "" && req.Type != ""
	case standard.KindCluster:
		return req.Env != "" && req.Region != "" && req.Seq != ""
	}
	return false
}

func generateOne(s *dict.Set, kind standard.Kind, req standard.GenerateRequest) (standard.Generated, error) {
	d := &s.Dictionary
	f, ok := s.Formulas.Kinds[string(kind)]
	if !ok {
		return standard.Generated{}, fmt.Errorf("未知的命名类型 %q", kind)
	}

	switch kind {
	case standard.KindNamespace:
		return generateNamespace(d, f, req)
	case standard.KindCMDB:
		return generateCMDB(d, f, req)
	case standard.KindService:
		return generateService(d, f, req)
	case standard.KindResource:
		return generateResource(d, f, req)
	case standard.KindCluster:
		return generateCluster(d, f, req)
	}
	return standard.Generated{}, fmt.Errorf("类型 %q 不支持生成", kind)
}

func generateNamespace(d *dict.Dictionary, _ dict.Formula, req standard.GenerateRequest) (standard.Generated, error) {
	if req.BU == "" || req.Subdomain == "" {
		return standard.Generated{}, fmt.Errorf("namespace 生成需要 --bu 和 --subdomain")
	}
	if d.BUByID(req.BU) == nil {
		return standard.Generated{}, fmt.Errorf("bu「%s」不在封闭集合中", req.BU)
	}
	if !d.HasSubdomain(req.BU, req.Subdomain) {
		return standard.Generated{}, fmt.Errorf("子域「%s」不属于 %s（合法子域：%s）", req.Subdomain, req.BU, strings.Join(d.SubdomainIDsFor(req.BU), ", "))
	}
	name := req.BU + "-" + req.Subdomain
	labels := map[string]string{
		"bu":         req.BU,
		"product":    productFor(d, req.BU, req.Subdomain),
		"domain":     req.Subdomain,
		"tier":       tierFor(d, req.BU),
		"managed-by": "gitops",
	}
	return standard.Generated{Kind: standard.KindNamespace, Name: name, Labels: labels}, nil
}

func generateCMDB(d *dict.Dictionary, _ dict.Formula, req standard.GenerateRequest) (standard.Generated, error) {
	if req.BU == "" || req.Subdomain == "" || req.Service == "" {
		return standard.Generated{}, fmt.Errorf("cmdb 生成需要 --bu、--subdomain 和 --service")
	}
	if d.BUByID(req.BU) == nil {
		return standard.Generated{}, fmt.Errorf("bu「%s」不在封闭集合中", req.BU)
	}
	if !d.HasSubdomain(req.BU, req.Subdomain) {
		return standard.Generated{}, fmt.Errorf("子域「%s」不属于 %s（合法子域：%s）", req.Subdomain, req.BU, strings.Join(d.SubdomainIDsFor(req.BU), ", "))
	}
	if services := d.ServicesFor(req.BU, req.Subdomain); len(services) > 0 && !contains(services, req.Service) {
		return standard.Generated{}, fmt.Errorf("服务「%s」不在 %s.%s 的服务注册表中（合法服务：%s）", req.Service, req.BU, req.Subdomain, strings.Join(services, ", "))
	}
	name := req.BU + "." + req.Subdomain + "." + req.Service
	return standard.Generated{Kind: standard.KindCMDB, Name: name}, nil
}

func generateService(d *dict.Dictionary, _ dict.Formula, req standard.GenerateRequest) (standard.Generated, error) {
	if req.Service == "" {
		return standard.Generated{}, fmt.Errorf("service 生成需要 --service")
	}
	// When the caller also provides BU+subdomain (e.g. --all), enforce the
	// service registry if that subdomain declares one.
	if req.BU != "" && req.Subdomain != "" {
		if services := d.ServicesFor(req.BU, req.Subdomain); len(services) > 0 && !contains(services, req.Service) {
			return standard.Generated{}, fmt.Errorf("服务「%s」不在 %s.%s 的服务注册表中（合法服务：%s）", req.Service, req.BU, req.Subdomain, strings.Join(services, ", "))
		}
	}
	name := req.Service
	if req.Role != "" {
		name += "-" + req.Role
	}
	return standard.Generated{Kind: standard.KindService, Name: name}, nil
}

func generateResource(d *dict.Dictionary, _ dict.Formula, req standard.GenerateRequest) (standard.Generated, error) {
	if req.Scope == "" || req.Env == "" || req.Type == "" {
		return standard.Generated{}, fmt.Errorf("resource 生成需要 --scope、--env 和 --type")
	}
	if _, ok := d.EnvByIDOrAlias(req.Env); !ok {
		return standard.Generated{}, fmt.Errorf("env「%s」不在环境字典中", req.Env)
	}
	rt := d.ResourceTypeByID(req.Type)
	if rt == nil {
		return standard.Generated{}, fmt.Errorf("type「%s」不在组件类型字典中", req.Type)
	}
	if req.Region != "" && !contains(d.RegionIDs(), req.Region) {
		return standard.Generated{}, fmt.Errorf("region「%s」不在地域字典中", req.Region)
	}

	// Multi-region when a region is given or the type is globally unique.
	multi := req.Region != "" || rt.GlobalUnique
	if rt.GlobalUnique && req.Region == "" {
		return standard.Generated{}, fmt.Errorf("type「%s」为全局唯一资源，必须提供 --region", req.Type)
	}

	var name string
	switch {
	case multi:
		name = req.Scope + "-" + req.Env + "-" + req.Region + "-" + req.Type
	case !rt.SeqExempt:
		if req.Seq == "" {
			return standard.Generated{}, fmt.Errorf("type「%s」必须提供 --seq", req.Type)
		}
		name = req.Scope + "-" + req.Env + "-" + req.Type + "-" + req.Seq
	default: // seq-exempt single instance (vpc/nat)
		name = req.Scope + "-" + req.Env + "-" + req.Type
	}
	// A seq-exempt or global-unique type may still carry an explicit seq.
	if req.Seq != "" && (rt.SeqExempt || multi) {
		name += "-" + req.Seq
	}

	tags := map[string]string{
		"owner":       "",
		"owner-team":  "",
		"bu":          req.BU,
		"product":     productFor(d, req.BU, req.Subdomain),
		"domain":      req.Subdomain,
		"env":         req.Env,
		"region":      req.Region,
		"app":         req.Scope,
		"data-class":  "",
		"managed-by":  "terraform",
		"cost-center": "",
		"git-repo":    "",
	}
	return standard.Generated{Kind: standard.KindResource, Name: name, Labels: tags}, nil
}

func generateCluster(d *dict.Dictionary, _ dict.Formula, req standard.GenerateRequest) (standard.Generated, error) {
	if req.Env == "" || req.Region == "" || req.Seq == "" {
		return standard.Generated{}, fmt.Errorf("cluster 生成需要 --env、--region 和 --seq")
	}
	if _, ok := d.EnvByIDOrAlias(req.Env); !ok {
		return standard.Generated{}, fmt.Errorf("env「%s」不在环境字典中", req.Env)
	}
	if !contains(d.RegionIDs(), req.Region) {
		return standard.Generated{}, fmt.Errorf("region「%s」不在地域字典中", req.Region)
	}
	name := "cls-" + req.Env + "-" + req.Region + "-" + req.Seq
	return standard.Generated{Kind: standard.KindCluster, Name: name}, nil
}

// productFor returns the L3 product line containing subdomain under bu (empty
// when the BU has no product line, e.g. shared).
func productFor(d *dict.Dictionary, buID, subdomain string) string {
	bu := d.BUByID(buID)
	if bu == nil {
		return ""
	}
	for _, pl := range bu.ProductLines {
		for _, sd := range pl.Subdomains {
			if sd.ID == subdomain {
				return pl.ID
			}
		}
	}
	return ""
}

// tierFor derives the namespace tier from the BU (00a §6.4): infra → platform,
// shared → shared, business BUs → business.
func tierFor(_ *dict.Dictionary, buID string) string {
	switch buID {
	case "infra":
		return "platform"
	case "shared":
		return "shared"
	default:
		return "business"
	}
}

// applyTransforms applies the matching transform to v and returns the result.
// op=map maps each From[i]→To[i]; op=kebab lowercases and collapses
// non-alphanumeric runs to a single hyphen, then truncates to limit runes.
func applyTransforms(s *dict.Set, field, v string, defaultLimit int) string {
	if v == "" {
		return v
	}
	for _, t := range s.Formulas.Transforms {
		if t.Field != field {
			continue
		}
		switch t.Op {
		case "map":
			for i, from := range t.From {
				if v == from && i < len(t.To) {
					return t.To[i]
				}
			}
		case "kebab":
			return kebab(v, t.Limit)
		}
	}
	if defaultLimit > 0 {
		return kebab(v, defaultLimit)
	}
	return v
}

// kebab lowercases s, replaces runs of non-alphanumeric characters with a
// single hyphen, trims edges, and truncates to limit runes.
func kebab(s string, limit int) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if b.Len() > 0 && !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.TrimRight(b.String(), "-")
	if limit > 0 {
		runes := []rune(out)
		if len(runes) > limit {
			out = string(runes[:limit])
		}
		out = strings.TrimRight(out, "-")
	}
	return out
}

// normalizeSeq zero-pads a bare numeric seq to the spec's two-digit form (01–99,
// three digits above 99). Non-numeric values are returned unchanged.
func normalizeSeq(seq string) string {
	if seq == "" || !isDigits(seq) {
		return seq
	}
	if len(seq) == 1 {
		return "0" + seq
	}
	return seq
}
