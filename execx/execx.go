// Package execx defines the command executor seam shared by the offensive
// engines (AD attack path, cloud privilege escalation). Engines accept an
// Executor and run each step's command through it instead of fabricating a
// successful result, so the same engine code drives both a local shell and a
// remote native C2 session.
package execx

import "context"

// Executor runs a single command and returns its combined output, exit code,
// and any error (for example a launch failure or an exit != 0 already
// surfaced). A nil Executor is invalid and must be rejected by callers.
type Executor interface {
	Execute(ctx context.Context, command string) (output string, exitCode int, err error)
}

// Func adapts a plain function to the Executor interface.
type Func func(ctx context.Context, command string) (output string, exitCode int, err error)

// Execute implements Executor.
func (f Func) Execute(ctx context.Context, command string) (output string, exitCode int, err error) {
	return f(ctx, command)
}
