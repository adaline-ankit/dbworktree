// Package killshotmcp exposes the U9 spike through four narrow, lease-scoped
// tools. Durable state lives behind Service, never in the MCP session.
package killshotmcp

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const SchemaVersion = 1

type AttachInput struct {
	RepositoryRoot string `json:"repositoryRoot" jsonschema:"canonical repository root"`
	WorktreePath   string `json:"worktreePath" jsonschema:"canonical Git worktree path"`
	HeadCommit     string `json:"headCommit" jsonschema:"current Git HEAD commit"`
	DirtyDigest    string `json:"dirtyDigest" jsonschema:"digest of the dirty worktree state"`
}

type AttachOutput struct {
	SchemaVersion int        `json:"schemaVersion"`
	LeaseHandle   string     `json:"leaseHandle"`
	Generation    uint64     `json:"generation"`
	State         string     `json:"state"`
	Resumed       bool       `json:"resumed"`
	Error         *ToolError `json:"error,omitempty"`
}

type StatusInput struct {
	LeaseHandle string `json:"leaseHandle" jsonschema:"opaque task lease handle"`
}

type StatusOutput struct {
	SchemaVersion int        `json:"schemaVersion"`
	LeaseHandle   string     `json:"leaseHandle"`
	Generation    uint64     `json:"generation"`
	State         string     `json:"state"`
	ExpiresAt     string     `json:"expiresAt,omitempty"`
	Capabilities  []string   `json:"capabilities,omitempty"`
	Fingerprint   string     `json:"fingerprint,omitempty"`
	Error         *ToolError `json:"error,omitempty"`
}

type RunMigrationInput struct {
	LeaseHandle        string `json:"leaseHandle" jsonschema:"opaque task lease handle"`
	ExpectedGeneration uint64 `json:"expectedGeneration" jsonschema:"lease generation used to reject stale writes"`
}

type RunMigrationOutput struct {
	SchemaVersion    int        `json:"schemaVersion"`
	LeaseHandle      string     `json:"leaseHandle"`
	Generation       uint64     `json:"generation"`
	ExitCode         int        `json:"exitCode"`
	AfterFingerprint string     `json:"afterFingerprint"`
	EvidenceID       string     `json:"evidenceId,omitempty"`
	Error            *ToolError `json:"error,omitempty"`
}

type FinalizeInput struct {
	LeaseHandle        string `json:"leaseHandle" jsonschema:"opaque task lease handle"`
	ExpectedGeneration uint64 `json:"expectedGeneration" jsonschema:"lease generation used to reject stale finalization"`
}

type FinalizeOutput struct {
	SchemaVersion    int        `json:"schemaVersion"`
	LeaseHandle      string     `json:"leaseHandle"`
	Generation       uint64     `json:"generation"`
	SubjectRoot      string     `json:"subjectRoot"`
	EvidenceComplete bool       `json:"evidenceComplete"`
	Limitations      []string   `json:"limitations,omitempty"`
	Error            *ToolError `json:"error,omitempty"`
}

type ToolError struct {
	Code string `json:"code"`
}

type Service interface {
	Attach(context.Context, AttachInput) (AttachOutput, error)
	Status(context.Context, StatusInput) (StatusOutput, error)
	RunMigration(context.Context, RunMigrationInput) (RunMigrationOutput, error)
	Finalize(context.Context, FinalizeInput) (FinalizeOutput, error)
}

func NewServer(service Service) *mcp.Server {
	if service == nil {
		panic("kill-shot MCP service is nil")
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "dbworktree-kill-shot", Version: "0.0.0-u9"}, &mcp.ServerOptions{
		Instructions: "Experimental U9 server. All operations are routed by opaque lease handle; database credentials are never returned.",
	})
	closed := false
	readOnly := true

	mcp.AddTool(server, &mcp.Tool{
		Name: "workspace_attach", Title: "Attach task workspace",
		Description: "Create or resume the durable database lease for an exact Git worktree state. Returns only an opaque lease handle.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: true, OpenWorldHint: &closed, DestructiveHint: &closed},
	}, safeHandler(service.Attach, func(code string) AttachOutput {
		return AttachOutput{SchemaVersion: SchemaVersion, Error: &ToolError{Code: code}}
	}))
	mcp.AddTool(server, &mcp.Tool{
		Name: "lease_status", Title: "Inspect task lease",
		Description: "Inspect state, generation, capabilities, expiry, and schema fingerprint for one opaque lease.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: readOnly, IdempotentHint: true, OpenWorldHint: &closed, DestructiveHint: &closed},
	}, safeHandler(service.Status, func(code string) StatusOutput {
		return StatusOutput{SchemaVersion: SchemaVersion, Error: &ToolError{Code: code}}
	}))
	mcp.AddTool(server, &mcp.Tool{
		Name: "migration_run", Title: "Run named migration",
		Description: "Run the single pre-approved repository migration named by broker configuration against the lease-bound disposable workspace; arbitrary command names and database routing are not accepted.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: false, OpenWorldHint: &closed},
	}, safeHandler(service.RunMigration, func(code string) RunMigrationOutput {
		return RunMigrationOutput{SchemaVersion: SchemaVersion, Error: &ToolError{Code: code}}
	}))
	mcp.AddTool(server, &mcp.Tool{
		Name: "evidence_finalize", Title: "Finalize task evidence",
		Description: "Freeze the current lease generation and produce a deterministic evidence subject root plus explicit limitations.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: true, OpenWorldHint: &closed, DestructiveHint: &closed},
	}, safeHandler(service.Finalize, func(code string) FinalizeOutput {
		return FinalizeOutput{SchemaVersion: SchemaVersion, Error: &ToolError{Code: code}}
	}))
	return server
}

func safeHandler[Input, Output any](handler func(context.Context, Input) (Output, error), errorOutput func(string) Output) mcp.ToolHandlerFor[Input, Output] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, input Input) (*mcp.CallToolResult, Output, error) {
		output, err := handler(ctx, input)
		if err != nil {
			code := "internal_error"
			var safe interface{ SafeCode() string }
			if errors.As(err, &safe) && isSafeCode(safe.SafeCode()) {
				code = safe.SafeCode()
			}
			return &mcp.CallToolResult{IsError: true}, errorOutput(code), nil
		}
		return nil, output, nil
	}
}

func isSafeCode(code string) bool {
	if code == "" {
		return false
	}
	for _, character := range code {
		if (character < 'a' || character > 'z') && (character < '0' || character > '9') && character != '_' {
			return false
		}
	}
	return true
}
