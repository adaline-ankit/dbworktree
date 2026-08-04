package killshot

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adaline-ankit/dbworktree/spikes/providers/pgsandbox"
)

// TestLiveConflictingWorktrees is an opt-in destructive-to-disposable-state
// test. It creates two owned PGSandbox databases and deletes both on exit.
func TestLiveConflictingWorktrees(t *testing.T) {
	providerBinary := os.Getenv("DBWORKTREE_TEST_PGSANDBOX_BIN")
	psqlBinary := os.Getenv("DBWORKTREE_TEST_PSQL_BIN")
	if providerBinary == "" || psqlBinary == "" {
		t.Skip("set DBWORKTREE_TEST_PGSANDBOX_BIN and DBWORKTREE_TEST_PSQL_BIN to run live kill-shot")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	provider := pgsandbox.New(pgsandbox.Config{Binary: providerBinary, ExpectedVersion: pgsandbox.PinnedVersion}, nil)
	if _, err := provider.Probe(ctx, pgsandbox.CapabilityFreshCreate, pgsandbox.CapabilityConnectionResolution, pgsandbox.CapabilitySchemaDigest, pgsandbox.CapabilityOwnedDelete); err != nil {
		t.Fatalf("provider preflight: %v", err)
	}

	type liveWorkspace struct {
		id     string
		digest string
	}
	workspaces := make([]liveWorkspace, 0, 2)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cleanupCancel()
		for _, workspace := range workspaces {
			if _, err := provider.Delete(cleanupCtx, workspace.id); err != nil {
				t.Errorf("cleanup %s: %v", workspace.id, err)
			}
		}
	})

	for _, worktree := range []string{"worktree-a", "worktree-b"} {
		nonce := fmt.Sprintf("u9-%s-%d", worktree, time.Now().UnixNano())
		created, err := provider.Create(ctx, pgsandbox.CreateRequest{
			RequestID: nonce, OwnershipNonce: nonce, Owner: "dbworktree-u9-wrapper-live",
			NameHint: "u9 " + worktree, TTLMinutes: 15, PostgresVersion: "18",
		})
		if err != nil {
			t.Fatalf("create %s: %v", worktree, err)
		}
		workspace := liveWorkspace{id: created.Workspace.DatabaseID}
		workspaces = append(workspaces, workspace)
		authority, err := provider.ResolveConnection(ctx, workspace.id)
		if err != nil {
			t.Fatalf("resolve %s: %v", worktree, err)
		}
		repositoryRoot := filepath.Join("..", "..", "testdata", "repos", "spike-fixture", worktree)
		err = authority.WithDirect(func(dsn string) error {
			_, runErr := RunNamedMigration(ctx, ExecCommandRunner{}, repositoryRoot, NamedMigration{
				Name: "migrate", RelativePath: "migrations/001_accounts.sql", Executable: psqlBinary,
			}, dsn)
			return runErr
		})
		if err != nil {
			t.Fatalf("migration %s: %v", worktree, err)
		}
		digest, err := provider.SchemaDigest(ctx, workspace.id)
		if err != nil {
			t.Fatalf("digest %s: %v", worktree, err)
		}
		workspaces[len(workspaces)-1].digest = digest.Checksum
	}
	if workspaces[0].id == workspaces[1].id || workspaces[0].digest == workspaces[1].digest {
		t.Fatalf("conflicting worktrees were not isolated: sameID=%v sameDigest=%v", workspaces[0].id == workspaces[1].id, workspaces[0].digest == workspaces[1].digest)
	}
}
