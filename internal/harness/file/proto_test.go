package file

import (
	"strings"
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/spec"
)

func TestAddCustomRPCs(t *testing.T) {
	src := `syntax = "proto3";

package apiserver.v1;

service Apiserver {
    rpc CreatePet(CreatePetRequest) returns (CreatePetResponse);
}
`
	ops := []*spec.SpecOperation{{Name: "AdoptPet", Method: "POST", Path: "/v1/pets/{petId}/adopt", HasBody: false}}
	got, changed, err := addCustomRPCs(src, "Apiserver", ops, false)
	if err != nil {
		t.Fatalf("addCustomRPCs() error = %v", err)
	}
	if !changed {
		t.Fatal("addCustomRPCs() changed = false, want true")
	}
	want := "rpc AdoptPet(AdoptPetRequest) returns (AdoptPetResponse);"
	if !contains(got, want) {
		t.Errorf("output missing %q\n---output---\n%s", want, got)
	}
	// Existing RPC must be preserved.
	if !contains(got, "rpc CreatePet(CreatePetRequest) returns (CreatePetResponse);") {
		t.Errorf("existing CreatePet RPC lost\n---output---\n%s", got)
	}
}

func TestAddCustomRPCsGateway(t *testing.T) {
	src := `syntax = "proto3";

package apiserver.v1;

service Apiserver {
    rpc CreatePet(CreatePetRequest) returns (CreatePetResponse);
}
`
	ops := []*spec.SpecOperation{{Name: "AdoptPet", Method: "POST", Path: "/v1/pets/{petId}/adopt", HasBody: true}}
	got, changed, err := addCustomRPCs(src, "Apiserver", ops, true)
	if err != nil {
		t.Fatalf("addCustomRPCs() error = %v", err)
	}
	if !changed {
		t.Fatal("addCustomRPCs() changed = false, want true")
	}
	for _, want := range []string{
		"rpc AdoptPet(AdoptPetRequest) returns (AdoptPetResponse) {",
		"option (google.api.http) = {",
		`post: "/v1/pets/{petId}/adopt"`,
		`body: "*"`,
	} {
		if !contains(got, want) {
			t.Errorf("output missing %q\n---output---\n%s", want, got)
		}
	}
}

func TestAddCustomRPCsIdempotent(t *testing.T) {
	src := `syntax = "proto3";

package apiserver.v1;

service Apiserver {
    rpc AdoptPet(AdoptPetRequest) returns (AdoptPetResponse);
}
`
	ops := []*spec.SpecOperation{{Name: "AdoptPet", Method: "POST", Path: "/v1/pets/{petId}/adopt"}}
	_, changed, err := addCustomRPCs(src, "Apiserver", ops, false)
	if err != nil {
		t.Fatalf("addCustomRPCs() error = %v", err)
	}
	if changed {
		t.Error("addCustomRPCs() changed = true, want false for already-present RPC")
	}
}

func TestAddCustomRPCsMissingService(t *testing.T) {
	ops := []*spec.SpecOperation{{Name: "AdoptPet", Method: "POST", Path: "/v1/pets/{petId}/adopt"}}
	_, _, err := addCustomRPCs("syntax = \"proto3\";\n", "Apiserver", ops, false)
	if err == nil {
		t.Error("addCustomRPCs() error = nil, want service-not-found error")
	}
}

// TestAddRPCsToAPIServerInvariantPlural guards against regression of the
// "media" case: flect treats "media" as its own plural, so a naive
// Delete+plural would emit two identical DeleteMedia RPCs.
func TestAddRPCsToAPIServerInvariantPlural(t *testing.T) {
	src := `syntax = "proto3";

package apiserver.v1;

service Apiserver {
}
`
	got, changed, err := addRPCsToAPIServer(src, "Media", "Apiserver")
	if err != nil {
		t.Fatalf("addRPCsToAPIServer() error = %v", err)
	}
	if !changed {
		t.Fatal("addRPCsToAPIServer() changed = false, want true")
	}

	for _, want := range []string{
		"rpc DeleteMedia(DeleteMediaRequest) returns (DeleteMediaResponse);",
		"rpc DeleteMediaCollection(DeleteMediaCollectionRequest) returns (DeleteMediaCollectionResponse);",
	} {
		if !contains(got, want) {
			t.Errorf("output missing %q\n---output---\n%s", want, got)
		}
	}
	if n := strings.Count(got, "rpc DeleteMedia("); n != 1 {
		t.Errorf("singular DeleteMedia RPC appears %d times, want 1\n---output---\n%s", n, got)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
