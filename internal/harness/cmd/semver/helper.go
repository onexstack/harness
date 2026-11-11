package semver

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"code.feizaonet.com/ai/harness/internal/harness/semver/config"
	"code.feizaonet.com/ai/harness/internal/harness/semver/context"
)

// configFileNames defines the supported configuration file names in order of precedence
var configFileNames = []string{".harness.yml", ".harness.yaml", "harness.yml", "harness.yaml"}

const (
	currentWorkingDir = "."
)

// LoadFromFile loads configuration from a specific file path
func LoadFromFile(filePath string) (config.Uplift, error) {
	if filePath == "" {
		return config.Uplift{}, fmt.Errorf("configuration file path cannot be empty")
	}

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return config.Uplift{}, fmt.Errorf("configuration file not found: %s", filePath)
	}

	// Load the configuration
	cfg, err := config.Load(filePath)
	if err != nil {
		return config.Uplift{}, fmt.Errorf("failed to load configuration from %s: %w", filePath, err)
	}

	return cfg, nil
}

// findConfigFileIn searches dirs (in order) for the first file matching configFileNames.
// It returns an empty string if none is found.
func findConfigFileIn(dirs ...string) string {
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		for _, fileName := range configFileNames {
			configPath := filepath.Join(dir, fileName)
			if _, err := os.Stat(configPath); err == nil {
				return configPath
			}
		}
	}
	return ""
}

// loadUpliftConfig auto-detects and loads the Harness configuration file from
// rootDir/configDir. If no configuration file is found, it returns a zero-value
// config.Uplift so callers can proceed with default behavior.
func loadUpliftConfig(rootDir, configDir string) (config.Uplift, error) {
	configFile := findConfigFileIn(rootDir, configDir)
	if configFile == "" {
		return config.Uplift{}, nil
	}
	return LoadFromFile(configFile)
}

// newSemverContext loads the Harness config and constructs a context seeded with
// the shared semver options (Debug/DryRun/NoPush/NoStage/Out). Each subcommand's
// setupXxxContext then fills only its own command-specific fields.
func newSemverContext(semverOpts *SemverOptions, out io.Writer) (*context.Context, error) {
	cfg, err := loadUpliftConfig(semverOpts.RootDir, semverOpts.ConfigDir)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	ctx := context.New(cfg, out)

	// Set values from semver options
	ctx.Debug = semverOpts.Debug
	ctx.DryRun = semverOpts.DryRun
	ctx.NoPush = semverOpts.NoPush
	ctx.NoStage = semverOpts.NoStage
	ctx.Out = out

	return ctx, nil
}

// applyCommonPrereleaseOptions copies the shared prerelease options from semver
// options into the context.
func applyCommonPrereleaseOptions(ctx *context.Context, semverOpts *SemverOptions) {
	ctx.IgnoreExistingPrerelease = semverOpts.IgnoreExistingPrerelease
	ctx.FilterOnPrerelease = semverOpts.FilterOnPrerelease
}

// applyCommonGitOptions copies the shared git options into the context, with the
// CLI flag taking precedence over file config.
func applyCommonGitOptions(ctx *context.Context, semverOpts *SemverOptions) {
	ctx.IgnoreDetached = semverOpts.IgnoreDetached
	if !ctx.IgnoreDetached && ctx.Config.Git != nil {
		ctx.IgnoreDetached = ctx.Config.Git.IgnoreDetached
	}

	ctx.IgnoreShallow = semverOpts.IgnoreShallow
	if !ctx.IgnoreShallow && ctx.Config.Git != nil {
		ctx.IgnoreShallow = ctx.Config.Git.IgnoreShallow
	}
}
