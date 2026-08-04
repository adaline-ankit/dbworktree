package pgsandbox

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// TestLiveLifecycle is opt-in because it creates and deletes a real disposable
// Postgres database. It prints no connection authority and records no DSN.
func TestLiveLifecycle(t *testing.T) {
	binary := os.Getenv("DBWORKTREE_TEST_PGSANDBOX_BIN")
	if binary == "" {
		t.Skip("set DBWORKTREE_TEST_PGSANDBOX_BIN to run the live provider contract")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	adapter := New(Config{Binary: binary}, nil)
	if _, err := adapter.Probe(ctx, CapabilityFreshCreate, CapabilityConnectionResolution, CapabilitySchemaDigest, CapabilityOwnedDelete); err != nil {
		t.Fatalf("Probe() error = %v", err)
	}
	owner := "dbworktree-u9-live-test"
	nonce := fmt.Sprintf("live-%d", time.Now().UnixNano())
	created, err := adapter.Create(ctx, CreateRequest{
		RequestID: nonce, OwnershipNonce: nonce, Owner: owner,
		NameHint: "dbworktree u9 live contract", TTLMinutes: 15, PostgresVersion: "18",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	databaseID := created.Workspace.DatabaseID
	deleteConfirmed := false
	t.Cleanup(func() {
		if deleteConfirmed {
			return
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		if _, err := adapter.Delete(cleanupCtx, databaseID); err != nil {
			t.Errorf("cleanup Delete() error = %v", err)
		}
	})
	listed, err := adapter.List(ctx, ListRequest{Owner: owner, IncludeExpired: true, AllVersions: true})
	if err != nil || len(listed.Workspaces) != 1 || listed.Workspaces[0].DatabaseID != databaseID || listed.Failures != 0 || listed.Truncated {
		t.Fatalf("List() did not preserve the live omitted-empty-fields contract: count=%d failures=%d truncated=%v err=%v", len(listed.Workspaces), listed.Failures, listed.Truncated, err)
	}
	authority, err := adapter.ResolveConnection(ctx, databaseID)
	if err != nil {
		t.Fatalf("ResolveConnection() error = %v", err)
	}
	if authority.DatabaseID() != databaseID {
		t.Fatal("connection authority is not bound to the created opaque resource id")
	}
	digest, err := adapter.SchemaDigest(ctx, databaseID)
	if err != nil || digest.DatabaseID != databaseID || digest.Checksum == "" {
		t.Fatalf("SchemaDigest() returned invalid credential-free metadata: id=%q checksumPresent=%v err=%v", digest.DatabaseID, digest.Checksum != "", err)
	}
	deleted, err := adapter.Delete(ctx, databaseID)
	if err != nil || !deleted.Deleted || deleted.DatabaseID != databaseID {
		t.Fatalf("Delete() did not confirm owned resource deletion: id=%q deleted=%v err=%v", deleted.DatabaseID, deleted.Deleted, err)
	}
	deleteConfirmed = true
	remaining, err := adapter.List(ctx, ListRequest{Owner: owner, IncludeExpired: true, AllVersions: true})
	if err != nil || len(remaining.Workspaces) != 0 || remaining.Failures != 0 || remaining.Truncated {
		t.Fatalf("owner scope not empty after Delete(): count=%d failures=%d truncated=%v err=%v", len(remaining.Workspaces), remaining.Failures, remaining.Truncated, err)
	}
}
