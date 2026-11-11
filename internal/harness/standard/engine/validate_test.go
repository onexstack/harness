package engine

import (
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/standard"
	"code.feizaonet.com/ai/harness/internal/harness/standard/dict"
)

func testSet(t *testing.T) *dict.Set {
	t.Helper()
	s, err := dict.Load()
	if err != nil {
		t.Fatalf("load dict: %v", err)
	}
	return s
}

func TestValidateNamespace(t *testing.T) {
	s := testSet(t)

	cases := []struct {
		name     string
		want     bool
		wantCode string
	}{
		{"infra-mw", true, ""},
		{"qingshu-chat", true, ""},
		{"edu-student", true, ""},
		{"shared-iam", true, ""},
		{"corp-hr", true, ""},
		{"Infra-MW", false, CodeFormat},             // uppercase
		{"infra_nope", false, CodeFormat},           // underscore
		{"infra-unknown", false, CodeEnumSubdomain}, // unknown subdomain
		{"unknown-mw", false, CodeEnumBU},           // unknown BU
	}

	for _, c := range cases {
		r := Validate(s, standard.KindNamespace, c.name)
		if r.Valid != c.want {
			t.Errorf("namespace %q: valid = %v, want %v (issues=%v)", c.name, r.Valid, c.want, r.Issues)
		}
		if c.wantCode != "" {
			if len(r.Issues) == 0 || r.Issues[0].Code != c.wantCode {
				t.Errorf("namespace %q: expected code %q, got %v", c.name, c.wantCode, r.Issues)
			}
		}
	}
}

func TestValidateCMDB(t *testing.T) {
	s := testSet(t)

	valid := []string{"infra.mw.kafka", "qingshu.chat.user-api", "shared.pay.gateway"}
	for _, n := range valid {
		if r := Validate(s, standard.KindCMDB, n); !r.Valid {
			t.Errorf("cmdb %q: expected valid, got %v", n, r.Issues)
		}
	}

	invalid := []struct {
		name, code string
	}{
		{"infra.nope.kafka", CodeEnumSubdomain},
		{"nope.mw.kafka", CodeEnumBU},
		{"infra.mw", CodeFormat},
	}
	for _, c := range invalid {
		r := Validate(s, standard.KindCMDB, c.name)
		if r.Valid || len(r.Issues) == 0 || r.Issues[0].Code != c.code {
			t.Errorf("cmdb %q: expected code %q, got valid=%v issues=%v", c.name, c.code, r.Valid, r.Issues)
		}
	}
}

func TestValidateResource(t *testing.T) {
	s := testSet(t)

	valid := []string{
		"user-api-prod-mysql-01",
		"pay-prod-sh-oss-01", // global-unique with region
		"infra-prod-vpc",     // seq-exempt
		"gateway-prod-eip-01",
		"user-api-prod-sh-mysql-02", // multi-region
	}
	for _, n := range valid {
		if r := Validate(s, standard.KindResource, n); !r.Valid {
			t.Errorf("resource %q: expected valid, got %v", n, r.Issues)
		}
	}

	invalid := []struct {
		name, code string
	}{
		{"user-api-prod-mysql", CodeSeqRequired},    // missing seq
		{"infra-prod-vpc-01", CodeSeqForbidden},     // seq on exempt type
		{"pay-prod-oss-01", CodeRegionReq},          // global-unique missing region
		{"user-api-prod-database-01", CodeEnumType}, // unknown type
		{"user-api-pre-mysql-01", CodeFormat},       // "pre" is an alias, not a legal env in the name
		{"user-api-prod-sh-foo-01", CodeEnumType},
	}
	for _, c := range invalid {
		r := Validate(s, standard.KindResource, c.name)
		if r.Valid {
			t.Errorf("resource %q: expected invalid, got valid", c.name)
			continue
		}
		if !hasCode(r.Issues, c.code) {
			t.Errorf("resource %q: expected code %q in %v", c.name, c.code, r.Issues)
		}
	}
}

func TestValidateClusterAndZKE(t *testing.T) {
	s := testSet(t)

	if r := Validate(s, standard.KindCluster, "cls-prod-sh-01"); !r.Valid {
		t.Errorf("cluster: expected valid, got %v", r.Issues)
	}
	if r := Validate(s, standard.KindCluster, "cls-prod-unknown-01"); r.Valid {
		t.Errorf("cluster unknown region: expected invalid")
	}

	if r := Validate(s, standard.KindZKEEnv, "ZKE_DB_HOST"); !r.Valid {
		t.Errorf("zke-env: expected valid, got %v", r.Issues)
	}
	if r := Validate(s, standard.KindZKEEnv, "ZKE_DB_TIMEOUT_SEC"); !r.Valid {
		t.Errorf("zke-env: expected valid, got %v", r.Issues)
	}
	if r := Validate(s, standard.KindZKEEnv, "ZKE_DB_UNKNOWN"); r.Valid {
		t.Errorf("zke-env unknown suffix: expected invalid")
	}
}

func TestValidateCMDBServiceRegistry(t *testing.T) {
	s := testSet(t)

	// edu.onex declares a service registry (ox-jobserver, ox-webserver).
	if r := Validate(s, standard.KindCMDB, "edu.onex.ox-jobserver"); !r.Valid {
		t.Errorf("cmdb edu.onex.ox-jobserver: expected valid, got %v", r.Issues)
	}
	if r := Validate(s, standard.KindCMDB, "edu.onex.ox-webserver"); !r.Valid {
		t.Errorf("cmdb edu.onex.ox-webserver: expected valid, got %v", r.Issues)
	}
	// An unregistered service is rejected with a hard enum.service issue.
	r := Validate(s, standard.KindCMDB, "edu.onex.ox-unknown")
	if r.Valid {
		t.Errorf("cmdb edu.onex.ox-unknown: expected invalid")
	}
	if !hasCode(r.Issues, CodeEnumService) {
		t.Errorf("cmdb edu.onex.ox-unknown: expected enum.service, got %v", r.Issues)
	}

	// A subdomain without a declared registry (infra.mw) stays a soft check.
	if r := Validate(s, standard.KindCMDB, "infra.mw.anything"); !r.Valid {
		t.Errorf("cmdb infra.mw.anything: expected valid (soft check), got %v", r.Issues)
	}
}

func TestValidateTopic(t *testing.T) {
	s := testSet(t)

	// The env/business_line/application_name group is optional as a whole, so a
	// legal name is either 2 segments or 5 — plus an optional ".dlq" suffix.
	valid := []string{
		"market.order_paid",                  // group omitted
		"community.comment_reply_requested",  // group omitted
		"test.edu.onex.market.order_paid",    // full group
		"test.edu.onex.notify.requested",     // full group
		"stg.edu.onex.market.order_paid.dlq", // derived dead-letter topic
		"prod.edu.onex.iam.user_created.dlq", // derived dead-letter topic
	}
	for _, n := range valid {
		if r := Validate(s, standard.KindTopic, n); !r.Valid {
			t.Errorf("topic %q: expected valid, got %v", n, r.Issues)
		}
	}

	invalid := []struct {
		name, code string
	}{
		{"test.edu.onex.market", CodeFormat},           // 3 segments: group is all-or-nothing
		{"test.edu.onex.a.b.c", CodeFormat},            // 6 segments
		{"edu_onex_notify", CodeFormat},                // legacy flat name: 1 segment, no dot
		{"test-unknown.edu.onex.a.b", CodeFormat},      // hyphen is not legal in a topic segment
		{"pre.edu.onex.market.order_paid", CodeFormat}, // "pre" is an alias, not a legal env in the name
		{"test.unknowbu.onex.a.b", CodeEnumBU},         // unknown business line
		{"test.edu.nosuchapp.a.b", CodeEnumSubdomain},  // application not under the business line
	}
	for _, c := range invalid {
		r := Validate(s, standard.KindTopic, c.name)
		if r.Valid {
			t.Errorf("topic %q: expected invalid, got valid", c.name)
			continue
		}
		if !hasCode(r.Issues, c.code) {
			t.Errorf("topic %q: expected code %q in %v", c.name, c.code, r.Issues)
		}
	}
}

func TestValidateUnknownKind(t *testing.T) {
	s := testSet(t)
	r := Validate(s, standard.Kind("bogus"), "x")
	if r.Valid {
		t.Errorf("unknown kind: expected invalid")
	}
	if len(r.Issues) == 0 || r.Issues[0].Code != CodeUnknownKind {
		t.Errorf("unknown kind: expected CodeUnknownKind, got %v", r.Issues)
	}
}

func hasCode(issues []standard.Issue, code string) bool {
	for _, is := range issues {
		if is.Code == code {
			return true
		}
	}
	return false
}
