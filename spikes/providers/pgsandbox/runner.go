package pgsandbox

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
)

// ExecRunner is the real no-shell subprocess boundary. It never incorporates
// provider output in returned errors.
type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, command Command) (CommandResult, error) {
	if !filepath.IsAbs(command.Name) {
		return CommandResult{}, errors.New("provider executable must be an absolute path")
	}
	if command.MaxOutputBytes <= 0 {
		command.MaxOutputBytes = defaultOutputLimit
	}
	process := exec.CommandContext(ctx, command.Name, command.Args...)
	if len(command.Stdin) != 0 {
		process.Stdin = bytes.NewReader(command.Stdin)
	}
	stdout := &limitedBuffer{remaining: command.MaxOutputBytes}
	stderr := &limitedBuffer{remaining: command.MaxOutputBytes}
	process.Stdout = stdout
	process.Stderr = stderr
	err := process.Run()
	result := CommandResult{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	if process.ProcessState != nil {
		result.ExitCode = process.ProcessState.ExitCode()
	}
	if stdout.exceeded || stderr.exceeded {
		return result, ErrOutputLimit
	}
	if err == nil {
		return result, nil
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		return result, nil
	}
	return result, err
}

type limitedBuffer struct {
	buffer    bytes.Buffer
	remaining int
	exceeded  bool
}

func (buffer *limitedBuffer) Write(payload []byte) (int, error) {
	if len(payload) <= buffer.remaining {
		written, err := buffer.buffer.Write(payload)
		buffer.remaining -= written
		return written, err
	}
	if buffer.remaining > 0 {
		_, _ = buffer.buffer.Write(payload[:buffer.remaining])
		buffer.remaining = 0
	}
	buffer.exceeded = true
	return len(payload), nil
}

func (buffer *limitedBuffer) Bytes() []byte {
	return append([]byte(nil), buffer.buffer.Bytes()...)
}

var _ io.Writer = (*limitedBuffer)(nil)
