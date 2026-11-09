package known

import "testing"

func TestDefaultSDKType(t *testing.T) {
	tests := []struct {
		framework string
		want      string
	}{
		{WebFrameworkGRPC, SDKTypeGRPC},
		{WebFrameworkKratos, SDKTypeGRPC},
		{WebFrameworkGoZero, SDKTypeGRPC},
		{WebFrameworkKitex, SDKTypeGRPC},
		{WebFrameworkGRPCGateway, SDKTypeBoth},
		{WebFrameworkGin, SDKTypeREST},
		{WebFrameworkHertz, SDKTypeREST},
		{WebFrameworkFiber, SDKTypeREST},
		{WebFrameworkEcho, SDKTypeREST},
		{WebFrameworkIris, SDKTypeREST},
	}
	for _, tc := range tests {
		if got := DefaultSDKType(tc.framework); got != tc.want {
			t.Errorf("DefaultSDKType(%q) = %q, want %q", tc.framework, got, tc.want)
		}
	}
}

func TestCanonicalSDKType(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"grpc", SDKTypeGRPC, true},
		{"rest", SDKTypeREST, true},
		{"both", SDKTypeBoth, true},
		{"grpc+rest", SDKTypeBoth, true},
		{"GRPC", SDKTypeGRPC, true},
		{"foo", "", false},
		{"", "", false},
	}
	for _, tc := range tests {
		got, ok := CanonicalSDKType(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("CanonicalSDKType(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestIsValidSDKType(t *testing.T) {
	for _, v := range AllSDKTypes {
		if !IsValidSDKType(v) {
			t.Errorf("IsValidSDKType(%q) = false, want true", v)
		}
	}
	if IsValidSDKType("nope") {
		t.Error("IsValidSDKType(\"nope\") = true, want false")
	}
}
