package engine

import (
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/standard"
)

func TestGenerateResource(t *testing.T) {
	s := testSet(t)

	cases := []struct {
		req  standard.GenerateRequest
		want string
	}{
		{
			req:  standard.GenerateRequest{Kind: standard.KindResource, Scope: "user-api", Env: "prod", Region: "sh", Type: "mysql", Seq: "1"},
			want: "user-api-prod-sh-mysql-01", // seq normalized to 01
		},
		{
			req:  standard.GenerateRequest{Kind: standard.KindResource, Scope: "pay", Env: "prod", Region: "sh", Type: "oss", Seq: "01"},
			want: "pay-prod-sh-oss-01", // global-unique → multi-region
		},
		{
			req:  standard.GenerateRequest{Kind: standard.KindResource, Scope: "infra", Env: "prod", Type: "vpc"},
			want: "infra-prod-vpc", // seq-exempt
		},
		{
			req:  standard.GenerateRequest{Kind: standard.KindResource, Scope: "gateway", Env: "prod", Type: "eip", Seq: "01"},
			want: "gateway-prod-eip-01", // single region, no region given
		},
	}

	for _, c := range cases {
		got, err := Generate(s, c.req)
		if err != nil {
			t.Errorf("generate %+v: %v", c.req, err)
			continue
		}
		if len(got) != 1 || got[0].Name != c.want {
			t.Errorf("generate %+v: got %v, want name %q", c.req, got, c.want)
		}
		if got[0].Labels["app"] != c.req.Scope {
			t.Errorf("generate %+v: label app = %q, want %q", c.req, got[0].Labels["app"], c.req.Scope)
		}
	}
}

func TestGenerateCMDBServiceRegistry(t *testing.T) {
	s := testSet(t)

	// edu.onex declares ox-jobserver / ox-webserver.
	if _, err := Generate(s, standard.GenerateRequest{Kind: standard.KindCMDB, BU: "edu", Subdomain: "onex", Service: "ox-jobserver"}); err != nil {
		t.Errorf("cmdb edu.onex.ox-jobserver: expected success, got %v", err)
	}
	if _, err := Generate(s, standard.GenerateRequest{Kind: standard.KindCMDB, BU: "edu", Subdomain: "onex", Service: "ox-unknown"}); err == nil {
		t.Errorf("cmdb edu.onex.ox-unknown: expected error (unregistered service)")
	}
	// infra.mw has no registry → any service is accepted (soft check).
	if _, err := Generate(s, standard.GenerateRequest{Kind: standard.KindCMDB, BU: "infra", Subdomain: "mw", Service: "anything"}); err != nil {
		t.Errorf("cmdb infra.mw.anything: expected success, got %v", err)
	}
}

func TestGenerateNamespaceAndCMDB(t *testing.T) {
	s := testSet(t)

	g, err := Generate(s, standard.GenerateRequest{Kind: standard.KindNamespace, BU: "infra", Subdomain: "mw"})
	if err != nil || len(g) != 1 || g[0].Name != "infra-mw" {
		t.Fatalf("namespace: got %v err %v", g, err)
	}
	if g[0].Labels["managed-by"] != "gitops" {
		t.Errorf("namespace label managed-by = %q, want gitops", g[0].Labels["managed-by"])
	}

	g, err = Generate(s, standard.GenerateRequest{Kind: standard.KindCMDB, BU: "infra", Subdomain: "mw", Service: "kafka"})
	if err != nil || len(g) != 1 || g[0].Name != "infra.mw.kafka" {
		t.Fatalf("cmdb: got %v err %v", g, err)
	}
}

func TestGenerateAll(t *testing.T) {
	s := testSet(t)

	req := standard.GenerateRequest{
		BU:        "infra",
		Subdomain: "mw",
		Service:   "kafka",
		Env:       "stg",
		Region:    "sh",
	}
	got, err := Generate(s, req)
	if err != nil {
		t.Fatalf("generate --all: %v", err)
	}

	names := map[string]string{}
	for _, g := range got {
		names[string(g.Kind)] = g.Name
	}
	if names["namespace"] != "infra-mw" {
		t.Errorf("all namespace = %q", names["namespace"])
	}
	if names["cmdb"] != "infra.mw.kafka" {
		t.Errorf("all cmdb = %q", names["cmdb"])
	}
	if names["service"] != "kafka" {
		t.Errorf("all service = %q", names["service"])
	}
}

func TestGenerateErrors(t *testing.T) {
	s := testSet(t)

	if _, err := Generate(s, standard.GenerateRequest{Kind: standard.KindNamespace}); err == nil {
		t.Errorf("namespace without bu/subdomain: expected error")
	}
	if _, err := Generate(s, standard.GenerateRequest{Kind: standard.KindResource, Scope: "x", Env: "prod", Type: "mysql"}); err == nil {
		t.Errorf("resource without seq: expected error")
	}
	if _, err := Generate(s, standard.GenerateRequest{Kind: standard.KindResource, Scope: "x", Env: "prod", Type: "oss"}); err == nil {
		t.Errorf("global-unique oss without region: expected error")
	}
	// A global-unique type with a region is fine.
	if _, err := Generate(s, standard.GenerateRequest{Kind: standard.KindResource, Scope: "x", Env: "prod", Region: "sh", Type: "oss"}); err != nil {
		t.Errorf("oss with region: expected success, got %v", err)
	}
}

func TestNormalizeSeq(t *testing.T) {
	cases := map[string]string{"1": "01", "01": "01", "99": "99", "100": "100", "": "", "x": "x"}
	for in, want := range cases {
		if got := normalizeSeq(in); got != want {
			t.Errorf("normalizeSeq(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKebab(t *testing.T) {
	cases := map[string]string{
		"User API":               "user-api",
		"USER_API":               "user-api",
		"user  api":              "user-api",
		"user--api":              "user-api",
		"用户 api":                 "api", // non-ASCII stripped
		"a-very-long-scope-name": "a-very-long-scope-name",
	}
	for in, want := range cases {
		got := kebab(in, 0)
		if got != want {
			t.Errorf("kebab(%q) = %q, want %q", in, got, want)
		}
	}
	if got := kebab("abcdefghijklmnopqrstuvwxyz", 20); len(got) > 20 {
		t.Errorf("kebab limit: got %q (len %d), want ≤ 20", got, len(got))
	}
}
