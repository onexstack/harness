package hook

import (
	"code.feizaonet.com/ai/harness/internal/harness/semver/context"
)

// Runner implements the shared String/Skip/Run behavior used by every hook
// task (before, beforeBump, beforeTag, beforeChangelog, after, afterBump,
// afterTag, afterChangelog). Each hook subpackage embeds a Runner in its own
// Task type so the concrete type name stays stable for pipeline composition,
// while the implementation lives in one place.
type Runner struct {
	// Label is the human-readable task name, e.g. "before hooks".
	Label string
	// Cmds returns the configured commands for this hook point.
	Cmds func(cfg *context.Context) []string
	// ExtraSkip reports additional conditions (beyond "no commands configured")
	// under which this hook should be skipped, e.g. ctx.NoVersionChanged.
	ExtraSkip func(cfg *context.Context) bool
}

// String generates a string representation of the task.
func (r Runner) String() string {
	return r.Label
}

// Skip running the task.
func (r Runner) Skip(ctx *context.Context) bool {
	if ctx.Config.Hooks == nil || len(r.Cmds(ctx)) == 0 {
		return true
	}
	return r.ExtraSkip != nil && r.ExtraSkip(ctx)
}

// Run the task.
func (r Runner) Run(ctx *context.Context) error {
	return Exec(ctx.Context, r.Cmds(ctx), ExecOptions{
		DryRun: ctx.DryRun,
		Debug:  ctx.Debug,
		Env:    ctx.Config.Env,
	})
}
