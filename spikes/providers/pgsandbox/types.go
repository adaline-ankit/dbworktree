// Package pgsandbox is a disposable contract spike for PGSandbox v0.5.0.
// It intentionally models only the operations needed to falsify dbworktree's
// provider thesis. It is not the durable provider abstraction.
package pgsandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const (
	// PinnedVersion is the only PGSandbox binary version supported by this spike.
	PinnedVersion      = "0.5.0"
	defaultOutputLimit = 1 << 20
)

var (
	// ErrResponseLost simulates an external process whose side effect may have
	// completed but whose response was not observed by the caller.
	ErrResponseLost = errors.New("provider response lost")
	ErrOutputLimit  = errors.New("provider output exceeded limit")
)

type ErrorCode string

const (
	CodeInvalidRequest        ErrorCode = "invalid_request"
	CodeIncompatibleVersion   ErrorCode = "incompatible_version"
	CodeCapabilityUnavailable ErrorCode = "capability_unavailable"
	CodeMalformedResponse     ErrorCode = "malformed_response"
	CodeUnknownSchema         ErrorCode = "unknown_schema"
	CodeProviderRejected      ErrorCode = "provider_rejected"
	CodeSubprocessFailure     ErrorCode = "subprocess_failure"
	CodeCanceled              ErrorCode = "canceled"
	CodeAmbiguousCreate       ErrorCode = "ambiguous_create"
)

// Error contains only safe, stable metadata. Provider messages, stdout,
// stderr, and command arguments are deliberately excluded.
type Error struct {
	Code         ErrorCode
	Operation    string
	ProviderCode string
	Category     string
	Ambiguous    bool
}

func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.ProviderCode != "" {
		return fmt.Sprintf("pgsandbox %s failed: %s (%s)", e.Operation, e.Code, e.ProviderCode)
	}
	return fmt.Sprintf("pgsandbox %s failed: %s", e.Operation, e.Code)
}

func (e *Error) SafeCode() string {
	if e == nil {
		return ""
	}
	return string(e.Code)
}

type Capability string

const (
	CapabilityFreshCreate          Capability = "fresh-create"
	CapabilityList                 Capability = "list"
	CapabilityConnectionResolution Capability = "connection-resolution"
	CapabilitySchemaDigest         Capability = "schema-digest"
	CapabilityOwnedDelete          Capability = "owned-delete"
)

type ProviderInfo struct {
	Version               string
	Contract              string
	EnvelopeSchemaVersion string
	Capabilities          map[Capability]bool
	CompatibilityGaps     []string
}

type Config struct {
	Binary          string
	ExpectedVersion string
	MaxOutputBytes  int
}

type Command struct {
	Name           string
	Args           []string
	Stdin          []byte `json:"-"`
	MaxOutputBytes int
}

type CommandResult struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

type Runner interface {
	Run(ctx context.Context, command Command) (CommandResult, error)
}

type CreateRequest struct {
	RequestID       string
	OwnershipNonce  string
	Owner           string
	NameHint        string
	TTLMinutes      int
	PostgresVersion string
	Extensions      []string
}

type ListRequest struct {
	Owner          string
	IncludeExpired bool
	AllVersions    bool
}

type Workspace struct {
	DatabaseID      string
	Profile         string
	PostgresVersion string
	DatabaseName    string
	RoleName        string
	Owner           string
	Labels          map[string]string
	ExpiresAt       time.Time
}

type CreateStatus string

const (
	CreateStatusCreated      CreateStatus = "created"
	CreateStatusRediscovered CreateStatus = "rediscovered"
	CreateStatusQuarantined  CreateStatus = "quarantined"
)

type CreateOutcome struct {
	Status     CreateStatus
	Workspace  Workspace
	MatchCount int
}

type ListResult struct {
	Workspaces []Workspace
	Truncated  bool
	Failures   int
}

// ConnectionAuthority deliberately cannot be formatted or serialized into a
// credential-bearing value. WithDirect provides an explicit, short-lived use
// site for an approved child-process boundary.
type ConnectionAuthority struct {
	databaseID string
	direct     string
}

func (a ConnectionAuthority) String() string   { return "ConnectionAuthority(<redacted>)" }
func (a ConnectionAuthority) GoString() string { return "ConnectionAuthority(<redacted>)" }
func (a ConnectionAuthority) MarshalJSON() ([]byte, error) {
	return nil, errors.New("connection authority cannot be serialized")
}
func (a ConnectionAuthority) DatabaseID() string { return a.databaseID }
func (a ConnectionAuthority) WithDirect(consume func(string) error) error {
	if consume == nil {
		return &Error{Code: CodeInvalidRequest, Operation: "consume_connection"}
	}
	return consume(a.direct)
}

type SchemaDigest struct {
	DatabaseID      string
	DatabaseName    string
	DigestVersion   int
	Checksum        string
	RelationCounts  RelationCounts
	ColumnCount     int
	ConstraintCount int
	IndexCount      int
	ExtensionCount  int
	Tables          []DigestTable
	Extensions      []DigestExtension
}

type RelationCounts struct {
	Tables            int `json:"tables"`
	PartitionedTables int `json:"partitionedTables"`
	Views             int `json:"views"`
	MaterializedViews int `json:"materializedViews"`
	ForeignTables     int `json:"foreignTables"`
	Other             int `json:"other"`
}

type DigestTable struct {
	Schema             string             `json:"schema"`
	Name               string             `json:"name"`
	RelationKind       string             `json:"relationKind"`
	Columns            []DigestColumn     `json:"columns"`
	Constraints        []DigestConstraint `json:"constraints"`
	Indexes            []DigestIndex      `json:"indexes"`
	ViewDefinitionHash *string            `json:"viewDefinitionHash"`
}

type DigestColumn struct {
	Name                string  `json:"name"`
	DataType            string  `json:"dataType"`
	Nullable            bool    `json:"nullable"`
	DefaultExpression   *string `json:"defaultExpression"`
	GeneratedExpression *string `json:"generatedExpression"`
}

type DigestConstraint struct {
	Name           string  `json:"name"`
	ConstraintType string  `json:"constraintType"`
	DefinitionHash string  `json:"definitionHash"`
	UpdateAction   *string `json:"updateAction"`
	DeleteAction   *string `json:"deleteAction"`
}

type DigestIndex struct {
	Name           string `json:"name"`
	DefinitionHash string `json:"definitionHash"`
}

type DigestExtension struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type DeleteResult struct {
	DatabaseID   string
	DatabaseName string
	Deleted      bool
}

var _ fmt.Stringer = ConnectionAuthority{}
var _ fmt.GoStringer = ConnectionAuthority{}
var _ json.Marshaler = ConnectionAuthority{}
