package killshot

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCatalogPersistsResumeAndRevocationWithoutSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.json")
	catalog := NewCatalog(path)
	identity := WorktreeIdentity{
		RepositoryRoot: "/repo",
		WorktreePath:   "/repo/.worktrees/task-a",
		HeadCommit:     strings.Repeat("a", 40),
		DirtyDigest:    "sha256:clean",
	}
	want := Lease{
		SchemaVersion: 1,
		Handle:        "lease_01",
		Generation:    1,
		Identity:      identity,
		State:         LeaseActive,
		ExpiresAt:     time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC),
		Allowed:       []Capability{CapabilityFingerprint, CapabilityNamedMigration, CapabilityFinalize},
		Binding: ProviderBinding{
			Provider:        "pgsandbox",
			ProviderVersion: "0.5.0",
			ResourceID:      "database-id-opaque",
			OwnershipNonce:  "nonce-not-authority",
		},
	}

	got, resumed, err := catalog.Attach(want)
	if err != nil || resumed || got.Handle != want.Handle {
		t.Fatalf("Attach() = %#v, resumed=%v, err=%v", got, resumed, err)
	}

	restarted := NewCatalog(path)
	got, resumed, err = restarted.Attach(Lease{Identity: identity})
	if err != nil || !resumed || got.Binding.ResourceID != want.Binding.ResourceID {
		t.Fatalf("resume after restart = %#v, resumed=%v, err=%v", got, resumed, err)
	}

	if _, err := restarted.Revoke(want.Handle, 1); err != nil {
		t.Fatalf("Revoke() error = %v", err)
	}
	status, err := NewCatalog(path).Status(want.Handle)
	if err != nil || status.State != LeaseRevoked || status.Generation != 2 {
		t.Fatalf("revoked status = %#v, err=%v", status, err)
	}

	bytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"postgres://", "password", "credential", "dsn"} {
		if strings.Contains(strings.ToLower(string(bytes)), forbidden) {
			t.Fatalf("catalog contains forbidden authority marker %q: %s", forbidden, bytes)
		}
	}
}

func TestCatalogFailsClosedOnWriterConflictStaleGenerationAndCorruption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.json")
	catalog := NewCatalog(path)
	first := Lease{
		SchemaVersion: 1,
		Handle:        "lease_01",
		Generation:    1,
		ExpiresAt:     time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC),
		Allowed:       []Capability{CapabilityFingerprint},
		Identity: WorktreeIdentity{
			RepositoryRoot: "/repo", WorktreePath: "/repo/task", HeadCommit: "head-a", DirtyDigest: "dirty-a",
		},
		State:   LeaseActive,
		Binding: ProviderBinding{Provider: "pgsandbox", ProviderVersion: "0.5.0", ResourceID: "db-1", OwnershipNonce: "nonce-1"},
	}
	if _, _, err := catalog.Attach(first); err != nil {
		t.Fatal(err)
	}

	conflicting := first
	conflicting.Handle = "lease_02"
	conflicting.Identity.HeadCommit = "head-b"
	conflicting.Binding.ResourceID = "db-2"
	_, _, err := catalog.Attach(conflicting)
	assertLeaseCode(t, err, CodeLeaseConflict)

	_, err = catalog.Revoke(first.Handle, 99)
	assertLeaseCode(t, err, CodeStaleGeneration)

	if err := os.WriteFile(path, []byte(`{"schemaVersion":2,"leases":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = NewCatalog(path).Status(first.Handle)
	assertLeaseCode(t, err, CodeCatalogCorrupt)
}

func TestCatalogRejectsMalformedExpiryAndCapabilitySet(t *testing.T) {
	base := Lease{
		SchemaVersion: 1, Handle: "lease_01", Generation: 1, State: LeaseActive,
		ExpiresAt: time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC),
		Identity:  WorktreeIdentity{RepositoryRoot: "/repo", WorktreePath: "/repo/task", HeadCommit: "head", DirtyDigest: "clean"},
		Allowed:   []Capability{CapabilityFingerprint},
		Binding:   ProviderBinding{Provider: "pgsandbox", ProviderVersion: "0.5.0", ResourceID: "db-1", OwnershipNonce: "nonce-1"},
	}
	for _, mutate := range []func(*Lease){
		func(lease *Lease) { lease.ExpiresAt = time.Time{} },
		func(lease *Lease) { lease.Allowed = nil },
		func(lease *Lease) { lease.Allowed = []Capability{"arbitrary-sql"} },
		func(lease *Lease) { lease.Allowed = []Capability{CapabilityFingerprint, CapabilityFingerprint} },
	} {
		candidate := base
		mutate(&candidate)
		_, _, err := NewCatalog(filepath.Join(t.TempDir(), "catalog.json")).Attach(candidate)
		assertLeaseCode(t, err, CodeInvalidRequest)
	}
}

func assertLeaseCode(t *testing.T, err error, want ErrorCode) {
	t.Helper()
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != want {
		t.Fatalf("error = %v, want code %q", err, want)
	}
}
