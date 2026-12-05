package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"time"
)

// Executor runs a single task command.
type Executor interface {
	Execute(ctx context.Context, spec Spec, out io.Writer) error
}

// Spec is everything an Executor needs to run a command.
type Spec struct {
	TaskID  string
	Command string
	Dir     string
	Env     []string
}

// ExitError reports a non-zero exit status from a task command.
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string { return fmt.Sprintf("exit status %d", e.Code) }

// ShellExecutor runs commands through the platform shell.
type ShellExecutor struct{}

func (ShellExecutor) Execute(ctx context.Context, spec Spec, out io.Writer) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", spec.Command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", spec.Command)
	}
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.WaitDelay = 5 * time.Second

	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) && ctx.Err() == nil {
		return &ExitError{Code: ee.ExitCode()}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
