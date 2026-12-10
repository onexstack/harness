package create

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	nirvanaproject "github.com/caicloud/nirvana/utils/project"
	"github.com/enescakir/emoji"
	"github.com/fatih/color"
	"golang.org/x/mod/modfile"
	"gopkg.in/yaml.v3"

	"code.feizaonet.com/ai/harness/internal/harness/known"
	"code.feizaonet.com/ai/harness/internal/harness/types"
	"code.feizaonet.com/ai/harness/internal/harness/validation"
)

//
// Configuration I/O
//

// LoadProjectFromFile opens, reads, and decodes a YAML project file.
//
// It enables strict decoding by default: unknown YAML fields will cause an error.
func LoadProjectFromFile(filename string) (*types.Project, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("open project config %q: %w", filename, err)
	}
	defer func() { _ = f.Close() }()

	return DecodeProjectYAML(f, true)
}

// LoadProjectFromFileLenient is like LoadProjectFromFile but tolerates unknown
// YAML fields, so a PROJECT written by another harness version stays loadable.
func LoadProjectFromFileLenient(filename string) (*types.Project, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("open project config %q: %w", filename, err)
	}
	defer func() { _ = f.Close() }()

	return DecodeProjectYAML(f, false)
}

// LoadProjectForMerge loads the existing PROJECT of a project being extended, so
// that the new services can be merged into it. It returns (nil, nil) when no
// PROJECT exists yet.
//
// The file is decoded strictly first. A PROJECT holding fields this version does
// not know (e.g. written by a newer harness) is then decoded leniently with a
// warning. Callers must never fall back to generating from scratch on an error:
// that silently discards the existing services and metadata.
func LoadProjectForMerge(filename string) (*types.Project, error) {
	proj, err := LoadProjectFromFile(filename)
	if err == nil {
		return proj, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	lenient, lenientErr := LoadProjectFromFileLenient(filename)
	if lenientErr != nil {
		return nil, fmt.Errorf(
			"load existing %s for merge: strict decode failed (%v), lenient decode failed: %w",
			known.ProjectFileName, err, lenientErr,
		)
	}

	// Collapse the decoder error to a single line to keep the warning readable.
	reason := strings.Join(strings.Fields(err.Error()), " ")
	fmt.Println(color.YellowString(
		"WARNING: existing %s has unknown or invalid fields (%s); merging with lenient decoding. "+
			"Unknown fields are dropped when %s is rewritten.",
		known.ProjectFileName, reason, known.ProjectFileName,
	))
	return lenient, nil
}

// LoadProjectFromBase64 decodes base64 string and loads project configuration
func LoadProjectFromBase64(configBase64 string) (*types.Project, error) {
	// Decode base64 string
	yamlData, err := base64.StdEncoding.DecodeString(configBase64)
	if err != nil {
		return nil, fmt.Errorf("decode base64 config: %w", err)
	}

	// Create a string reader from decoded data
	reader := strings.NewReader(string(yamlData))

	// Use DecodeProjectYAML to parse the YAML
	return DecodeProjectYAML(reader, true)
}

// DecodeProjectYAML parses YAML from r. When strict is true, unknown fields are rejected.
func DecodeProjectYAML(r io.Reader, strict bool) (*types.Project, error) {
	dec := yaml.NewDecoder(r)
	if strict {
		dec.KnownFields(true)
	}
	var proj types.Project
	if err := dec.Decode(&proj); err != nil {
		return nil, fmt.Errorf("decode project yaml: %w", err)
	}
	return &proj, nil
}

// SaveProjectToFile writes the project as YAML to filename, creating parent dirs as needed.
func SaveProjectToFile(filename string, proj *types.Project) error {
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	f, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("create project config %q: %w", filename, err)
	}
	defer func() { _ = f.Close() }()

	enc := yaml.NewEncoder(f)
	enc.SetIndent(2)
	if err := enc.Encode(proj); err != nil {
		_ = enc.Close()
		return fmt.Errorf("encode project yaml: %w", err)
	}
	if err := enc.Close(); err != nil {
		return fmt.Errorf("close yaml encoder: %w", err)
	}
	return nil
}

// PrintClosingTips prints a short closing section (thanks, docs link, etc.).
func PrintClosingTips(projectName string) {
	learnURL := color.MagentaString("https://t.zsxq.com/5T0qC")
	fmt.Printf("\n%s Thanks for using harness!\n", emoji.Handshake)
	fmt.Printf("%s Visit %s to learn how to develop %s project.\n", emoji.BackhandIndexPointingRight, learnURL, projectName)
}

// resolveRootDir resolves the target project directory from the positional
// argument (absolute), or the current working directory when omitted.
func resolveRootDir(args []string) (string, error) {
	rootDir, _ := os.Getwd()
	if len(args) == 1 {
		abs, err := filepath.Abs(args[0])
		if err != nil {
			return "", fmt.Errorf("resolve directory: %w", err)
		}
		rootDir = abs
	}
	return rootDir, nil
}

// printCreationBanner prints the shared "creation succeeded / how to start / cd"
// header shown by every single-service create command's tips.
func printCreationBanner(serviceLabel, rootDir string, proj *types.Project) {
	fmt.Printf("\n%s %s project creation succeeded %s\n", emoji.CheckMarkButton, serviceLabel, color.GreenString(filepath.Base(proj.M.WorkDir)))
	fmt.Printf("%s Use the following command to start the project %s:\n\n", emoji.Parse(":computer:"), emoji.Parse(":point_down:"))
	fmt.Println(color.WhiteString("$ cd %s", rootDir), color.CyanString("# enter project directory"))
}

// DefaultModulePathPrefix is prepended to the directory name when neither
// --module-path nor a surrounding go.mod supplies a module path. A bare
// directory name ("my-cli") is not a valid Go module path, so the fallback has
// to look like an import path. This mirrors `create quickstart`, which already
// defaults to github.com/onexstack/<project-name>.
const DefaultModulePathPrefix = "github.com/onexstack/"

// MustModulePath returns the Go module path for rootDir.
// It resolves the module path in the following priority:
//  1. Explicit modulePath argument (if non-empty, use as-is)
//  2. Parse go.mod in rootDir (most reliable, works outside GOPATH/module mode)
//  3. Walk up the directory tree to find go.mod
//  4. PackageForPath, when it yields a valid module path (inside GOPATH)
//  5. Synthesize DefaultModulePathPrefix + a sanitized directory name
func MustModulePath(modulePath string, rootDir string) string {
	if modulePath != "" {
		return modulePath
	}

	// Priority 2: Parse go.mod directly in rootDir.
	if mp := modulePathFromGoMod(rootDir); mp != "" {
		return mp
	}

	// Priority 3: Walk up the directory tree to find a parent go.mod.
	// This handles the case where rootDir is a subdirectory of an existing
	// Go module project (e.g., when running "create jobserver" inside an
	// already-scaffolded project).
	dir := rootDir
	for {
		parent := filepath.Dir(dir)
		if parent == dir {
			break // reached filesystem root
		}
		if mp := modulePathFromGoMod(parent); mp != "" {
			return mp
		}
		dir = parent
	}

	// Priority 4: PackageForPath. Inside GOPATH it yields a full import path
	// (valid); outside GOPATH it returns just the directory name, which is not
	// a module path and would be rejected by ValidateModulePath.
	if mp, err := nirvanaproject.PackageForPath(rootDir); err == nil && validation.ValidateModulePath(mp) == nil {
		return mp
	}

	// Priority 5: synthesize a valid module path from the directory name so
	// that the documented "create <svc> ./my-svc --binary-name x" form works
	// without --module-path.
	return DefaultModulePathPrefix + modulePathElement(filepath.Base(rootDir))
}

// modulePathElement turns an arbitrary directory name into a single valid Go
// module path element: lowercase ASCII letters and digits, with every other
// rune collapsed to a single '-'. It never returns an empty string, so the
// synthesized path always validates.
func modulePathElement(name string) string {
	name = strings.ToLower(name)
	var b strings.Builder
	dash := false
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
			continue
		}
		if b.Len() > 0 && !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	elem := strings.Trim(b.String(), "-")
	if elem == "" {
		return "app"
	}
	return elem
}

// modulePathFromGoMod reads the module path from a go.mod file in the
// given directory. Returns empty string if no go.mod exists or parsing fails.
func modulePathFromGoMod(dir string) string {
	modFile := filepath.Join(dir, "go.mod")
	data, err := os.ReadFile(modFile)
	if err != nil {
		return ""
	}
	modulePath := modfile.ModulePath(data)
	return modulePath
}

// loadCompletedProject loads project.yaml from rootDir and fills in derived
// (.M) project metadata used throughout code generation.
func loadCompletedProject(rootDir string) (*types.Project, error) {
	proj, err := LoadProjectFromFile(filepath.Join(rootDir, known.ProjectFileName))
	if err != nil {
		return nil, err
	}

	proj.M = (&types.ProjectGen{
		WorkDir:    rootDir,
		APIVersion: "v1",
		APIAlias:   "v1",
		ModuleName: MustModulePath(proj.Metadata.ModulePath, rootDir),
	}).Complete()
	proj.M.ProjectName = filepath.Base(rootDir)
	proj.M.RegistryPrefix = proj.Metadata.Image.RegistryPrefix

	return proj, nil
}
