package nextsemver

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"code.feizaonet.com/ai/harness/internal/harness/semver/log"
	semv "github.com/Masterminds/semver"
	git "github.com/purpleclay/gitz"

	"code.feizaonet.com/ai/harness/internal/harness/semver/context"
	"code.feizaonet.com/ai/harness/internal/harness/semver/semver"
)

// Task that determines the next semantic version of a repository
// based on the conventional commit of the last commit message
type Task struct{}

// String generates a string representation of the task
func (t Task) String() string {
	return "next semantic version"
}

// Skip is disabled for this task
func (t Task) Skip(_ *context.Context) bool {
	return false
}

// Run the task
func (t Task) Run(ctx *context.Context) error {
	var tagSuffix string
	if ctx.FilterOnPrerelease {
		tagSuffix = buildTagSuffix(ctx)
	}

	tag, err := latestTag(ctx.GitClient, tagSuffix)
	if err != nil {
		return err
	}

	if tag == "" {
		log.Debug("repository not tagged with version")
	} else {
		log.WithField("version", tag).Debug("identified latest version within repository")
	}

	ctx.CurrentVersion, _ = semver.Parse(tag)

	glog, err := ctx.GitClient.Log(git.WithRefRange(git.HeadRef, tag))
	if err != nil {
		return err
	}

	// Configure parse options based on context
	parseOptions := semver.ParseOptions{
		TrimHeader:     ctx.Changelog.TrimHeader,
		PreReleaseMode: ctx.PreReleaseMode,
		PatchTypes:     ctx.PatchTypes,
	}

	// Identify any commit that will trigger the largest semantic version bump
	inc := semver.ParseLogWithOptions(glog.Commits, parseOptions)
	log.WithField("increment", inc).Info("Detected increment")

	if inc == semver.NoIncrement {
		ctx.NoVersionChanged = true
		log.Warn("no commits trigger a change in semantic version")
		return nil
	}

	log.WithField("increment", string(inc)).Info("largest increment detected from commits")

	if tag == "" {
		tag = "v0.0.0"
	}

	// Remove the prefix if needed
	if ctx.NoPrefix {
		tag = strings.TrimPrefix(tag, "v")
	}

	pver, _ := semv.NewVersion(tag)
	nxt := *pver

	if ctx.IgnoreExistingPrerelease {
		log.Info("stripped existing prerelease metadata from version")
		nxt, _ = nxt.SetPrerelease("")
		nxt, _ = nxt.SetMetadata("")
	}

	// Apply version increment based on type
	nxt, err = t.applyVersionIncrement(ctx, nxt, inc)
	if err != nil {
		return err
	}

	ctx.NextVersion = semver.Version{
		Prefix:     ctx.CurrentVersion.Prefix,
		Patch:      nxt.Patch(),
		Minor:      nxt.Minor(),
		Major:      nxt.Major(),
		Prerelease: nxt.Prerelease(),
		Metadata:   nxt.Metadata(),
		Raw:        nxt.Original(),
	}

	log.WithField("version", ctx.NextVersion.Raw).Info("identified next semantic version")
	return nil
}

// applyVersionIncrement applies the version increment and handles pre-release logic
func (t Task) applyVersionIncrement(ctx *context.Context, nxt semv.Version, inc semver.Increment) (semv.Version, error) {
	// var err error

	// Determine whether we are in pre-release mode.
	isPreReleaseMode := t.isPreReleaseMode(ctx, inc)

	if isPreReleaseMode {
		// Handle pre-release mode.
		return t.handlePreReleaseMode(ctx, nxt, inc)
	} else {
		// Handle release mode.
		return t.handleReleaseMode(ctx, nxt, inc)
	}
}

// isPreReleaseMode reports whether we are in pre-release mode.
func (t Task) isPreReleaseMode(ctx *context.Context, inc semver.Increment) bool {
	// If increment itself is a pre-release type.
	if inc == semver.PreReleaseIncrement {
		return true
	}

	// If a pre-release identifier was explicitly specified.
	if ctx.Prerelease != "" {
		return true
	}

	// If the current version is a pre-release and we are within a pre-release cycle.
	if ctx.CurrentVersion.Prerelease != "" && ctx.PreReleaseMode != semver.PreReleaseModeNone {
		return true
	}

	return false
}

// handleReleaseMode handles release mode.
func (t Task) handleReleaseMode(ctx *context.Context, nxt semv.Version, inc semver.Increment) (semv.Version, error) {
	var err error

	// Apply the base version increment.
	nxt = t.applyBaseIncrement(nxt, inc)

	// Clear pre-release info (a release should not carry a pre-release identifier).
	nxt, _ = nxt.SetPrerelease("")

	// Apply metadata (if any).
	if ctx.Metadata != "" {
		nxt, err = nxt.SetMetadata(ctx.Metadata)
		if err != nil {
			return nxt, fmt.Errorf("failed to set metadata: %w", err)
		}
		log.WithField("metadata", ctx.Metadata).Debug("applied metadata to release version")
	}

	return nxt, nil
}

// handlePreReleaseMode handles pre-release mode.
func (t Task) handlePreReleaseMode(ctx *context.Context, nxt semv.Version, inc semver.Increment) (semv.Version, error) {
	// var err error

	currentPreRelease := ctx.CurrentVersion.Prerelease

	// Determine the target version.
	targetVersion := t.determineTargetVersion(ctx.CurrentVersion, inc)

	if currentPreRelease == "" {
		// Case 1: start a pre-release cycle from a release version.
		return t.startNewPreReleaseFromRelease(ctx, targetVersion.IncPatch(), inc)
	} else {
		// Case 2: we are inside a pre-release cycle.
		return t.continuePreRelease(ctx, nxt, targetVersion, inc)
	}
}

// determineTargetVersion determines the target version from the current version and increment type.
func (t Task) determineTargetVersion(currentVersion semver.Version, inc semver.Increment) semv.Version {
	// Build the semver object for the current version.
	currentSemver := fmt.Sprintf("v%d.%d.%d", currentVersion.Major, currentVersion.Minor, currentVersion.Patch)
	if currentVersion.Prerelease != "" {
		currentSemver += "-" + currentVersion.Prerelease
	}

	current, _ := semv.NewVersion(currentSemver)
	target := *current

	// If the current version is a pre-release, clear its identifier to get the base version.
	if currentVersion.Prerelease != "" {
		target, _ = target.SetPrerelease("")
	}

	// Determine the target base version from the increment type.
	switch inc {
	case semver.MajorIncrement:
		target = target.IncMajor()
	case semver.MinorIncrement:
		target = target.IncMinor()
	case semver.PatchIncrement:
		target = target.IncPatch()
	case semver.PreReleaseIncrement:
		// Pure pre-release increment: keep the base version unchanged.
	}

	return target
}

// startNewPreReleaseFromRelease starts a new pre-release cycle from a release version.
func (t Task) startNewPreReleaseFromRelease(ctx *context.Context, targetVersion semv.Version, inc semver.Increment) (semv.Version, error) {
	var err error

	log.Info("Starting new pre-release cycle from release version")
	log.WithField("targetVersion", targetVersion.String()).Info("Target base version")

	// Determine the pre-release type.
	preReleaseType := t.determinePreReleaseType(ctx)

	// Create a new pre-release version: target-version.type.1
	newPreRelease := fmt.Sprintf("%s.1", preReleaseType)
	targetVersion, err = targetVersion.SetPrerelease(newPreRelease)
	if err != nil {
		return targetVersion, fmt.Errorf("failed to set prerelease: %w", err)
	}

	log.WithFields(log.Fields{
		"from":       ctx.CurrentVersion.Raw,
		"to":         targetVersion.String(),
		"prerelease": newPreRelease,
		"type":       preReleaseType,
	}).Info("started new pre-release cycle")

	// Apply metadata.
	if ctx.Metadata != "" {
		targetVersion, err = targetVersion.SetMetadata(ctx.Metadata)
		if err != nil {
			return targetVersion, fmt.Errorf("failed to set metadata: %w", err)
		}
	}

	return targetVersion, nil
}

// continuePreRelease continues within the pre-release cycle.
func (t Task) continuePreRelease(ctx *context.Context, nxt semv.Version, targetVersion semv.Version, inc semver.Increment) (semv.Version, error) {
	// var err error

	currentVersion := ctx.CurrentVersion

	// Compare the current base version with the target base version.
	currentBase := fmt.Sprintf("%d.%d.%d", currentVersion.Major, currentVersion.Minor, currentVersion.Patch)
	targetBase := fmt.Sprintf("%d.%d.%d", targetVersion.Major(), targetVersion.Minor(), targetVersion.Patch())

	log.WithFields(log.Fields{"currentBase": currentBase, "targetBase": targetBase}).Info("Continue pre-release")

	if currentBase != targetBase {
		// Case 2a: the base version changed, start a new pre-release cycle.
		return t.startNewPreReleaseFromPreRelease(ctx, targetVersion, inc)
	} else {
		// Case 2b: the base version is the same, increment the pre-release version.
		return t.incrementPreReleaseVersion(ctx, nxt, inc)
	}
}

// startNewPreReleaseFromPreRelease starts a new pre-release cycle from a pre-release version (the base version changed).
func (t Task) startNewPreReleaseFromPreRelease(ctx *context.Context, targetVersion semv.Version, inc semver.Increment) (semv.Version, error) {
	var err error

	log.Info("Starting new pre-release cycle due to base version change")

	// Determine the pre-release type.
	preReleaseType := t.determinePreReleaseType(ctx)

	// Reset the pre-release version: new-base-version.type.1
	newPreRelease := fmt.Sprintf("%s.1", preReleaseType)
	targetVersion, err = targetVersion.SetPrerelease(newPreRelease)
	if err != nil {
		return targetVersion, fmt.Errorf("failed to set prerelease: %w", err)
	}

	log.WithFields(log.Fields{
		"from":           ctx.CurrentVersion.Raw,
		"to":             targetVersion.String(),
		"base_changed":   true,
		"new_prerelease": newPreRelease,
	}).Info("started new pre-release cycle due to base version change")

	// Apply metadata.
	if ctx.Metadata != "" {
		targetVersion, err = targetVersion.SetMetadata(ctx.Metadata)
		if err != nil {
			return targetVersion, fmt.Errorf("failed to set metadata: %w", err)
		}
	}

	return targetVersion, nil
}

// incrementPreReleaseVersion increments the pre-release version number.
func (t Task) incrementPreReleaseVersion(ctx *context.Context, nxt semv.Version, inc semver.Increment) (semv.Version, error) {
	var err error

	log.Info("Incrementing pre-release version")

	currentPreRelease := ctx.CurrentVersion.Prerelease
	currentType, currentNumber := extractPreReleaseTypeAndNumber(currentPreRelease)

	// Determine the target pre-release type.
	targetType := t.determinePreReleaseType(ctx)

	// Compute the next pre-release version.
	nextType, nextNumber := t.evolvePreReleaseVersion(currentType, currentNumber, targetType)
	newPreRelease := fmt.Sprintf("%s.%d", nextType, nextNumber)

	// Keep the base version unchanged, only update the pre-release identifier.
	result := nxt // nxt should already carry the current base version.
	result, err = result.SetPrerelease(newPreRelease)
	if err != nil {
		return result, fmt.Errorf("failed to set prerelease: %w", err)
	}

	log.WithFields(log.Fields{
		"from":         currentPreRelease,
		"to":           newPreRelease,
		"current_type": currentType,
		"target_type":  targetType,
		"number":       nextNumber,
	}).Info("incremented pre-release version")

	// Apply metadata.
	if ctx.Metadata != "" {
		result, err = result.SetMetadata(ctx.Metadata)
		if err != nil {
			return result, fmt.Errorf("failed to set metadata: %w", err)
		}
	}

	return result, nil
}

// applyBaseIncrement applies major/minor/patch increment
func (t Task) applyBaseIncrement(nxt semv.Version, inc semver.Increment) semv.Version {
	switch inc {
	case semver.MajorIncrement:
		return nxt.IncMajor()
	case semver.MinorIncrement:
		return nxt.IncMinor()
	case semver.PatchIncrement:
		return nxt.IncPatch()
	default:
		return nxt
	}
}

// determinePreReleaseType determines the appropriate pre-release type
func (t Task) determinePreReleaseType(ctx *context.Context) string {
	// If a pre-release identifier was explicitly specified, extract its type.
	if ctx.Prerelease != "" {
		preType, _ := extractPreReleaseTypeAndNumber(ctx.Prerelease)
		if preType != "" {
			return preType
		}
		// If parsing fails, use the raw value directly.
		return strings.ToLower(ctx.Prerelease)
	}

	// If the current version has a pre-release identifier, keep using the same type.
	if ctx.CurrentVersion.Prerelease != "" {
		preType, _ := extractPreReleaseTypeAndNumber(ctx.CurrentVersion.Prerelease)
		if preType != "" {
			return preType
		}
	}

	// Default to alpha.
	return "alpha"
}

// evolvePreReleaseVersion implements industry-standard pre-release evolution rules
func (t Task) evolvePreReleaseVersion(currentType string, currentNumber int, targetType string) (string, int) {
	// Define pre-release type hierarchy: alpha -> beta -> rc
	hierarchy := map[string]int{
		"alpha": 1,
		"beta":  2,
		"rc":    3,
	}

	currentLevel := hierarchy[currentType]
	targetLevel := hierarchy[targetType]

	// If target type is not in hierarchy, use it directly
	if targetLevel == 0 {
		if currentType == targetType {
			return targetType, currentNumber + 1
		}
		return targetType, 1
	}

	// If current type is not in hierarchy, start fresh with target
	if currentLevel == 0 {
		return targetType, 1
	}

	// Apply hierarchy rules
	if targetLevel > currentLevel {
		// Moving to a higher level (e.g., alpha -> beta)
		return targetType, 1
	} else if targetLevel == currentLevel {
		// Same level, increment number
		return targetType, currentNumber + 1
	} else {
		// Moving to a lower level (unusual, but handle it)
		return targetType, 1
	}
}

// extractPreReleaseTypeAndNumber extracts the type and numeric suffix from a pre-release string
func extractPreReleaseTypeAndNumber(prerelease string) (string, int) {
	if prerelease == "" {
		return "", 0
	}

	// Define regex patterns for different pre-release formats
	patterns := []struct {
		regex *regexp.Regexp
		desc  string
	}{
		{regexp.MustCompile(`^([a-zA-Z]+)\.(\d+)$`), "type.number"}, // alpha.1, beta.2
		{regexp.MustCompile(`^([a-zA-Z]+)-(\d+)$`), "type-number"},  // alpha-1, beta-2
		{regexp.MustCompile(`^([a-zA-Z]+)(\d+)$`), "typenumber"},    // alpha1, beta2
		{regexp.MustCompile(`^([a-zA-Z]+)$`), "type only"},          // alpha, beta
	}

	for _, pattern := range patterns {
		matches := pattern.regex.FindStringSubmatch(prerelease)

		if len(matches) >= 2 {
			preType := strings.ToLower(matches[1])
			number := 1 // default number

			if len(matches) > 2 && matches[2] != "" {
				if num, err := strconv.ParseUint(matches[2], 10, 32); err == nil {
					number = int(num)
				}
			}

			return preType, number
		}
	}

	// Fallback: treat the whole string as type with number 1
	return strings.ToLower(prerelease), 1
}

// Utility functions

func latestTag(gitc *git.Client, suffix string) (string, error) {
	tags, err := gitc.Tags(git.WithShellGlob("*.*.*"),
		git.WithSortBy(git.CreatorDateDesc, git.VersionDesc))
	if err != nil {
		return "", err
	}

	if len(tags) == 0 {
		return "", nil
	}

	if suffix == "" {
		return tags[0], nil
	}

	for _, tag := range tags {
		if strings.HasSuffix(tag, suffix) {
			return tag, nil
		}
	}

	return "", nil
}

func buildTagSuffix(ctx *context.Context) string {
	var suffix string
	if ctx.Prerelease != "" {
		suffix = fmt.Sprintf("-%s", ctx.Prerelease)
		if ctx.Metadata != "" {
			suffix = fmt.Sprintf("%s+%s", suffix, ctx.Metadata)
		}
	}
	return suffix
}
