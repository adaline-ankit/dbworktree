// Package killshot contains the disposable vertical slice used to decide
// whether dbworktree adds enough value above direct PGSandbox to continue.
// It is intentionally not the production domain model.
package killshot

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type ErrorCode string

const (
	CodeInvalidRequest  ErrorCode = "invalid_request"
	CodeLeaseConflict   ErrorCode = "lease_conflict"
	CodeLeaseNotFound   ErrorCode = "lease_not_found"
	CodeStaleGeneration ErrorCode = "lease_stale_generation"
	CodeCatalogCorrupt  ErrorCode = "catalog_corrupt"
	CodeSandboxDenied   ErrorCode = "sandbox_denied"
	CodeCommandFailed   ErrorCode = "command_failed"
)

type Error struct {
	Code      ErrorCode
	Operation string
}

func (e *Error) Error() string {
	return fmt.Sprintf("kill-shot %s failed: %s", e.Operation, e.Code)
}

func (e *Error) SafeCode() string {
	if e == nil {
		return ""
	}
	return string(e.Code)
}

type Capability string

const (
	CapabilityFingerprint    Capability = "fingerprint"
	CapabilityNamedMigration Capability = "named-migration"
	CapabilityFinalize       Capability = "finalize"
)

type LeaseState string

const (
	LeaseActive  LeaseState = "active"
	LeaseRevoked LeaseState = "revoked"
)

type WorktreeIdentity struct {
	RepositoryRoot string `json:"repositoryRoot"`
	WorktreePath   string `json:"worktreePath"`
	HeadCommit     string `json:"headCommit"`
	DirtyDigest    string `json:"dirtyDigest"`
}

type ProviderBinding struct {
	Provider        string `json:"provider"`
	ProviderVersion string `json:"providerVersion"`
	ResourceID      string `json:"resourceId"`
	OwnershipNonce  string `json:"ownershipNonce"`
	Fingerprint     string `json:"fingerprint,omitempty"`
}

type Lease struct {
	SchemaVersion int              `json:"schemaVersion"`
	Handle        string           `json:"handle"`
	Generation    uint64           `json:"generation"`
	Identity      WorktreeIdentity `json:"identity"`
	State         LeaseState       `json:"state"`
	ExpiresAt     time.Time        `json:"expiresAt"`
	Allowed       []Capability     `json:"allowed"`
	Binding       ProviderBinding  `json:"binding"`
}

type catalogFile struct {
	SchemaVersion int     `json:"schemaVersion"`
	Leases        []Lease `json:"leases"`
}

type Catalog struct {
	path string
	mu   sync.Mutex
}

func NewCatalog(path string) *Catalog { return &Catalog{path: path} }

// Attach persists a new lease or resumes the existing active lease for the
// exact code-state identity. Any other active writer for the worktree fails.
func (c *Catalog) Attach(candidate Lease) (Lease, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	file, err := c.load()
	if err != nil {
		return Lease{}, false, err
	}
	for _, lease := range file.Leases {
		if lease.State != LeaseActive || lease.Identity.WorktreePath != candidate.Identity.WorktreePath {
			continue
		}
		if lease.Identity == candidate.Identity {
			return lease, true, nil
		}
		return Lease{}, false, typed(CodeLeaseConflict, "attach")
	}
	if err := validateLease(candidate); err != nil {
		return Lease{}, false, err
	}
	candidate.Allowed = append([]Capability(nil), candidate.Allowed...)
	slices.Sort(candidate.Allowed)
	file.Leases = append(file.Leases, candidate)
	slices.SortFunc(file.Leases, func(a, b Lease) int { return strings.Compare(a.Handle, b.Handle) })
	if err := c.save(file); err != nil {
		return Lease{}, false, err
	}
	return candidate, false, nil
}

func (c *Catalog) Status(handle string) (Lease, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	file, err := c.load()
	if err != nil {
		return Lease{}, err
	}
	for _, lease := range file.Leases {
		if lease.Handle == handle {
			return lease, nil
		}
	}
	return Lease{}, typed(CodeLeaseNotFound, "status")
}

func (c *Catalog) Revoke(handle string, expectedGeneration uint64) (Lease, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	file, err := c.load()
	if err != nil {
		return Lease{}, err
	}
	for index := range file.Leases {
		lease := &file.Leases[index]
		if lease.Handle != handle {
			continue
		}
		if lease.Generation != expectedGeneration {
			return Lease{}, typed(CodeStaleGeneration, "revoke")
		}
		if lease.State != LeaseRevoked {
			lease.State = LeaseRevoked
			lease.Generation++
		}
		if err := c.save(file); err != nil {
			return Lease{}, err
		}
		return *lease, nil
	}
	return Lease{}, typed(CodeLeaseNotFound, "revoke")
}

func (c *Catalog) load() (catalogFile, error) {
	file := catalogFile{SchemaVersion: 1, Leases: []Lease{}}
	payload, err := os.ReadFile(c.path)
	if errors.Is(err, os.ErrNotExist) {
		return file, nil
	}
	if err != nil {
		return catalogFile{}, typed(CodeCatalogCorrupt, "load_catalog")
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil || file.SchemaVersion != 1 {
		return catalogFile{}, typed(CodeCatalogCorrupt, "load_catalog")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return catalogFile{}, typed(CodeCatalogCorrupt, "load_catalog")
	}
	return file, nil
}

func (c *Catalog) save(file catalogFile) error {
	if err := os.MkdirAll(filepath.Dir(c.path), 0o700); err != nil {
		return typed(CodeCatalogCorrupt, "save_catalog")
	}
	payload, err := json.Marshal(file)
	if err != nil {
		return typed(CodeCatalogCorrupt, "save_catalog")
	}
	temporary, err := os.CreateTemp(filepath.Dir(c.path), ".catalog-*")
	if err != nil {
		return typed(CodeCatalogCorrupt, "save_catalog")
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return typed(CodeCatalogCorrupt, "save_catalog")
	}
	if _, err := temporary.Write(payload); err != nil {
		_ = temporary.Close()
		return typed(CodeCatalogCorrupt, "save_catalog")
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return typed(CodeCatalogCorrupt, "save_catalog")
	}
	if err := temporary.Close(); err != nil {
		return typed(CodeCatalogCorrupt, "save_catalog")
	}
	if err := os.Rename(temporaryName, c.path); err != nil {
		return typed(CodeCatalogCorrupt, "save_catalog")
	}
	directory, err := os.Open(filepath.Dir(c.path))
	if err != nil {
		return typed(CodeCatalogCorrupt, "save_catalog")
	}
	defer directory.Close()
	if err := directory.Sync(); err != nil {
		return typed(CodeCatalogCorrupt, "save_catalog")
	}
	return nil
}

func validateLease(lease Lease) error {
	if lease.SchemaVersion != 1 || lease.Handle == "" || lease.Generation == 0 || lease.State != LeaseActive ||
		lease.Identity.RepositoryRoot == "" || lease.Identity.WorktreePath == "" || lease.Identity.HeadCommit == "" ||
		lease.Binding.Provider == "" || lease.Binding.ProviderVersion == "" || lease.Binding.ResourceID == "" || lease.Binding.OwnershipNonce == "" ||
		lease.ExpiresAt.IsZero() || len(lease.Allowed) == 0 {
		return typed(CodeInvalidRequest, "attach")
	}
	known := map[Capability]bool{CapabilityFingerprint: true, CapabilityNamedMigration: true, CapabilityFinalize: true}
	seen := make(map[Capability]bool, len(lease.Allowed))
	for _, capability := range lease.Allowed {
		if !known[capability] || seen[capability] {
			return typed(CodeInvalidRequest, "attach")
		}
		seen[capability] = true
	}
	return nil
}

func typed(code ErrorCode, operation string) *Error { return &Error{Code: code, Operation: operation} }
