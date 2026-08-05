package killshot

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type recordingCommandRunner struct {
	command ChildCommand
	result  CommandEvidence
	err     error
}

func (r *recordingCommandRunner) Run(_ context.Context, command ChildCommand) (CommandEvidence, error) {
	r.command = command
	return r.result, r.err
}

func TestNamedMigrationIsRepositoryBoundAndInjectsAuthorityOnlyInChildEnvironment(t *testing.T) {
	repo := t.TempDir()
	migrations := filepath.Join(repo, "migrations")
	if err := os.Mkdir(migrations, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(migrations, "001_accounts.sql")
	if err := os.WriteFile(path, []byte("create table accounts(id bigint);\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &recordingCommandRunner{result: CommandEvidence{ExitCode: 0, Stdout: []byte("CREATE TABLE\n")}}
	command := NamedMigration{Name: "migrate", RelativePath: "migrations/001_accounts.sql", Executable: "/opt/homebrew/bin/psql"}
	result, err := RunNamedMigration(context.Background(), runner, repo, command, "postgres://user:secret-canary@127.0.0.1/db")
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 0 || runner.command.Env["PGPASSWORD"] != "secret-canary" || runner.command.Env["PGDATABASE"] != "db" {
		t.Fatalf("unexpected command/result: %#v %#v", runner.command, result)
	}
	joined := strings.Join(runner.command.Args, " ")
	if strings.Contains(joined, "secret-canary") || strings.Contains(result.String(), "secret-canary") {
		t.Fatal("credential escaped child environment")
	}
	resolvedPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	if runner.command.Args[0] != "--no-psqlrc" || runner.command.Args[len(runner.command.Args)-1] != resolvedPath {
		t.Fatalf("command is not the pinned named migration: %#v", runner.command)
	}
}

func TestNamedMigrationRejectsTraversalAndUnsafeRunnerOutput(t *testing.T) {
	runner := &recordingCommandRunner{}
	_, err := RunNamedMigration(context.Background(), runner, t.TempDir(), NamedMigration{Name: "migrate", RelativePath: "../escape.sql", Executable: "/usr/bin/psql"}, "secret")
	assertLeaseCode(t, err, CodeSandboxDenied)

	repoWithLink := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.sql")
	if err := os.WriteFile(outside, []byte("select current_user;"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(repoWithLink, "migration.sql")); err != nil {
		t.Fatal(err)
	}
	_, err = RunNamedMigration(context.Background(), runner, repoWithLink, NamedMigration{Name: "migrate", RelativePath: "migration.sql", Executable: "/usr/bin/psql"}, "secret")
	assertLeaseCode(t, err, CodeSandboxDenied)

	runner.err = errors.New("postgres://secret-canary")
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "migration.sql"), []byte("select 1;"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = RunNamedMigration(context.Background(), runner, repo, NamedMigration{Name: "migrate", RelativePath: "migration.sql", Executable: "/usr/bin/psql"}, "secret")
	if err == nil || strings.Contains(err.Error(), "secret-canary") {
		t.Fatalf("runner error not safely typed: %v", err)
	}
}

func TestNamedMigrationRejectsNonPSQLExecutable(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "migration.sql"), []byte("select 1;"), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &recordingCommandRunner{result: CommandEvidence{ExitCode: 0}}
	_, err := RunNamedMigration(
		context.Background(),
		runner,
		repo,
		NamedMigration{Name: "migrate", RelativePath: "migration.sql", Executable: "/usr/bin/postgres"},
		"postgres://user:password@127.0.0.1/db",
	)
	assertLeaseCode(t, err, CodeInvalidRequest)
	if runner.command.Executable != "" {
		t.Fatalf("non-psql executable reached runner: %#v", runner.command)
	}
}

func TestNamedMigrationRejectsInvalidPostgresAuthorities(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "migration.sql"), []byte("select 1;"), 0o600); err != nil {
		t.Fatal(err)
	}
	command := NamedMigration{Name: "migrate", RelativePath: "migration.sql", Executable: "/usr/bin/psql"}
	tests := []struct {
		name      string
		authority string
	}{
		{name: "wrong scheme", authority: "mysql://user:password@127.0.0.1/db"},
		{name: "missing user", authority: "postgres://127.0.0.1/db"},
		{name: "missing password", authority: "postgres://user@127.0.0.1/db"},
		{name: "missing database", authority: "postgres://user:password@127.0.0.1"},
		{name: "malformed database path", authority: "postgres://user:password@127.0.0.1/%zz"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runner := &recordingCommandRunner{result: CommandEvidence{ExitCode: 0}}
			_, err := RunNamedMigration(context.Background(), runner, repo, command, test.authority)
			assertLeaseCode(t, err, CodeInvalidRequest)
			if runner.command.Executable != "" {
				t.Fatalf("invalid authority reached runner: %#v", runner.command)
			}
		})
	}
}

func TestKnownChildAuthorityIsRedactedFromCapturedOutput(t *testing.T) {
	authority := "postgres://user:secret-canary@localhost/db"
	got := redactKnown([]byte("debug "+authority+" done"), []string{authority})
	if strings.Contains(string(got), "secret-canary") || string(got) != "debug <redacted> done" {
		t.Fatalf("redacted output = %q", got)
	}
}

func TestChildEnvironmentDoesNotInheritBrokerSecrets(t *testing.T) {
	t.Setenv("DBWORKTREE_BROKER_SECRET_CANARY", "must-not-cross-boundary")
	environment := childEnvironment(map[string]string{"PGHOST": "127.0.0.1", "PGPASSWORD": "workspace-only"})
	joined := strings.Join(environment, "\n")
	if strings.Contains(joined, "BROKER_SECRET") || strings.Contains(joined, "must-not-cross-boundary") {
		t.Fatalf("child inherited broker environment: %s", joined)
	}
	if !strings.Contains(joined, "PGPASSWORD=workspace-only") || !strings.Contains(joined, "LC_ALL=C") {
		t.Fatalf("child environment omitted required values: %s", joined)
	}
}
