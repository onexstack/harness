package beforechangelog

import (
	"code.feizaonet.com/ai/harness/internal/harness/semver/context"
	"code.feizaonet.com/ai/harness/internal/harness/semver/task/hook"
)

// runner implements this hook point's String/Skip/Run behavior.
var runner = hook.Runner{
	Label: "before generating changelog",
	Cmds:  func(ctx *context.Context) []string { return ctx.Config.Hooks.BeforeChangelog },
	ExtraSkip: func(ctx *context.Context) bool {
		return ctx.SkipChangelog || ctx.NoVersionChanged
	},
}

// Task for executing any custom shell commands or scripts
// before changelog generation within the release workflow
type Task struct{}

// String generates a string representation of the task
func (t Task) String() string { return runner.String() }

// Skip running the task
func (t Task) Skip(ctx *context.Context) bool { return runner.Skip(ctx) }

// Run the task
func (t Task) Run(ctx *context.Context) error { return runner.Run(ctx) }
