package killshot

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type NamedMigration struct {
	Name         string
	RelativePath string
	Executable   string
}

type ChildCommand struct {
	Executable string
	Args       []string
	Directory  string
	Env        map[string]string
}

type CommandEvidence struct {
	ExitCode int
	Stdout   []byte
	Stderr   []byte
}

func (e CommandEvidence) String() string { return "CommandEvidence(<redacted>)" }

type CommandRunner interface {
	Run(context.Context, ChildCommand) (CommandEvidence, error)
}

type ExecCommandRunner struct {
	MaxOutputBytes int
}

func (runner ExecCommandRunner) Run(ctx context.Context, command ChildCommand) (CommandEvidence, error) {
	limit := runner.MaxOutputBytes
	if limit <= 0 {
		limit = 1 << 20
	}
	process := exec.CommandContext(ctx, command.Executable, command.Args...)
	process.Dir = command.Directory
	process.Env = append([]string(nil), os.Environ()...)
	secrets := make([]string, 0, len(command.Env))
	for key, value := range command.Env {
		process.Env = removeEnvironmentKey(process.Env, key)
		process.Env = append(process.Env, key+"="+value)
		secrets = append(secrets, value)
	}
	stdout := &boundedBuffer{remaining: limit}
	stderr := &boundedBuffer{remaining: limit}
	process.Stdout = stdout
	process.Stderr = stderr
	err := process.Run()
	result := CommandEvidence{Stdout: redactKnown(stdout.Bytes(), secrets), Stderr: redactKnown(stderr.Bytes(), secrets)}
	if process.ProcessState != nil {
		result.ExitCode = process.ProcessState.ExitCode()
	}
	if stdout.exceeded || stderr.exceeded {
		return CommandEvidence{}, typed(CodeCommandFailed, "run_migration")
	}
	if err == nil {
		return result, nil
	}
	if ctx.Err() != nil {
		return CommandEvidence{}, typed(CodeCommandFailed, "run_migration")
	}
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		return result, nil
	}
	return CommandEvidence{}, typed(CodeCommandFailed, "run_migration")
}

type boundedBuffer struct {
	buffer    bytes.Buffer
	remaining int
	exceeded  bool
}

func (buffer *boundedBuffer) Write(payload []byte) (int, error) {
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

func (buffer *boundedBuffer) Bytes() []byte { return append([]byte(nil), buffer.buffer.Bytes()...) }

func redactKnown(payload []byte, secrets []string) []byte {
	redacted := append([]byte(nil), payload...)
	for _, secret := range secrets {
		if secret != "" {
			redacted = bytes.ReplaceAll(redacted, []byte(secret), []byte("<redacted>"))
		}
	}
	return redacted
}

func removeEnvironmentKey(environment []string, key string) []string {
	prefix := key + "="
	return slicesDelete(environment, func(entry string) bool { return strings.HasPrefix(entry, prefix) })
}

func slicesDelete(values []string, remove func(string) bool) []string {
	kept := values[:0]
	for _, value := range values {
		if !remove(value) {
			kept = append(kept, value)
		}
	}
	return kept
}

// RunNamedMigration permits only a pre-resolved repository file and places
// disposable workspace authority in the child environment, never argv.
// The production OCI sandbox is deliberately outside U9.
func RunNamedMigration(ctx context.Context, runner CommandRunner, repositoryRoot string, command NamedMigration, authority string) (CommandEvidence, error) {
	if runner == nil || repositoryRoot == "" || command.Name == "" || command.Executable == "" || command.RelativePath == "" || authority == "" {
		return CommandEvidence{}, typed(CodeInvalidRequest, "run_migration")
	}
	root, err := filepath.Abs(repositoryRoot)
	if err != nil {
		return CommandEvidence{}, typed(CodeSandboxDenied, "run_migration")
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return CommandEvidence{}, typed(CodeSandboxDenied, "run_migration")
	}
	target, err := filepath.Abs(filepath.Join(root, command.RelativePath))
	if err != nil || target == root || !strings.HasPrefix(target, root+string(filepath.Separator)) {
		return CommandEvidence{}, typed(CodeSandboxDenied, "run_migration")
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil || !strings.HasPrefix(resolved, root+string(filepath.Separator)) {
		return CommandEvidence{}, typed(CodeSandboxDenied, "run_migration")
	}
	postgresEnv, err := postgresEnvironment(authority)
	if err != nil {
		return CommandEvidence{}, typed(CodeInvalidRequest, "run_migration")
	}
	result, err := runner.Run(ctx, ChildCommand{
		Executable: command.Executable,
		Args:       []string{"--no-psqlrc", "--set", "ON_ERROR_STOP=1", "--file", resolved},
		Directory:  root,
		Env:        postgresEnv,
	})
	if err != nil || result.ExitCode != 0 {
		return CommandEvidence{}, typed(CodeCommandFailed, "run_migration")
	}
	return result, nil
}

func postgresEnvironment(authority string) (map[string]string, error) {
	parsed, err := url.Parse(authority)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") || parsed.Hostname() == "" || parsed.User == nil {
		return nil, errors.New("invalid postgres authority")
	}
	password, present := parsed.User.Password()
	if !present {
		return nil, errors.New("postgres authority has no password")
	}
	database := strings.TrimPrefix(parsed.EscapedPath(), "/")
	database, err = url.PathUnescape(database)
	if err != nil || database == "" {
		return nil, errors.New("postgres authority has no database")
	}
	environment := map[string]string{
		"PGHOST": parsed.Hostname(), "PGUSER": parsed.User.Username(), "PGPASSWORD": password, "PGDATABASE": database,
	}
	if port := parsed.Port(); port != "" {
		environment["PGPORT"] = port
	}
	if sslMode := parsed.Query().Get("sslmode"); sslMode != "" {
		environment["PGSSLMODE"] = sslMode
	}
	return environment, nil
}
