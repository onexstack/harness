package semver

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/onexstack/onexstack/pkg/cli/templates"
	"github.com/spf13/cobra"
	"k8s.io/cli-runtime/pkg/genericiooptions"

	cmdutil "code.feizaonet.com/ai/harness/internal/harness/cmd/util"
)

// CheckOptions defines configuration for the "check" subcommand.
type CheckOptions struct {
	// Command specific options
	ConfigFile string // specific config file to check
	Verbose    bool   // verbose output

	// semver configuration (inherited from parent semver command)
	SemverOptions *SemverOptions

	genericiooptions.IOStreams
}

var (
	checkLongDesc = templates.LongDesc(`Check if an Harness configuration file is valid.

    This command validates the syntax and content of Harness configuration files.
    It checks for proper YAML/JSON structure, validates configuration values,
    and ensures all required fields are present. The command supports various
    configuration file formats including .harness.yml, .harness.yaml,
    harness.yml, and harness.yaml.

    The validation includes:
    - File syntax validation (YAML/JSON)
    - Schema validation against Harness configuration spec
    - Required field validation
    - Value range and format validation
    - Cross-field dependency validation`)

	checkExample = templates.Examples(`# Check default configuration file in current directory
        harness semver check

        # Check specific configuration file
        harness semver check --config-file .harness.yml

        # Check with verbose output to see all validation details
        harness semver check --verbose

        # Check configuration file in specific directory
        harness semver --config-dir ./config check

        # Check with debug information
        harness semver --debug check --verbose`)
)

// NewCheckCmd creates the "check" subcommand.
func NewCheckCmd(factory cmdutil.Factory, ioStreams genericiooptions.IOStreams, semverOptions *SemverOptions) *cobra.Command {
	opts := &CheckOptions{
		IOStreams:     ioStreams,
		SemverOptions: semverOptions,
	}

	cmd := &cobra.Command{
		Use:                   "check",
		Short:                 "Check if a configuration file is valid",
		Long:                  checkLongDesc,
		Example:               checkExample,
		SilenceUsage:          true,
		SilenceErrors:         true,
		DisableFlagsInUseLine: true,
		Args:                  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			cmdutil.CheckErr(opts.Complete())
			cmdutil.CheckErr(opts.Validate())
			cmdutil.CheckErr(opts.Run())
		},
	}

	// Check-specific flags (only flags unique to this subcommand)
	cmd.Flags().StringVar(&opts.ConfigFile, "config-file", "", "Specific configuration file to check (overrides auto-detection)")
	cmd.Flags().BoolVarP(&opts.Verbose, "verbose", "v", false, "Enable verbose output with detailed validation information")

	// Note: semver flags are inherited from parent semver command via persistent flags
	// No need to redefine --debug, --config-dir, etc.

	return cmd
}

// Complete sets default values and resolves working directory.
func (o *CheckOptions) Complete() error {
	// If no specific config file is provided, try to find one automatically
	if o.ConfigFile == "" {
		configFile := o.findConfigFile()
		if configFile != "" {
			o.ConfigFile = configFile
		}
	}

	// Convert relative path to absolute if config file is specified
	if o.ConfigFile != "" && !filepath.IsAbs(o.ConfigFile) {
		o.ConfigFile = filepath.Join(o.SemverOptions.RootDir, o.ConfigFile)
	}

	return nil
}

// Validate ensures provided inputs are valid.
func (o *CheckOptions) Validate() error {
	// Check if config file exists (if specified)
	if o.ConfigFile != "" {
		if _, err := os.Stat(o.ConfigFile); os.IsNotExist(err) {
			return fmt.Errorf("configuration file not found: %s", o.ConfigFile)
		}
	}

	// If no config file found at all, check if we're in the right directory
	if o.ConfigFile == "" && !o.hasAnyConfigFile() {
		return fmt.Errorf("no Harness configuration file found in %s or %s",
			o.SemverOptions.RootDir, o.SemverOptions.ConfigDir)
	}

	return nil
}

// Run performs the check operation.
func (o *CheckOptions) Run() error {
	// Print what we're checking
	if !o.SemverOptions.Silent {
		fmt.Fprintf(o.Out, "Checking configuration file: %s\n", o.ConfigFile)
		if o.Verbose {
			fmt.Fprintf(o.Out, "Using configuration directory: %s\n", o.SemverOptions.ConfigDir)
		}
	}

	cfg, err := LoadFromFile(o.ConfigFile)
	if err != nil {
		return err
	}
	return cfg.Validate()
}

// findConfigFile searches for a configuration file and returns its path
func (o *CheckOptions) findConfigFile() string {
	return findConfigFileIn(o.SemverOptions.RootDir, o.SemverOptions.ConfigDir)
}

// hasAnyConfigFile checks if any configuration file exists
func (o *CheckOptions) hasAnyConfigFile() bool {
	return o.findConfigFile() != ""
}
