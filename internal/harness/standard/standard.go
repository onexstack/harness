// Package standard defines the shared domain types for the enterprise IT
// naming & grading standards tooling (the "harness standard" command group).
//
// It holds only plain data types with no behaviour: the deterministic
// validation/generation engine lives in engine, and the embedded dictionaries
// and formulas (the single source of truth extracted from the fz-new 00a spec)
// live in dict. Keeping this package dependency-free makes the engine easy to
// unit test and keeps the MCP tool output contract stable.
package standard

// Kind identifies the category of a name being validated or generated.
type Kind string

const (
	// KindNamespace is a Kubernetes namespace name ({bu}-{subdomain}).
	KindNamespace Kind = "namespace"
	// KindService is a K8s Service/Deployment name ({s} or {s}-{role}).
	KindService Kind = "service"
	// KindCMDB is a CMDB identity code b.a.s ({bu}.{subdomain}.{service}).
	KindCMDB Kind = "cmdb"
	// KindResource is an IaaS/PaaS resource name ({scope}-{env}-[{region}-]{type}-{seq}).
	KindResource Kind = "resource"
	// KindCluster is a K8s cluster name (cls-{env}-{region}-{seq}).
	KindCluster Kind = "cluster"
	// KindTopic is a Kafka topic name
	// ([env].[business_line].[application_name].<domain>.<event>). The env/
	// business_line/application_name prefix is a single optional group: it is
	// omitted whole when the broker instance already separates environments,
	// so a name is either 2 segments (domain.event) or 5.
	KindTopic Kind = "topic"
	// KindZKEEnv is a ZKE platform environment variable name (ZKE_...).
	KindZKEEnv Kind = "zke-env"
)

// AllKinds is the ordered list of every supported kind, used for help text and
// shell completion.
var AllKinds = []Kind{
	KindNamespace,
	KindService,
	KindCMDB,
	KindResource,
	KindCluster,
	KindTopic,
	KindZKEEnv,
}

// Valid reports whether k is a supported Kind.
func (k Kind) Valid() bool {
	for _, v := range AllKinds {
		if v == k {
			return true
		}
	}
	return false
}

// Issue describes a single validation problem in a name. Code is a stable,
// machine-readable enum so LLMs and CI can branch on it without parsing prose;
// Message is a human-readable Chinese explanation that reuses the spec's own
// terminology; Fix is an optional, actionable suggestion.
type Issue struct {
	Code    string `json:"code" yaml:"code"`
	Message string `json:"message" yaml:"message"`
	Fix     string `json:"fix,omitempty" yaml:"fix,omitempty"`
}

// Segments holds the parsed name components. It is populated best-effort: an
// invalid name may have an empty or partial Segments map. Keys depend on the
// kind (bu, subdomain, service, scope, env, region, type, seq, role, module,
// entity, suffix).
type Segments map[string]string

// Result is the structured outcome of a validate/generate/suggest operation.
// It is the single output contract rendered as table/json/yaml and returned by
// the MCP tools.
type Result struct {
	// Kind is the category of the name.
	Kind Kind `json:"kind" yaml:"kind"`
	// Name is the name under test, or the generated name.
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
	// Valid is true when the name satisfies every applicable rule.
	Valid bool `json:"valid" yaml:"valid"`
	// Issues lists every violation found (empty when Valid).
	Issues []Issue `json:"issues,omitempty" yaml:"issues,omitempty"`
	// Segments holds parsed components (best-effort).
	Segments Segments `json:"segments,omitempty" yaml:"segments,omitempty"`
	// Suggestions holds candidate corrections or nearest dictionary matches.
	Suggestions []string `json:"suggestions,omitempty" yaml:"suggestions,omitempty"`
	// Labels is the mandatory label set for a generated resource.
	Labels map[string]string `json:"labels,omitempty" yaml:"labels,omitempty"`
}

// Generated is a single generated name plus its mandatory label set.
type Generated struct {
	Kind   Kind              `json:"kind" yaml:"kind"`
	Name   string            `json:"name" yaml:"name"`
	Labels map[string]string `json:"labels,omitempty" yaml:"labels,omitempty"`
}

// GenerateRequest is the input to the naming generator (the IaC naming module
// described in 06-v2 §8). Zero-value fields are treated as "not provided".
type GenerateRequest struct {
	// Kind is the single target kind; empty means generate all applicable
	// kinds (the "全家族" (full-family) mode matching the runbook #17 chains).
	Kind Kind
	// BU is the first-level business unit (for namespace/cmdb/service).
	BU string
	// Subdomain is the subdomain (for namespace/cmdb).
	Subdomain string
	// Scope is the service scope (CMDB s segment) for resource names.
	Scope string
	// Service is the microservice name s (for cmdb/service).
	Service string
	// Env is the environment id (dev/test/stg/prod).
	Env string
	// Region is the region id (sh/bj/gz/sz/hk/sg).
	Region string
	// Type is the resource type (for resource names).
	Type string
	// Seq is the zero-padded instance sequence (01/02/...).
	Seq string
	// Role is the middleware role (for service names; optional).
	Role string
	// Provider reserves vendor-specific tag trimming (unused in v1).
	Provider string
}

// SuggestParams is the strict JSON shape the suggest AI helper is asked to
// produce from a natural-language description. Every field is later re-checked
// against the deterministic engine before it is trusted.
type SuggestParams struct {
	Kind      Kind   `json:"kind"`
	BU        string `json:"bu,omitempty"`
	Subdomain string `json:"subdomain,omitempty"`
	Scope     string `json:"scope,omitempty"`
	Service   string `json:"service,omitempty"`
	Env       string `json:"env,omitempty"`
	Region    string `json:"region,omitempty"`
	Type      string `json:"type,omitempty"`
	Seq       string `json:"seq,omitempty"`
}

// All reports whether the request asks for the whole family of names.
func (r GenerateRequest) All() bool { return !r.Kind.Valid() }
