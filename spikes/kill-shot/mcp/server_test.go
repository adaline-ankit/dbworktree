package killshotmcp

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type fakeService struct {
	attach AttachOutput
	err    error
}

type safeServiceError struct{}

func (safeServiceError) Error() string    { return "sensitive internal detail" }
func (safeServiceError) SafeCode() string { return "lease_stale_generation" }

type unsafeServiceError struct{}

func (unsafeServiceError) Error() string    { return "unsafe internal detail" }
func (unsafeServiceError) SafeCode() string { return "Lease-Stale" }

func (f *fakeService) Attach(context.Context, AttachInput) (AttachOutput, error) {
	return f.attach, f.err
}
func (f *fakeService) Status(context.Context, StatusInput) (StatusOutput, error) {
	return StatusOutput{SchemaVersion: 1, LeaseHandle: "lease_01", Generation: 1, State: "active"}, f.err
}
func (f *fakeService) RunMigration(context.Context, RunMigrationInput) (RunMigrationOutput, error) {
	return RunMigrationOutput{SchemaVersion: 1, LeaseHandle: "lease_01", Generation: 1, ExitCode: 0, AfterFingerprint: "sha256:after"}, f.err
}
func (f *fakeService) Finalize(context.Context, FinalizeInput) (FinalizeOutput, error) {
	return FinalizeOutput{SchemaVersion: 1, LeaseHandle: "lease_01", Generation: 1, SubjectRoot: "sha256:root", EvidenceComplete: true}, f.err
}

func TestServerNegotiates20260728AndExposesOnlyFourLeaseScopedTools(t *testing.T) {
	ctx := context.Background()
	service := &fakeService{attach: AttachOutput{SchemaVersion: 1, LeaseHandle: "lease_01", Generation: 1, State: "active", Resumed: false}}
	server := NewServer(service)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "kill-shot-test", Version: "0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer clientSession.Close()
	if got := clientSession.InitializeResult().ProtocolVersion; got != "2026-07-28" {
		t.Fatalf("protocol = %q", got)
	}

	var names []string
	for tool, err := range clientSession.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	want := []string{"evidence_finalize", "lease_status", "migration_run", "workspace_attach"}
	if !slices.Equal(names, want) {
		t.Fatalf("tools = %v, want %v", names, want)
	}

	result, err := clientSession.CallTool(ctx, &mcp.CallToolParams{Name: "workspace_attach", Arguments: map[string]any{
		"repositoryRoot": "/repo", "worktreePath": "/repo/task", "headCommit": "abc", "dirtyDigest": "sha256:clean",
	}})
	if err != nil || result.IsError {
		t.Fatalf("CallTool() result=%#v err=%v", result, err)
	}
	payload, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), "lease_01") || strings.Contains(strings.ToLower(string(payload)), "connection") {
		t.Fatalf("unsafe or incomplete structured result: %s", payload)
	}
}

func TestServerDoesNotPassServiceErrorsOrCredentialsToMCP(t *testing.T) {
	ctx := context.Background()
	service := &fakeService{err: errors.New("postgres://user:secret-canary@localhost/db")}
	server := NewServer(service)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "kill-shot-test", Version: "0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer clientSession.Close()
	result, err := clientSession.CallTool(ctx, &mcp.CallToolParams{Name: "lease_status", Arguments: map[string]any{"leaseHandle": "lease_01"}})
	payload, _ := json.Marshal(result)
	if err != nil || result == nil || !result.IsError || !strings.Contains(string(payload), `"code":"internal_error"`) || strings.Contains(string(payload), "secret-canary") || strings.Contains(string(payload), "postgres://") {
		t.Fatalf("service error escaped MCP boundary: result=%s err=%v", payload, err)
	}
}

func TestServerPreservesOnlyStableSafeErrorCode(t *testing.T) {
	ctx := context.Background()
	server := NewServer(&fakeService{err: safeServiceError{}})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "kill-shot-test", Version: "0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer clientSession.Close()
	result, err := clientSession.CallTool(ctx, &mcp.CallToolParams{Name: "lease_status", Arguments: map[string]any{"leaseHandle": "lease_01"}})
	payload, _ := json.Marshal(result)
	if err != nil || !result.IsError || !strings.Contains(string(payload), `"schemaVersion":1`) || !strings.Contains(string(payload), `"error":{"code":"lease_stale_generation"}`) || strings.Contains(string(payload), "sensitive internal detail") {
		t.Fatalf("stable safe code mapping failed: result=%s err=%v", payload, err)
	}
}

func TestServerNormalizesUnsafeSafeCode(t *testing.T) {
	ctx := context.Background()
	server := NewServer(&fakeService{err: unsafeServiceError{}})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "kill-shot-test", Version: "0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer clientSession.Close()
	result, err := clientSession.CallTool(ctx, &mcp.CallToolParams{Name: "lease_status", Arguments: map[string]any{"leaseHandle": "lease_01"}})
	payload, _ := json.Marshal(result)
	if err != nil || result == nil || !result.IsError || !strings.Contains(string(payload), `"schemaVersion":1`) || !strings.Contains(string(payload), `"error":{"code":"internal_error"}`) || strings.Contains(string(payload), "Lease-Stale") || strings.Contains(string(payload), "unsafe internal detail") {
		t.Fatalf("unsafe safe code escaped MCP boundary: result=%s err=%v", payload, err)
	}
}
