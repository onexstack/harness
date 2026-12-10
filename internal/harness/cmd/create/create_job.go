package create

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/enescakir/emoji"
	"github.com/fatih/color"
	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
	"code.feizaonet.com/ai/harness/internal/harness/file"
	"code.feizaonet.com/ai/harness/internal/harness/helper"
	"code.feizaonet.com/ai/harness/internal/harness/known"
	"code.feizaonet.com/ai/harness/internal/harness/types"
	"code.feizaonet.com/ai/harness/internal/harness/validation"
)

// JobOptions holds flags and runtime context for the 'create job' command.
type JobOptions struct {
	RootDir string

	Kinds      []string // Message kinds/topics to generate (snake_case recommended)
	BinaryName string   // Target web server/binary name
	Force      bool     // Overwrite files if they exist

	// APIVersion is kept for directory structure consistency (e.g. internal/app/biz/v1)
	APIVersion string
	ShowTips   bool // Print getting-started hints

	Project *types.Project // Loaded project metadata

	genericiooptions.IOStreams
}

var (
	jobLongDesc = templates.LongDesc(`
		Add async job handlers for specific resource kinds to an EXISTING JobServer.

		⚠️  PREREQUISITE: A JobServer must already exist in the project. If you
		haven't created one yet, use "create jobserver" first.

		USE THIS when:
		- You have an existing jobserver and need to add async handlers for
		  specific resource kinds (e.g., "post", "like", "user")
		- User asks to "add async processing for X" on an existing project
		- User asks to "add a job handler for X" or "add X job consumer"
		- User asks to "enable background processing for X resource"

		This command generates async job consumer/handler files for each kind:
		- watcher/customized/{kind}/watcher.go    → consumer logic
		- store/{kind}.go                          → data access layer
		- model/{kind}.go + hook_{kind}.go         → data model & hooks

		It also auto-updates store/store.go and watcher/all/all.go to register
		the new handlers.

		RELATIONSHIP with create jobserver (mirrors create webserver + create api):
		  create jobserver → CREATE the job server binary + infrastructure
		  create job       → ADD per-resource async job handlers to it

		DO NOT use this for:
		- Creating a new job server     → use create jobserver
		- Creating a new REST API       → use create webserver
		- Adding REST API resources     → use create api
		- Adding MQ consumers           → use create mq`)

	jobExamples = templates.Examples(`
		# Add async job handler for a specific resource kind
		harness create job --kinds post --binary-name mb-jobserver

		# Add handlers for multiple resource kinds
		harness create job --kinds post,like --binary-name mb-jobserver`)
)

// NewJobOptions creates a default JobOptions.
func NewJobOptions(io genericiooptions.IOStreams) *JobOptions {
	return &JobOptions{
		APIVersion: "v1",
		ShowTips:   true,
		IOStreams:  io,
	}
}

// NewCmdJob builds the 'create job' cobra command.
func NewCmdJob(factory cmdutil.Factory, ioStreams genericiooptions.IOStreams) *cobra.Command {
	o := NewJobOptions(ioStreams)

	cmd := &cobra.Command{
		Use:                   "job",
		DisableFlagsInUseLine: true,
		Short:                 "Add async job handlers for specific resource kinds to an existing JobServer",
		Long:                  jobLongDesc,
		Example:               jobExamples,
		SilenceUsage:          true,
		SilenceErrors:         true,
		Args:                  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(o.Complete(factory, cmd, args))
			cmdutil.CheckErr(o.Validate(cmd, args))
			cmdutil.CheckErr(o.Run(args))
		},
	}

	// Flags
	cmd.Flags().StringSliceVarP(&o.Kinds, "kinds", "", o.Kinds, "Resource kinds to add async job handlers for in snake_case (e.g., post).")
	cmd.Flags().StringVarP(&o.BinaryName, "binary-name", "b", o.BinaryName, "Target JobServer binary name (e.g., mb-jobserver). Must already exist in the project.")

	_ = cmd.MarkFlagRequired("kinds")

	// Add hidden flags
	cmd.Flags().StringVar(&o.RootDir, "root-dir", "", "Project root directory (defaults to current directory).")
	cmd.Flags().BoolVar(&o.ShowTips, "show-tips", o.ShowTips, "Print post-run tips.")
	_ = cmd.Flags().MarkHidden("show-tips")

	return cmd
}

// Complete resolves working directory and loads project metadata.
func (o *JobOptions) Complete(factory cmdutil.Factory, cmd *cobra.Command, args []string) error {
	// Read persistent flags from the parent 'create' command.
	o.Force, _ = cmd.Flags().GetBool("force")

	if o.RootDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		o.RootDir = wd
	}

	proj, err := loadCompletedProject(o.RootDir)
	if err != nil {
		return err
	}

	// If a single web server exists and BinaryName not set, default to it.
	if o.BinaryName == "" && len(proj.JobServers) == 1 {
		o.BinaryName = proj.JobServers[0].BinaryName
	}

	o.Project = proj
	return nil
}

// Validate checks required inputs and project state.
func (o *JobOptions) Validate(cmd *cobra.Command, args []string) error {
	if len(o.Kinds) == 0 {
		return fmt.Errorf("at least one kind must be provided via --kinds")
	}
	for _, kind := range o.Kinds {
		if err := validation.ValidateKind(kind); err != nil {
			return err
		}
	}
	job := o.Project.FindJobServer(o.BinaryName)
	if job == nil {
		return fmt.Errorf("job server/binary %q not found in project; use --binary-name", o.BinaryName)
	}
	return nil
}

// Run generates files for each kind and updates related components.
func (o *JobOptions) Run(args []string) error {

	fm := file.NewFileManager(o.RootDir, o.Force)

	job := o.Project.FindJobServer(o.BinaryName).Complete(o.Project)
	for _, kind := range o.Kinds {
		// Initialize metadata (using REST logic for naming conventions like Singular/Plural)
		job.PrepareRESTMetadata(kind)

		// Generate files (consumer, handler, store, biz, model)
		if err := o.GenerateFiles(fm, job); err != nil {
			return err
		}

		// Update store.go (Assuming the Job consumer needs database access)
		internalDir := filepath.Join(o.Project.M.WorkDir, fmt.Sprintf("internal/%s", job.Name))
		if err := fm.AddNewMethod("store", filepath.Join(internalDir, "store", "store.go"), job, ""); err != nil {
			return err
		}

		allFile := fmt.Sprintf("%s/watcher/all/all.go", internalDir)
		importPath := fmt.Sprintf(`%s/internal/%s/watcher/customized/%s`, job.Proj.M.ModuleName, job.Name, job.R.SingularLower)
		if err := fm.AddImportToFile(allFile, "//_", importPath); err != nil {
			return err
		}
	}

	if o.ShowTips {
		o.PrintGettingStarted(job)
	}
	return nil
}

// GenerateFiles materializes files for the selected web server and kind.
func (o *JobOptions) GenerateFiles(fm *file.FileManager, job *types.JobServer) error {
	// Define the mapping between local file paths and the template source paths.
	// Note: The template source paths (values) point to specific Job templates in the asset system.
	pairs := map[string]string{
		filepath.Join(job.StoreDir(), job.R.FileName):                                                 "/project/internal/jobserver/store/post.go",
		filepath.Join(job.ModelDir(), job.R.FileName):                                                 "/project/internal/jobserver/model/post.gen.go",
		filepath.Join(job.ModelDir(), "hook_"+job.R.FileName):                                         "/project/internal/jobserver/model/hook_post.go",
		filepath.Join(job.WatcherDir(), fmt.Sprintf("customized/%s/watcher.go", job.R.SingularLower)): "/project/internal/jobserver/watcher/customized/post/watcher.go",
		// filepath.Join(job.Proj.InternalPkg(), "errno", job.R.FileName): "/project/internal/pkg/errno/post.go",
	}

	// Generate templated files using the provided template engine
	if err := helper.RenderTemplate(
		fm,
		pairs,
		helper.GetTemplateFuncMap(),
		&types.TemplateData{Project: o.Project, Job: job},
	); err != nil {
		return err
	}

	return nil
}

// PrintGettingStarted prints follow-up commands to rebuild and run.
func (o *JobOptions) PrintGettingStarted(job *types.JobServer) {
	fmt.Printf("\n%s Job Consumer(s) creation succeeded %s\n", emoji.CheckMarkButton, color.GreenString("%s", strings.Join(o.Kinds, ",")))
	if o.Project.Metadata.MakefileMode == known.MakefileModeNone {
		PrintClosingTips(o.Project.M.ProjectName)
		return
	}

	fmt.Printf("%s Use the following command to re-compile the project %s:\n\n", emoji.Parse(":computer:"), emoji.Parse(":point_down:"))

	fmt.Println(
		color.WhiteString("$ cd %s", o.RootDir),
		color.CyanString("# enter project directory"),
	)
	fmt.Println(
		color.WhiteString("$ make build BINS=%s", job.BinaryName),
		color.CyanString("# build %s", job.BinaryName),
	)
	fmt.Println(color.WhiteString("After restarting, check logs to verify the Job consumer is subscribed to the topic."))

	PrintClosingTips(o.Project.M.ProjectName)
}
