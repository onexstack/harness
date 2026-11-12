package types

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/duke-git/lancet/v2/strutil"

	"code.feizaonet.com/ai/harness/internal/harness/spec"
)

// ImageConfig holds container image build configuration and Dockerfile generation options.
type ImageConfig struct {
	// RegistryPrefix is the image registry prefix where images are published.
	// (e.g., "docker.io/nginx", "gcr.io/distroless").
	RegistryPrefix string `yaml:"registryPrefix"`

	// DockerfileMode selects how Dockerfiles are generated for the project.
	// Supported values:
	// - "none": Do not generate a Dockerfile. You must provide your own at
	//   build/docker/<component_name>/Dockerfile.
	// - "runtime-only": Generate a runtime-only Dockerfile (expects an external build artifact).
	//   Useful for local debugging or when CI produces binaries/assets separately.
	// - "multi-stage": Generate a multi-stage Dockerfile (builder + runtime).
	// - "combined": Generate both Dockerfile variants:
	//   - Multi-stage: saved as "Dockerfile"
	//   - Runtime-only: saved as "Dockerfile.runtime-only"
	DockerfileMode string `yaml:"dockerfileMode"`

	// DistrolessMode define distroless usage modes.
	// - always:
	//   - forces distroless images for all environments (Docker builds).
	// - never:
	//   - forces standard distribution (dist) images (e.g., debian:bookworm) for all environments.
	// - auto:
	//   - Use distroless for production builds (e.g., multi-stage final stage).
	//   - Use dist images for non-production builds (e.g., runtime-only or dev targets) for easier debugging.
	DistrolessMode string `yaml:"distrolessMode"`
}

// Project is the top-level configuration for a generated project.
type Project struct {
	// Scaffold identifies the scaffold preset used.
	Scaffold string `yaml:"scaffold"`
	// Version tracks the schema or scaffold version.
	Version string `yaml:"version"`
	// Metadata provides project-level details (author, deployment, registry, etc.).
	Metadata *Metadata `yaml:"metadata"`

	// Use lowerCamelCase in YAML and pointer slices + omitempty for sparsity.
	WebServers         []*WebServer         `yaml:"webServers,omitempty"`
	JobServers         []*JobServer         `yaml:"jobServers,omitempty"`
	MQServers          []*MQServer          `yaml:"mqServers,omitempty"`
	MCPServers         []*MCPServer         `yaml:"mcpServers,omitempty"`
	CLITools           []*CLITool           `yaml:"cliTools,omitempty"`
	DeclServers        []*DeclServer        `yaml:"declServers,omitempty"`
	ControllerManagers []*ControllerManager `yaml:"controllerManagers,omitempty"`
	Operators          []*Operator          `yaml:"operators,omitempty"`

	// Common derived data used during generation (not serialized).
	M *ProjectGen `yaml:"-"`
}

// Metadata holds general project information and build/deploy preferences.
type Metadata struct {
	// ModulePath is the Go module import path as declared in the project's go.mod file.
	ModulePath string `yaml:"modulePath"`
	// Short is the short description shown in the 'help' output.
	ShortDescription string `yaml:"shortDescription"`
	// Long is the long message shown in the 'help <this-command>' output.
	LongMessage string `yaml:"longMessage"`
	// Image holds image build configuration.
	Image ImageConfig `yaml:"image"`
	// DeploymentMethod selects how to deploy (e.g., "kubernetes", "systemd").
	// Note: name kept for backward compatibility; often referred to as "deploymentMode".
	DeploymentMethod string `yaml:"deploymentMethod"`
	// MakefileMode selects the Makefile generation mode used by the project
	// (e.g., "none", "structed", "unstructured").
	MakefileMode string `yaml:"makefileMode"`
	// Author is the maintainer name.
	Author string `yaml:"author"`
	// Email is the maintainer email.
	Email string `yaml:"email"`
}

// REST captures the naming variants for the last/leaf segment of a resource path.
// For example, for a path like "ticket/cron_job", "cron_job" would be treated as the "last" segment.
type REST struct {
	// Singular form of the kind (e.g., "CronJob").
	SingularName string `yaml:"singularName"`
	// Plural form of the kind (e.g., "CronJobs").
	PluralName string `yaml:"pluralName"`
	// Singular name in lower format (e.g., "cronjob").
	SingularLower string `yaml:"singularLower"`
	// Plural name in lower format (e.g., "cronjobs").
	PluralLower string `yaml:"pluralLower"`
	// Singular name in lowerCamel (first letter lower) (e.g., "cronJob").
	SingularLowerFirst string `yaml:"singularLowerFirst"`
	// Plural name in lowerCamel (first letter lower) (e.g., "cronJobs").
	PluralLowerFirst string `yaml:"pluralLowerFirst"`
}

// RESTGen captures naming conventions and helper metadata for generating REST resources.
type RESTGen struct {
	// REST holds the naming variants for the last (leaf) segment of the resource path,
	// such as the final component in "ticket/cron_job".
	REST
	// REST REST

	// Name of the associated GORM model (e.g., "CronJobModel").
	GORMModel string
	// Function name to map the model to the API.
	MapModelToAPIFunc string
	// Function name to map the API to the model.
	MapAPIToModelFunc string
	// Name of the business layer factory.
	BusinessFactoryName string

	// Name of the generated Go file.
	FileName string
	// ResourcePathPrefix is the URL or logical prefix used when exposing this resource via the REST API
	// (e.g., "cronjobs" for "/api/v1/cronjobs").
	ResourcePathPrefix string
	// Spec holds the parsed resource IR when generated from an OpenAPI spec
	// (nil for the legacy --kinds path).
	Spec *spec.SpecResource `yaml:"-"`
}

type ServerGen struct {
	// Computed/derived fields (not serialized).
	Proj              *Project `yaml:"-"`
	Name              string   `yaml:"-"`
	EnvironmentPrefix string   `yaml:"-"`
	// APIImportPath is like: v1 "module/pkg/api/apiserver/v1"
	APIImportPath   string   `yaml:"-"`
	TypedClientName string   `yaml:"-"`
	R               *RESTGen `yaml:"-"`
}

func NewServerGen(proj *Project, binaryName string) ServerGen {
	s := ServerGen{
		Proj: proj,
		Name: GetComponentName(binaryName),
	}

	// Environment variable prefix: PROJECT_COMPONENT (uppercased).
	s.EnvironmentPrefix = strings.ReplaceAll(fmt.Sprintf("%s_%s",
		strings.ToUpper(proj.M.ProjectName),
		strings.ToUpper(s.Name),
	), "-", "_")

	// Import alias path for API package.
	s.APIImportPath = fmt.Sprintf(`%s "%s/pkg/api/%s/%s"`,
		s.Proj.M.APIAlias,
		s.Proj.M.ModuleName,
		s.Name,
		s.Proj.M.APIVersion,
	)
	return s
}

// BaseDir returns the component base directory: internal/<component>.
func (s *ServerGen) BaseDir() string {
	return filepath.Join("internal", s.Name)
}

// HandlerDir returns the handler directory for the component.
func (s *ServerGen) HandlerDir() string {
	return filepath.Join(s.BaseDir(), "handler")
}

// BizDir returns the business logic directory for the component.
func (s *ServerGen) BizDir() string {
	return filepath.Join(s.BaseDir(), "biz")
}

// StoreDir returns the data store directory for the component.
func (s *ServerGen) StoreDir() string {
	return filepath.Join(s.BaseDir(), "store")
}

// ModelDir returns the model directory for the component.
func (s *ServerGen) ModelDir() string {
	return filepath.Join(s.BaseDir(), "model")
}

// PkgDir returns the pkg directory for the component.
func (s *ServerGen) PkgDir() string {
	return filepath.Join(s.BaseDir(), "pkg")
}

// APIDir returns the API directory for the component: pkg/api/<component>/<version>.
func (s *ServerGen) APIDir() string {
	return filepath.Join("pkg/api", s.Name, s.Proj.M.APIVersion)
}

// RESTBizFile returns the business logic file path for the specified rest resource.
func (s *ServerGen) RESTBizFile() string {
	return filepath.Join(
		s.BizDir(),
		s.Proj.M.APIVersion,
		s.R.ResourcePathPrefix,
		s.R.REST.SingularLower,
		s.R.REST.SingularLower+".go",
	)
}

// RESTStoreFile returns the path to a REST store implementation for a singular resource.
func (s *ServerGen) RESTStoreFile() string {
	return filepath.Join(s.StoreDir(), s.R.FileName)
}

// PrepareRESTMetadata constructs REST metadata for a given kind.
func (s *ServerGen) PrepareRESTMetadata(kindPath string) {
	s.R = prepareRESTMetadata(s.Proj.M.APIVersion, kindPath)
}

// PrepareRESTMetadataFromSpec constructs REST metadata from a parsed OpenAPI
// resource and attaches the spec IR for field/operation-aware templates.
func (s *ServerGen) PrepareRESTMetadataFromSpec(res *spec.SpecResource) {
	upperVer := strings.ToUpper(s.Proj.M.APIVersion)
	r := RESTGen{
		REST: REST{
			SingularName:       res.Name,
			SingularLowerFirst: res.Lower,
			SingularLower:      strings.ToLower(res.Lower),
			PluralName:         res.PluralName,
			PluralLowerFirst:   strutil.LowerFirst(res.PluralName),
			PluralLower:        strings.ToLower(res.PluralName),
		},
	}
	r.GORMModel = r.REST.SingularName + "M"
	r.MapModelToAPIFunc = fmt.Sprintf("%sMTo%s%s", r.REST.SingularName, r.REST.SingularName, upperVer)
	r.MapAPIToModelFunc = fmt.Sprintf("%s%sTo%sM", r.REST.SingularName, upperVer, r.REST.SingularName)
	r.BusinessFactoryName = fmt.Sprintf("%s%s", r.REST.SingularName, upperVer)
	r.FileName = r.REST.SingularLower + ".go"
	r.Spec = res
	s.R = &r
}

// GetR returns the REST metadata attached to this component.
func (s *ServerGen) GetR() *RESTGen {
	return s.R
}

// GetProj returns the project this component belongs to.
func (s *ServerGen) GetProj() *Project {
	return s.Proj
}

// TemplateData is the rendering context for templates (project + one component).
type TemplateData struct {
	*Project
	Web  *WebServer
	MQ   *MQServer
	Job  *JobServer
	MCP  *MCPServer
	CLI  *CLITool
	Decl *DeclServer
	CM   *ControllerManager
	Op   *Operator
}

// templateDataReflectAnchor keeps text/template field lookups working in
// garble-built release binaries.
//
// helper.RenderTemplate receives this type as its TemplateDataProvider
// interface and passes it to text/template's Execute as an interface value.
// garble follows *ssa.MakeInterface when propagating reflection use but not
// *ssa.ChangeInterface, so the concrete type never reaches Execute in garble's
// SSA and every field name would be obfuscated ("can't evaluate field Web").
//
// A direct reflect.TypeOf call is garble's supported anchor: it records the
// named type and recursively every field reachable from it, which also covers
// the embedded *Project graph (Metadata, ImageConfig, WebServer, JobServer,
// MQServer, MCPServer, CLITool, DeclServer, ControllerManager, Operator) and
// ProjectGen.
//
// Do not remove. Any new type handed to helper.RenderTemplate needs the same
// anchor in its own package; hack/garble-smoke guards this path in CI.
var _ = reflect.TypeOf(TemplateData{})

func (td *TemplateData) AbsPath(relPath string) string {
	return td.Project.Join(relPath)
}

// GetComponentName extracts the component name from a binary name: the segment
// after the leading prefix, e.g. "mb-jobserver" -> "jobserver" and
// "ox-iam-apiserver" -> "iam". A binary name without any prefix is returned
// as-is, e.g. "mbctl" -> "mbctl".
//
// The result is used as a Go package name and as a directory name
// (internal/<component>), so callers must validate the binary name first with
// validation.ValidateBinaryName: names with empty segments ("a--b", "a-") derive
// an empty component name.
func GetComponentName(binaryName string) string {
	parts := strings.Split(binaryName, "-")
	if len(parts) >= 2 {
		return parts[1]
	}
	return binaryName
}
