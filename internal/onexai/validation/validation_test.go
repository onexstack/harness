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
