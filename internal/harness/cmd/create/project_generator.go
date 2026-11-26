package create

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/file"
	"code.feizaonet.com/ai/harness/internal/harness/helper"
	"code.feizaonet.com/ai/harness/internal/harness/known"
	"code.feizaonet.com/ai/harness/internal/harness/types"
	"code.feizaonet.com/ai/harness/internal/harness/validation"
)

// copyThirdParty copies the embedded third_party protobuf tree into the target
// project. Shared by every single-service create command.
func copyThirdParty(fm *file.FileManager, rootDir string) error {
	fs := helper.NewFileSystem("/")
	if err := fm.CopyFiles(filepath.Join(fs.BasePath, "/project/third_party"), filepath.Join(rootDir, "third_party")); err != nil {
		return fmt.Errorf("copy third_party: %w", err)
	}
	return nil
}

// buildCompleteProject fills derived ProjectGen metadata and calls Complete() on
// every service type slice so that generated fields (binary names, paths, etc.)
// are populated before template rendering.
//
// It is shared by create project (which loads from YAML) and the new
// create <type> commands (which construct the Project from CLI flags).
func buildCompleteProject(proj *types.Project, rootDir string) *types.Project {
	proj.M = (&types.ProjectGen{
		WorkDir:    rootDir,
		APIVersion: "v1",
		APIAlias:   "v1",
		ModuleName: MustModulePath(proj.Metadata.ModulePath, rootDir),
	}).Complete()

	proj.M.ProjectName = filepath.Base(rootDir)
	proj.M.RegistryPrefix = proj.Metadata.Image.RegistryPrefix

	// Complete each service type so that ServerGen-derived fields are filled.
	for i, ws := range proj.WebServers {
		proj.WebServers[i] = ws.Complete(proj)
	}
	for i, mq := range proj.MQServers {
		proj.MQServers[i] = mq.Complete(proj)
	}
	for i, job := range proj.JobServers {
		proj.JobServers[i] = job.Complete(proj)
	}
	for i, cli := range proj.CLITools {
		proj.CLITools[i] = cli.Complete(proj)
	}
	for i, mcp := range proj.MCPServers {
		proj.MCPServers[i] = mcp.Complete(proj)
	}
	for i, ds := range proj.DeclServers {
		proj.DeclServers[i] = ds.Complete(proj)
	}
	for i, cm := range proj.ControllerManagers {
		proj.ControllerManagers[i] = cm.Complete(proj)
	}
	for i, op := range proj.Operators {
		proj.Operators[i] = op.Complete(proj)
	}

	return proj
}

// validateProjectBinaryNames validates the binary name of every service of the
// project that is about to be generated.
//
// It runs before the first file is written: a binary name is used verbatim as a
// directory name and as a Go package clause (internal/<component>), so an
// invalid one must fail here rather than deep inside template rendering.
func validateProjectBinaryNames(proj *types.Project) error {
	if proj == nil {
		return nil
	}

	for _, ws := range proj.WebServers {
		if ws != nil {
			if err := validation.ValidateBinaryName(ws.BinaryName); err != nil {
				return fmt.Errorf("webserver: %w", err)
			}
		}
	}
	for _, js := range proj.JobServers {
		if js != nil {
			if err := validation.ValidateBinaryName(js.BinaryName); err != nil {
				return fmt.Errorf("jobserver: %w", err)
			}
		}
	}
	for _, mq := range proj.MQServers {
		if mq != nil {
			if err := validation.ValidateBinaryName(mq.BinaryName); err != nil {
				return fmt.Errorf("mqserver: %w", err)
			}
		}
	}
	for _, mcp := range proj.MCPServers {
		if mcp != nil {
			if err := validation.ValidateBinaryName(mcp.BinaryName); err != nil {
				return fmt.Errorf("mcpserver: %w", err)
			}
		}
	}
	for _, cli := range proj.CLITools {
		if cli != nil {
			if err := validation.ValidateBinaryName(cli.BinaryName); err != nil {
				return fmt.Errorf("clitool: %w", err)
			}
		}
	}
	for _, ds := range proj.DeclServers {
		if ds != nil {
			if err := validation.ValidateBinaryName(ds.BinaryName); err != nil {
				return fmt.Errorf("declserver: %w", err)
			}
		}
	}
	for _, cm := range proj.ControllerManagers {
		if cm != nil {
			if err := validation.ValidateBinaryName(cm.BinaryName); err != nil {
				return fmt.Errorf("controller-manager: %w", err)
			}
		}
	}
	for _, op := range proj.Operators {
		if op != nil {
			if err := validation.ValidateBinaryName(op.BinaryName); err != nil {
				return fmt.Errorf("operator: %w", err)
			}
		}
	}

	return nil
}

// generateProject renders all project-level and per-service-type template files
// for the given project. It is the single code path used by both create project
// (from YAML config) and the new create <type> commands (from CLI flags).
//
// When a PROJECT file already exists, generateProject loads it and merges the
// new services into the existing project before saving. This preserves previously
// created services and their metadata (e.g., adding "create jobserver" after
// "create webserver" correctly produces a PROJECT with both webServers and
// jobServers). Metadata from the existing PROJECT is kept; new metadata is ignored.
func generateProject(proj *types.Project, fm *file.FileManager, force bool) error {
	projectFile := proj.Join(known.ProjectFileName)

	// If a PROJECT file already exists, load it and merge the new services
	// into the existing project. This prevents "create jobserver" from
	// overwriting a PROJECT that already contains webServers, etc.
	// When force is true, skip the merge and regenerate from scratch.
	if !force {
		existing, err := LoadProjectForMerge(projectFile)
		if err != nil {
			return err
		}
		if existing != nil {
			existing.MergeServices(proj)
			// Re-complete derived fields for the merged project so that all
			// services (old + new) have their ServerGen fields populated.
			// Use the caller's target directory, not existing.Root(): `existing` was
			// just decoded from YAML and ProjectGen (M) is `yaml:"-"`, so Root() is
			// always empty here. Passing "" makes Project.Join() produce relative
			// paths, so every rendered file lands in the process CWD instead of rootDir.
			proj = buildCompleteProject(existing, fm.WorkDir())
		}
	}

	// Validate every binary name of the final project (new + merged services)
	// before anything is written to disk.
	if err := validateProjectBinaryNames(proj); err != nil {
		return err
	}

	// Save project metadata to PROJECT file (identical behaviour for both flows).
	if err := proj.Save(projectFile); err != nil {
		return err
	}

	funcs := helper.GetTemplateFuncMap()

	// ---- Project-level shared files ----
	if err := renderProjectFiles(proj, fm, funcs); err != nil {
		return err
	}

	// ---- Per-service-type files ----
	if err := renderWebServers(proj, fm, funcs); err != nil {
		return err
	}
	if err := renderMQServers(proj, fm, funcs); err != nil {
		return err
	}
	if err := renderJobServers(proj, fm, funcs); err != nil {
		return err
	}
	if err := renderCLITools(proj, fm, funcs); err != nil {
		return err
	}
	if err := renderMCPServers(proj, fm, funcs); err != nil {
		return err
	}
	if err := renderDeclServers(proj, fm, funcs); err != nil {
		return err
	}
	if err := renderControllerManagers(proj, fm, funcs); err != nil {
		return err
	}
	if err := renderOperators(proj, fm, funcs); err != nil {
		return err
	}

	return nil
}

// ---- Project-level helpers ----

func renderProjectFiles(proj *types.Project, fm *file.FileManager, funcs map[string]any) error {
	fileMap := map[string]string{
		filepath.Join("go.mod"):                                     "/project/go.mod",
		filepath.Join("README.md"):                                  "/project/README.md",
		filepath.Join("scripts/boilerplate.txt"):                    "/project/scripts/boilerplate.txt",
		filepath.Join(".gitignore"):                                 "/project/gitignore.tpl",
		filepath.Join(".golangci.yaml"):                             "/project/golangci.yaml",
		filepath.Join(".protolint.yaml"):                            "/project/protolint.yaml",
		filepath.Join("docs/images/.keep"):                          "keep.tpl",
		filepath.Join("docs/devel/en-US/.keep"):                     "keep.tpl",
		filepath.Join("docs/devel/zh-CN/.keep"):                     "keep.tpl",
		filepath.Join("docs/guide/en-US/.keep"):                     "keep.tpl",
		filepath.Join("docs/guide/zh-CN/README.md"):                 "/project/docs/guide/zh-CN/README.md",
		filepath.Join("docs/guide/zh-CN/announcements.md"):          "/project/docs/guide/zh-CN/announcements.md",
		filepath.Join("docs/guide/zh-CN/introduction/README.md"):    "/project/docs/guide/zh-CN/introduction/README.md",
		filepath.Join("docs/guide/zh-CN/quickstart/README.md"):      "/project/docs/guide/zh-CN/quickstart/README.md",
		filepath.Join("docs/guide/zh-CN/installation/README.md"):    "/project/docs/guide/zh-CN/installation/README.md",
		filepath.Join("docs/guide/zh-CN/operation-guide/README.md"): "/project/docs/guide/zh-CN/operation-guide/README.md",
		filepath.Join("docs/guide/zh-CN/best-practice/README.md"):   "/project/docs/guide/zh-CN/best-practice/README.md",
		filepath.Join("docs/guide/zh-CN/faq/README.md"):             "/project/docs/guide/zh-CN/faq/README.md",
		filepath.Join("scripts/coverage.awk"):                       "/project/scripts/coverage.awk",
	}

	// DeclServer / ControllerManager / Operator projects render their own heavy
	// kube-apiserver go.mod/go.sum via renderDeclServers/renderControllerManagers/
	// renderOperators; the generic harness go.mod must not overwrite it.
	if len(proj.DeclServers) > 0 || len(proj.ControllerManagers) > 0 || len(proj.Operators) > 0 {
		delete(fileMap, "go.mod")
	}

	switch proj.Metadata.DeploymentMethod {
	case known.DeploymentModeSystemd:
		fileMap[filepath.Join("init", "README.md")] = "/project/init/README.md"
	}

	switch proj.Metadata.MakefileMode {
	case known.MakefileModeUnstructured:
		fileMap["Makefile"] = "/project/Makefile.unstructed"
	case known.MakefileModeStructured:
		fileMap["Makefile"] = "/project/Makefile.structed"
		fileMap["scripts/make-rules/all.mk"] = "/project/scripts/make-rules/all.mk"
		fileMap["scripts/make-rules/common.mk"] = "/project/scripts/make-rules/common.mk"
		fileMap["scripts/make-rules/generate.mk"] = "/project/scripts/make-rules/generate.mk"
		fileMap["scripts/make-rules/golang.mk"] = "/project/scripts/make-rules/golang.mk"
		fileMap["scripts/make-rules/tools.mk"] = "/project/scripts/make-rules/tools.mk"
		fileMap["scripts/make-rules/image.mk"] = "/project/scripts/make-rules/image.mk"
	}

	return helper.RenderTemplate(fm, fileMap, funcs, &types.TemplateData{Project: proj})
}

// ---- Per-service-type renderers ----

func renderWebServers(proj *types.Project, fm *file.FileManager, funcs map[string]any) error {
	for _, ws := range proj.WebServers {
		data := &types.TemplateData{Project: proj, Web: ws}
		if err := helper.RenderTemplate(fm, ws.Pairs(), funcs, data); err != nil {
			return fmt.Errorf("render webserver %q: %w", ws.BinaryName, err)
		}
		for _, kind := range ws.Clients {
			ws.TypedClientName = helper.ToLower(kind)
			pairs := map[string]string{
				filepath.Join(ws.PkgDir(), fmt.Sprintf("clientset/typed/%s/%s.go", ws.TypedClientName, ws.TypedClientName)): "/project/internal/apiserver/pkg/clientset/typed/fake/fake.go",
			}
			if err := helper.RenderTemplate(fm, pairs, nil, data); err != nil {
				return fmt.Errorf("render webserver client %q: %w", kind, err)
			}
		}
	}
	return nil
}

func renderMQServers(proj *types.Project, fm *file.FileManager, funcs map[string]any) error {
	for _, mq := range proj.MQServers {
		data := &types.TemplateData{Project: proj, MQ: mq}
		if err := helper.RenderTemplate(fm, mq.Pairs(), funcs, data); err != nil {
			return fmt.Errorf("render mqserver %q: %w", mq.BinaryName, err)
		}
		for _, kind := range mq.Clients {
			mq.TypedClientName = helper.ToLower(kind)
			pairs := map[string]string{
				filepath.Join(mq.PkgDir(), fmt.Sprintf("clientset/typed/%s/%s.go", mq.TypedClientName, mq.TypedClientName)): "/project/internal/mqserver/pkg/clientset/typed/fake/fake.go",
			}
			if err := helper.RenderTemplate(fm, pairs, nil, data); err != nil {
				return fmt.Errorf("render mqserver client %q: %w", kind, err)
			}
		}
	}
	return nil
}

func renderJobServers(proj *types.Project, fm *file.FileManager, funcs map[string]any) error {
	for _, job := range proj.JobServers {
		data := &types.TemplateData{Project: proj, Job: job}
		if err := helper.RenderTemplate(fm, job.Pairs(), funcs, data); err != nil {
			return fmt.Errorf("render jobserver %q: %w", job.BinaryName, err)
		}
		for _, kind := range job.Clients {
			job.TypedClientName = helper.ToLower(kind)
			pairs := map[string]string{
				filepath.Join(job.PkgDir(), fmt.Sprintf("clientset/typed/%s/%s.go", job.TypedClientName, job.TypedClientName)): "/project/internal/jobserver/pkg/clientset/typed/fake/fake.go",
			}
			if err := helper.RenderTemplate(fm, pairs, nil, data); err != nil {
				return fmt.Errorf("render jobserver client %q: %w", kind, err)
			}
		}
	}
	return nil
}

func renderCLITools(proj *types.Project, fm *file.FileManager, funcs map[string]any) error {
	for _, cli := range proj.CLITools {
		data := &types.TemplateData{Project: proj, CLI: cli}
		if err := helper.RenderTemplate(fm, cli.Pairs(), funcs, data); err != nil {
			return fmt.Errorf("render clitool %q: %w", cli.BinaryName, err)
		}
		for _, kind := range cli.Clients {
			cli.TypedClientName = helper.ToLower(kind)
			pairs := map[string]string{
				filepath.Join(cli.PkgDir(), fmt.Sprintf("clientset/typed/%s/%s.go", cli.TypedClientName, cli.TypedClientName)): "/project/internal/mbctl/pkg/clientset/typed/fake/fake.go",
			}
			if err := helper.RenderTemplate(fm, pairs, nil, data); err != nil {
				return fmt.Errorf("render clitool client %q: %w", kind, err)
			}
		}
	}
	return nil
}

func renderMCPServers(proj *types.Project, fm *file.FileManager, funcs map[string]any) error {
	// builtin namespaces with static templates (do not use .MCP.R).
	builtins := map[string]bool{"blog": true, "echo": true, "system": true}

	for _, mcp := range proj.MCPServers {
		data := &types.TemplateData{Project: proj, MCP: mcp}
		if err := helper.RenderTemplate(fm, mcp.Pairs(), funcs, data); err != nil {
			return fmt.Errorf("render mcpserver %q: %w", mcp.BinaryName, err)
		}

		// Render each user-configured namespace individually so that
		// PrepareRESTMetadata sets the per-namespace .MCP.R before
		// the generic tool/register templates are executed.
		for _, ns := range mcp.Namespaces {
			if builtins[ns] {
				continue
			}
			mcp.PrepareRESTMetadata(ns)
			nsDir := filepath.Join(mcp.ToolDir(), mcp.R.SingularLower)
			pairs := map[string]string{
				filepath.Join(nsDir, mcp.R.SingularLower+".go"): "/project/internal/mcpserver/tool/generic/tool.go",
				filepath.Join(nsDir, "register.go"):             "/project/internal/mcpserver/tool/generic/register.go",
			}
			if err := helper.RenderTemplate(fm, pairs, funcs, data); err != nil {
				return fmt.Errorf("render mcpserver namespace %q: %w", ns, err)
			}
		}

		for _, kind := range mcp.Clients {
			mcp.TypedClientName = helper.ToLower(kind)
			pairs := map[string]string{
				filepath.Join(mcp.PkgDir(), fmt.Sprintf("clientset/typed/%s/%s.go", mcp.TypedClientName, mcp.TypedClientName)): "/project/internal/mcpserver/pkg/clientset/typed/fake/fake.go",
			}
			if err := helper.RenderTemplate(fm, pairs, nil, data); err != nil {
				return fmt.Errorf("render mcpserver client %q: %w", kind, err)
			}
		}
	}
	return nil
}

func renderDeclServers(proj *types.Project, fm *file.FileManager, funcs map[string]any) error {
	for _, ds := range proj.DeclServers {
		ds.SchemeResources = proj.AllCRDResources()
		data := &types.TemplateData{Project: proj, Decl: ds}
		if err := helper.RenderTemplate(fm, ds.Pairs(), funcs, data); err != nil {
			return fmt.Errorf("render declserver %q: %w", ds.BinaryName, err)
		}
		for _, c := range ds.Resources {
			if c == nil {
				continue
			}
			if err := renderCRDResource(fm, proj, ds, c); err != nil {
				return fmt.Errorf("render declserver %q resource %q: %w", ds.BinaryName, c.SingularLower, err)
			}
		}
	}
	return nil
}

func renderControllerManagers(proj *types.Project, fm *file.FileManager, funcs map[string]any) error {
	for _, cm := range proj.ControllerManagers {
		data := &types.TemplateData{Project: proj, CM: cm}
		if err := helper.RenderTemplate(fm, cm.Pairs(), funcs, data); err != nil {
			return fmt.Errorf("render controller-manager %q: %w", cm.BinaryName, err)
		}
		for _, c := range cm.Controllers {
			if c == nil {
				continue
			}
			if err := renderControllerResource(fm, proj, cm, c); err != nil {
				return fmt.Errorf("render controller-manager %q controller %q: %w", cm.BinaryName, c.SingularLower, err)
			}
		}
	}
	return nil
}

func renderOperators(proj *types.Project, fm *file.FileManager, funcs map[string]any) error {
	for _, op := range proj.Operators {
		data := &types.TemplateData{Project: proj, Op: op}
		if err := helper.RenderTemplate(fm, op.Pairs(), funcs, data); err != nil {
			return fmt.Errorf("render operator %q: %w", op.BinaryName, err)
		}

		// Sample operator (onex-job-controller style) renders its cronjob/job
		// CRD package and reconcilers from dedicated sample templates.
		if op.Sample {
			if err := renderOperatorSample(fm, proj, op); err != nil {
				return fmt.Errorf("render operator %q sample: %w", op.BinaryName, err)
			}
		}

		for _, c := range op.Resources {
			if c == nil || (op.Sample && isSampleKind(c.SingularLower)) {
				continue
			}
			if err := renderOperatorCRDResource(fm, proj, op, c); err != nil {
				return fmt.Errorf("render operator %q resource %q: %w", op.BinaryName, c.SingularLower, err)
			}
		}
		for _, c := range op.Controllers {
			if c == nil || (op.Sample && isSampleKind(c.SingularLower)) {
				continue
			}
			if err := renderOperatorControllerResource(fm, proj, op, c); err != nil {
				return fmt.Errorf("render operator %q controller %q: %w", op.BinaryName, c.SingularLower, err)
			}
		}
	}
	return nil
}

// isSampleKind reports whether the given kind (singular lower) is part of the
// onex-job-controller example operator (cronjob, job).
func isSampleKind(kind string) bool {
	return kind == "cronjob" || kind == "job"
}

// renderOperatorSample renders the onex-job-controller example operator: the
// batch group CRD package (CronJob + Job types), the cronjob/job reconcilers,
// the pluggable job providers (kubernetes + LLMTrain) and their shared clients.
func renderOperatorSample(fm *file.FileManager, proj *types.Project, op *types.Operator) error {
	tpl := "/project/operator-sample"
	data := &types.TemplateData{Project: proj, Op: op}

	versionDir := filepath.Join("pkg/apis", op.Group, op.APIVersion)
	jobDir := filepath.Join(op.ControllerPkgPrefix(), "job")
	files := map[string]string{
		filepath.Join(versionDir, "doc.go"):                   tpl + "/group/version/doc.go",
		filepath.Join(versionDir, "types.go"):                 tpl + "/group/version/types.go",
		filepath.Join(versionDir, "register.go"):              tpl + "/group/version/register.go",
		filepath.Join(versionDir, "zz_generated.deepcopy.go"): tpl + "/group/version/zz_generated.deepcopy.go",

		filepath.Join(op.ControllerPkgPrefix(), "cronjob", "controller.go"): tpl + "/set/cronjob/controller.go",
		filepath.Join(op.ControllerPkgPrefix(), "cronjob", "doc.go"):        tpl + "/set/cronjob/doc.go",

		filepath.Join(jobDir, "controller.go"): tpl + "/set/job/controller.go",
		filepath.Join(jobDir, "doc.go"):        tpl + "/set/job/doc.go",
		filepath.Join(jobDir, "dispatcher.go"): tpl + "/set/job/dispatcher.go",

		filepath.Join(jobDir, "providers", "registry", "registry.go"):   tpl + "/set/job/providers/registry/registry.go",
		filepath.Join(jobDir, "providers", "kubernetes", "provider.go"): tpl + "/set/job/providers/kubernetes/provider.go",
		filepath.Join(jobDir, "providers", "llmtrain", "state.go"):      tpl + "/set/job/providers/llmtrain/state.go",
		filepath.Join(jobDir, "providers", "llmtrain", "pipeline.go"):   tpl + "/set/job/providers/llmtrain/pipeline.go",
		filepath.Join(jobDir, "providers", "llmtrain", "provider.go"):   tpl + "/set/job/providers/llmtrain/provider.go",
		filepath.Join(jobDir, "providers", "all", "all.go"):             tpl + "/set/job/providers/all/all.go",

		filepath.Join("internal/pkg/client/minio", "minio.go"):     tpl + "/internal/pkg/client/minio/minio.go",
		filepath.Join("internal/pkg/client/minio/fake", "fake.go"): tpl + "/internal/pkg/client/minio/fake/fake.go",
		filepath.Join("internal/pkg/client/train", "train.go"):     tpl + "/internal/pkg/client/train/train.go",
	}

	return helper.RenderTemplate(fm, files, helper.GetTemplateFuncMap(), data)
}

// metadataDefaults returns a *types.Metadata populated with sensible defaults
// that match the embedded tpl/project.yaml. The caller can override individual
// fields before passing to buildCompleteProject.
func metadataDefaults() *types.Metadata {
	return &types.Metadata{
		ShortDescription: "TODO: Update the short description of the binary file.",
		LongMessage:      "TODO: Update the detailed description of the binary file.",
		DeploymentMethod: known.DeploymentModeDocker,
		MakefileMode:     known.MakefileModeUnstructured,
		Author:           known.DefaultAuthor,
		Email:            known.DefaultEmail,
		Image: types.ImageConfig{
			DockerfileMode: known.DockerfileModeCombined,
			DistrolessMode: "auto",
		},
	}
}

// projectMetadataFlags converts the shared metadata CLI flags to a *types.Metadata.
// Common to all create <type> commands.
type projectMetadataFlags struct {
	ModulePath       string
	Author           string
	Email            string
	DeploymentMethod string
	MakefileMode     string
	RegistryPrefix   string
	DockerfileMode   string
	DistrolessMode   string
}

func (m *projectMetadataFlags) toMetadata() *types.Metadata {
	md := metadataDefaults()
	if m.ModulePath != "" {
		md.ModulePath = m.ModulePath
	}
	if m.Author != "" {
		md.Author = m.Author
	}
	if m.Email != "" {
		md.Email = m.Email
	}
	if m.DeploymentMethod != "" {
		md.DeploymentMethod = m.DeploymentMethod
	}
	if m.MakefileMode != "" {
		md.MakefileMode = m.MakefileMode
	}
	md.Image.RegistryPrefix = m.RegistryPrefix
	if m.DockerfileMode != "" {
		md.Image.DockerfileMode = m.DockerfileMode
	}
	if m.DistrolessMode != "" {
		md.Image.DistrolessMode = m.DistrolessMode
	}
	return md
}

// registerProjectMetadataFlags binds the shared metadata flags to the given
// cobra command. All create <type> commands call this once.
func registerProjectMetadataFlags(cmd *cobra.Command, m *projectMetadataFlags) {
	cmd.Flags().StringVar(&m.ModulePath, "module-path", m.ModulePath, "Go module path for the project (default: auto-detected from directory)")
	cmd.Flags().StringVar(&m.Author, "author", m.Author, "Project author name")
	cmd.Flags().StringVar(&m.Email, "email", m.Email, "Author email address")
	cmd.Flags().StringVar(&m.DeploymentMethod, "deployment-method", m.DeploymentMethod, "Deployment mode: docker, kubernetes, systemd")
	cmd.Flags().StringVar(&m.MakefileMode, "makefile-mode", m.MakefileMode, "Makefile mode: none, unstructured, structured")
	cmd.Flags().StringVar(&m.RegistryPrefix, "registry-prefix", m.RegistryPrefix, "Container registry prefix (default: docker.io/<project-name>)")
	cmd.Flags().StringVar(&m.DockerfileMode, "dockerfile-mode", m.DockerfileMode, "Dockerfile mode: none, runtime-only, multi-stage, combined")
	cmd.Flags().StringVar(&m.DistrolessMode, "distroless-mode", m.DistrolessMode, "Base image selection mode: always, never, auto")

	// Enum value shell completion.
	cmdutil.RegisterEnumCompletion(cmd, "deployment-method", known.AvailableDeploymentModes.UnsortedList())
	cmdutil.RegisterEnumCompletion(cmd, "makefile-mode", known.AvailableMakefileModes.UnsortedList())
	cmdutil.RegisterEnumCompletion(cmd, "dockerfile-mode", known.AvailableDockerfileModes.UnsortedList())
	cmdutil.RegisterEnumCompletion(cmd, "distroless-mode", known.AvailableDistrolessModes.UnsortedList())
}
