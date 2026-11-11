package types

import (
	"testing"

	"code.feizaonet.com/ai/harness/internal/harness/known"
)

func TestWebServerSDKTypeDefaults(t *testing.T) {
	proj := &Project{
		M: &ProjectGen{
			ModuleName:  "github.com/acme/test",
			APIVersion:  "v1",
			APIAlias:    "v1",
			ProjectName: "test",
		},
	}

	tests := []struct {
		framework string
		want      string
	}{
		{known.WebFrameworkGRPC, known.SDKTypeGRPC},
		{known.WebFrameworkKratos, known.SDKTypeGRPC},
		{known.WebFrameworkGRPCGateway, known.SDKTypeBoth},
		{known.WebFrameworkGin, known.SDKTypeREST},
	}
	for _, tc := range tests {
		ws := (&WebServer{BinaryName: "mb-apiserver", WebFramework: tc.framework}).Complete(proj)
		if ws.SDKType != tc.want {
			t.Errorf("Complete() sdkType for %q = %q, want %q", tc.framework, ws.SDKType, tc.want)
		}
	}
}

func TestWebServerSDKHelpers(t *testing.T) {
	grpc := &WebServer{SDKType: known.SDKTypeGRPC, ServerGen: ServerGen{Name: "apiserver"}}
	rest := &WebServer{SDKType: known.SDKTypeREST, ServerGen: ServerGen{Name: "apiserver"}}
	both := &WebServer{SDKType: known.SDKTypeBoth, ServerGen: ServerGen{Name: "apiserver"}}

	if !grpc.HasGRPCSDK() || grpc.HasRESTSDK() {
		t.Error("grpc sdk type flags wrong")
	}
	if rest.HasGRPCSDK() || !rest.HasRESTSDK() {
		t.Error("rest sdk type flags wrong")
	}
	if !both.HasGRPCSDK() || !both.HasRESTSDK() {
		t.Error("both sdk type flags wrong")
	}
	if got := both.SDKClientsetName(); got != "apiserverclient" {
		t.Errorf("SDKClientsetName() = %q, want apiserverclient", got)
	}
	if got := both.SDKClientsetDir(); got != "pkg/generated/apiserverclient" {
		t.Errorf("SDKClientsetDir() = %q, want pkg/generated/apiserverclient", got)
	}
}

func TestGetComponentName(t *testing.T) {
	tests := []struct {
		binaryName string
		want       string
	}{
		{"mb-jobserver", "jobserver"},
		{"ox-iam-apiserver", "iam"},
		{"onex-job-controller", "job"},
		{"mbctl", "mbctl"},
		{"a--b", ""},
		{"a-", ""},
	}
	for _, tc := range tests {
		if got := GetComponentName(tc.binaryName); got != tc.want {
			t.Errorf("GetComponentName(%q) = %q, want %q", tc.binaryName, got, tc.want)
		}
	}
}

func TestWebServerComponentForThreeSegmentName(t *testing.T) {
	proj := &Project{
		M: &ProjectGen{
			ModuleName:  "github.com/acme/test",
			APIVersion:  "v1",
			APIAlias:    "v1",
			ProjectName: "test",
		},
	}

	ws := (&WebServer{BinaryName: "ox-iam-apiserver", WebFramework: known.WebFrameworkGin}).Complete(proj)

	if ws.Name != "iam" {
		t.Errorf("Complete() component name = %q, want iam", ws.Name)
	}
	if got := ws.BaseDir(); got != "internal/iam" {
		t.Errorf("BaseDir() = %q, want internal/iam", got)
	}
	if got := ws.APIDir(); got != "pkg/api/iam/v1" {
		t.Errorf("APIDir() = %q, want pkg/api/iam/v1", got)
	}
	if got := ws.GRPCServiceName; got != "Iam" {
		t.Errorf("Complete() grpcServiceName = %q, want Iam", got)
	}
	if got := ws.EnvironmentPrefix; got != "TEST_IAM" {
		t.Errorf("Complete() environmentPrefix = %q, want TEST_IAM", got)
	}
}
