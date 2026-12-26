package validation

import (
	"errors"
	"fmt"
	"go/token"
	"regexp"
	"strings"

	"golang.org/x/mod/module"

	"code.feizaonet.com/ai/harness/internal/harness/types"
)

var (
	// binaryNamePattern matches a valid service binary name: one or more
	// segments of letters and digits joined by single hyphens, e.g.
	// "mb-jobserver" and "ox-iam-apiserver". Empty segments, leading or
	// trailing hyphens, underscores, dots, slashes, spaces and '=' are rejected.
	binaryNamePattern = regexp.MustCompile(`^[a-zA-Z0-9]+(-[a-zA-Z0-9]+)*$`)

	// kindPattern matches a snake_case resource kind. Kinds become file names
	// (post.proto, post.go) and Go identifiers, so anything else -- especially
	// a path separator or "..", which would otherwise be flattened into a
	// garbage file name -- is rejected up front.
	kindPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:_[a-z0-9]+)*$`)

	// gluedFlagPattern detects another flag that was glued into a flag value,
	// e.g. the "--storage-type=" inside "ox-jobserver--storage-type=postgresql".
	gluedFlagPattern = regexp.MustCompile(`--([a-zA-Z][a-zA-Z0-9-]*)=`)
)

// ValidateKind checks that a resource kind is snake_case. Kinds become file
// names and Go identifiers, and are also embedded in paths, so a value such as
// "../../evil" must fail here instead of being flattened into a file inside the
// project.
func ValidateKind(kind string) error {
	// harness:ignore code-quality-r04: whitespace-only kind is invalid
	if strings.TrimSpace(kind) == "" {
		return errors.New("kind cannot be empty")
	}
	if !kindPattern.MatchString(kind) {
		return fmt.Errorf(
			"kind %q must be snake_case: lowercase letters and digits, words separated by '_' "+
				"(e.g. \"post\", \"cron_job\")",
			kind,
		)
	}
	return nil
}

// ValidateBinaryName validates a service binary name (the --binary-name flag)
// before any file is generated.
//
// It rejects values that can only come from a missing space on the command line
// -- pflag splits "--binary-name=VALUE" on the first '=' only, so a lost space
// turns "--binary-name=ox-jobserver --storage-type=postgresql" into the single
// value "ox-jobserver--storage-type=postgresql" -- and it rejects names whose
// derived component name (see types.GetComponentName) is not a valid Go package
// name, because that name is used verbatim as a directory name and as a package
// clause (internal/<component>, "package <component>").
func ValidateBinaryName(binaryName string) error {
	// harness:ignore code-quality-r04: whitespace-only binary name is invalid
	if strings.TrimSpace(binaryName) == "" {
		return errors.New("binary name cannot be empty")
	}

	// Point at the missing space explicitly instead of failing much later with a
	// cryptic "format go source ... expected ';', found '-'".
	if m := gluedFlagPattern.FindStringSubmatch(binaryName); m != nil {
		glued := "--" + m[1]
		return fmt.Errorf(
			"binary name %q contains %q, which looks like another flag glued into the value; "+
				"add the missing space, e.g. \"--binary-name=%s %s=<value>\"",
			binaryName, glued, strings.SplitN(binaryName, "--", 2)[0], glued,
		)
	}

	if strings.ContainsAny(binaryName, "= \t") {
		return fmt.Errorf("binary name %q must not contain spaces or '='", binaryName)
	}

	if !binaryNamePattern.MatchString(binaryName) {
		return fmt.Errorf(
			"binary name %q must consist of letters and digits separated by single hyphens "+
				"(e.g. \"mb-jobserver\", \"ox-iam-apiserver\")",
			binaryName,
		)
	}

	// The component name becomes a package name and a directory name, so it must
	// be a lowercase Go identifier ("mb-type" derives the keyword "type").
	component := types.GetComponentName(binaryName)
	if !token.IsIdentifier(component) || component != strings.ToLower(component) {
		return fmt.Errorf(
			"binary name %q derives component name %q, which is not a valid Go package name "+
				"(e.g. \"ox-iam-apiserver\" derives \"iam\")",
			binaryName, component,
		)
	}

	return nil
}

// ValidateModulePath validates whether the given directory conforms to Go module naming conventions
func ValidateModulePath(path string) error {
	// If the path is empty, return an error immediately
	if path == "" {
		return errors.New("Module path cannot be empty")
	}

	// Check if the path begins with a domain name, e.g., github.com/
	if !strings.Contains(path, ".") || !strings.Contains(path, "/") {
		return errors.New("Module path must contain a valid domain name and be separated with '/'")
	}

	// Validate whether the path conforms to Go Modules naming conventions.
	// Use the canonical checker instead of a home-grown regex: path elements
	// may legitimately contain dots ("gopkg.in/yaml.v3", "example.com/api.v2"),
	// and a restrictive regex rejected those valid module paths.
	if err := module.CheckPath(path); err != nil {
		return fmt.Errorf("Module path contains invalid characters or is in an incorrect format: %v", err)
	}

	// The module path conforms to the convention
	return nil
}
