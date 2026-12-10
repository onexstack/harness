package validation

import (
	"strings"
	"testing"
)

func TestValidateBinaryName(t *testing.T) {
	tests := []struct {
		name       string
		binaryName string
		wantErr    bool
		errSubstrs []string
	}{
		{name: "two segments", binaryName: "mb-jobserver"},
		{name: "three segments", binaryName: "ox-iam-apiserver"},
		{name: "four segments", binaryName: "onex-job-controller"},
		{name: "single segment", binaryName: "mbctl"},
		{name: "capitalized prefix", binaryName: "Foo-apiserver"},
		{
			name:       "empty",
			binaryName: "",
			wantErr:    true,
			errSubstrs: []string{"empty"},
		},
		{
			name:       "flag glued into value",
			binaryName: "ox-jobserver--storage-type=postgresql",
			wantErr:    true,
			errSubstrs: []string{`"--storage-type"`, "space", "--binary-name=ox-jobserver"},
		},
		{
			name:       "component is capitalized",
			binaryName: "Foo-Bar",
			wantErr:    true,
			errSubstrs: []string{"not a valid Go package name"},
		},
		{
			name:       "component is a keyword",
			binaryName: "mb-type",
			wantErr:    true,
			errSubstrs: []string{"not a valid Go package name"},
		},
		{name: "underscore", binaryName: "foo_bar", wantErr: true},
		{name: "dot", binaryName: "foo.bar", wantErr: true},
		{name: "slash", binaryName: "foo/bar", wantErr: true},
		{name: "space", binaryName: "foo bar", wantErr: true},
		{name: "leading hyphen", binaryName: "-foo", wantErr: true},
		{name: "trailing hyphen", binaryName: "foo-", wantErr: true},
		{name: "empty segment", binaryName: "foo--bar", wantErr: true},
		{name: "equals sign", binaryName: "foo=bar", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateBinaryName(tc.binaryName)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ValidateBinaryName(%q) = nil, want error", tc.binaryName)
				}
				for _, substr := range tc.errSubstrs {
					if !strings.Contains(err.Error(), substr) {
						t.Errorf("ValidateBinaryName(%q) error = %q, want it to contain %q",
							tc.binaryName, err.Error(), substr)
					}
				}
				return
			}
			if err != nil {
				t.Errorf("ValidateBinaryName(%q) = %v, want nil", tc.binaryName, err)
			}
		})
	}
}

func TestValidateModulePath(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{name: "typical", path: "github.com/myorg/blog"},
		{name: "dot in final element", path: "github.com/e2e/qs.single"},
		{name: "versioned gopkg path", path: "gopkg.in/yaml.v3"},
		{name: "hyphen and underscore", path: "github.com/my-org/my_svc"},
		{name: "empty", path: "", wantErr: true},
		{name: "no domain", path: "myorg/blog", wantErr: true},
		{name: "no slash", path: "github.com", wantErr: true},
		{name: "trailing slash", path: "github.com/myorg/", wantErr: true},
		{name: "trailing dot", path: "github.com/myorg/blog.", wantErr: true},
		{name: "space", path: "github.com/my org/blog", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateModulePath(tc.path)
			if tc.wantErr && err == nil {
				t.Fatalf("ValidateModulePath(%q) = nil, want error", tc.path)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("ValidateModulePath(%q) = %v, want nil", tc.path, err)
			}
		})
	}
}

func TestValidateKind(t *testing.T) {
	tests := []struct {
		name    string
		kind    string
		wantErr bool
	}{
		{name: "single word", kind: "post"},
		{name: "snake case", kind: "cron_job"},
		{name: "digits", kind: "post_v2"},
		{name: "empty", kind: "", wantErr: true},
		{name: "uppercase", kind: "Post", wantErr: true},
		{name: "hyphen", kind: "post-comment", wantErr: true},
		{name: "leading digit", kind: "2fa", wantErr: true},
		{name: "path traversal", kind: "../../evil", wantErr: true},
		{name: "slash", kind: "post/comment", wantErr: true},
		{name: "trailing underscore", kind: "post_", wantErr: true},
		{name: "space", kind: "post comment", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateKind(tc.kind)
			if tc.wantErr && err == nil {
				t.Fatalf("ValidateKind(%q) = nil, want error", tc.kind)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("ValidateKind(%q) = %v, want nil", tc.kind, err)
			}
		})
	}
}
