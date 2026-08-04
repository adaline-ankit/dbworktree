package pgsandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type scriptedRunner struct {
	steps []scriptedStep
	calls []Command
}

type scriptedStep struct {
	stdout string
	stderr string
	exit   int
	err    error
}

func (r *scriptedRunner) Run(_ context.Context, command Command) (CommandResult, error) {
	r.calls = append(r.calls, command)
	if len(r.steps) == 0 {
		return CommandResult{}, errors.New("unexpected command")
	}
	step := r.steps[0]
	r.steps = r.steps[1:]
	return CommandResult{Stdout: []byte(step.stdout), Stderr: []byte(step.stderr), ExitCode: step.exit}, step.err
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join("..", "..", "..", "testdata", "providers", "pgsandbox", name)
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return string(contents)
}

func newTestAdapter(r Runner) *Adapter {
	return New(Config{Binary: "/opt/dbworktree/pgsandbox", ExpectedVersion: PinnedVersion}, r)
}

func testCreateRequest() CreateRequest {
	return CreateRequest{
		RequestID:       "request-123",
		OwnershipNonce:  "nonce-456",
		Owner:           "dbworktree",
		NameHint:        "task task-123",
		TTLMinutes:      60,
		PostgresVersion: "18",
		Extensions:      []string{"pgcrypto"},
	}
}

func TestProbePinsVersionAndCapabilities(t *testing.T) {
	runner := &scriptedRunner{steps: []scriptedStep{{stdout: "0.5.0\n"}}}
	info, err := newTestAdapter(runner).Probe(context.Background(), CapabilityFreshCreate, CapabilityConnectionResolution, CapabilitySchemaDigest, CapabilityOwnedDelete)
	if err != nil {
		t.Fatalf("Probe() error = %v", err)
	}
	if info.Version != "0.5.0" || info.Contract != "pgsandbox-cli/v0.5.0" {
		t.Fatalf("unexpected provider info: %#v", info)
	}
	if info.EnvelopeSchemaVersion != "" || len(info.CompatibilityGaps) != 1 {
		t.Fatalf("upstream envelope-version gap must remain explicit: %#v", info)
	}
	if len(runner.calls) != 1 || strings.Join(runner.calls[0].Args, " ") != "--version" {
		t.Fatalf("unexpected probe command: %#v", runner.calls)
	}
}

func TestProbeRejectsUnknownVersionAndCapability(t *testing.T) {
	t.Run("version", func(t *testing.T) {
		runner := &scriptedRunner{steps: []scriptedStep{{stdout: "0.6.0\n"}}}
		_, err := newTestAdapter(runner).Probe(context.Background())
		assertErrorCode(t, err, CodeIncompatibleVersion)
	})
	t.Run("capability", func(t *testing.T) {
		runner := &scriptedRunner{steps: []scriptedStep{{stdout: "0.5.0\n"}}}
		_, err := newTestAdapter(runner).Probe(context.Background(), Capability("snapshot-clone"))
		assertErrorCode(t, err, CodeCapabilityUnavailable)
	})
}

func TestCreateUsesStrictCredentialFreeContract(t *testing.T) {
	runner := &scriptedRunner{steps: []scriptedStep{{stdout: fixture(t, "create-success-v0.5.0.json")}}}
	outcome, err := newTestAdapter(runner).Create(context.Background(), testCreateRequest())
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if outcome.Status != CreateStatusCreated || outcome.Workspace.DatabaseID != "db-018f" || outcome.Workspace.Profile != "local-pg18" {
		t.Fatalf("unexpected create outcome: %#v", outcome)
	}
	serialized, _ := json.Marshal(runner.calls[0])
	if strings.Contains(string(serialized), "super-secret") || strings.Contains(string(serialized), "connectionString") {
		t.Fatalf("create command contains credential-bearing input: %s", serialized)
	}
	if got := strings.Join(runner.calls[0].Args[:2], " "); got != "tool create_database" {
		t.Fatalf("unexpected create command prefix %q", got)
	}
}

func TestUnknownAndMalformedSchemasFailClosed(t *testing.T) {
	for _, tc := range []struct {
		name    string
		fixture string
		code    ErrorCode
	}{
		{name: "unknown", fixture: "unknown-envelope-v0.6.0.json", code: CodeUnknownSchema},
		{name: "malformed", fixture: "malformed.json", code: CodeMalformedResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &scriptedRunner{steps: []scriptedStep{{stdout: fixture(t, tc.fixture)}}}
			_, err := newTestAdapter(runner).List(context.Background(), ListRequest{Owner: "dbworktree"})
			assertErrorCode(t, err, tc.code)
		})
	}
}

func TestListRejectsNonStringLabelsAndCreatePreservesSchemaError(t *testing.T) {
	payload := strings.Replace(fixture(t, "list-one-match-v0.5.0.json"), `"nonce-456"`, `42`, 1)
	direct := &scriptedRunner{steps: []scriptedStep{{stdout: payload}}}
	_, err := newTestAdapter(direct).List(context.Background(), ListRequest{Owner: "dbworktree", IncludeExpired: true, AllVersions: true})
	assertErrorCode(t, err, CodeUnknownSchema)

	recovery := &scriptedRunner{steps: []scriptedStep{{err: ErrResponseLost}, {stdout: payload}}}
	outcome, err := newTestAdapter(recovery).Create(context.Background(), testCreateRequest())
	assertErrorCode(t, err, CodeUnknownSchema)
	if outcome.Status != CreateStatusQuarantined {
		t.Fatalf("schema drift did not quarantine create: %#v", outcome)
	}
}

func TestConnectionAuthorityIsSecretSafeAndResolvedByOpaqueID(t *testing.T) {
	runner := &scriptedRunner{steps: []scriptedStep{{stdout: fixture(t, "connection-success-v0.5.0.json")}}}
	authority, err := newTestAdapter(runner).ResolveConnection(context.Background(), "db-018f")
	if err != nil {
		t.Fatalf("ResolveConnection() error = %v", err)
	}
	for _, rendered := range []string{fmt.Sprint(authority), fmt.Sprintf("%#v", authority)} {
		if strings.Contains(rendered, "super-secret-canary") {
			t.Fatalf("secret leaked through formatting: %s", rendered)
		}
	}
	if _, err := json.Marshal(authority); err == nil {
		t.Fatal("connection authority must refuse JSON serialization")
	}
	var revealed string
	if err := authority.WithDirect(func(value string) error { revealed = value; return nil }); err != nil {
		t.Fatalf("WithDirect() error = %v", err)
	}
	if !strings.Contains(revealed, "super-secret-canary") {
		t.Fatal("approved consumer did not receive connection authority")
	}
	callJSON, _ := json.Marshal(runner.calls[0])
	var input map[string]any
	if err := json.Unmarshal([]byte(runner.calls[0].Args[3]), &input); err != nil {
		t.Fatalf("connection request input is not JSON: %v", err)
	}
	if strings.Contains(string(callJSON), "super-secret-canary") || input["databaseId"] != "db-018f" || input["includeCredentials"] != true {
		t.Fatalf("connection request did not use opaque id safely: %s", callJSON)
	}
}

func TestLostCreateResponseRediscovery(t *testing.T) {
	runner := &scriptedRunner{steps: []scriptedStep{
		{err: ErrResponseLost},
		{stdout: fixture(t, "list-one-match-v0.5.0.json")},
	}}
	outcome, err := newTestAdapter(runner).Create(context.Background(), testCreateRequest())
	if err != nil {
		t.Fatalf("Create() recovery error = %v", err)
	}
	if outcome.Status != CreateStatusRediscovered || outcome.Workspace.DatabaseID != "db-018f" {
		t.Fatalf("unexpected recovery outcome: %#v", outcome)
	}
	if len(runner.calls) != 2 || strings.Join(runner.calls[1].Args[:2], " ") != "tool list_databases" {
		t.Fatalf("adapter did not rediscover after lost response: %#v", runner.calls)
	}
}

func TestLostCreateResponseQuarantinesZeroOrMultipleMatches(t *testing.T) {
	for _, tc := range []struct {
		name       string
		fixture    string
		matchCount int
	}{
		{name: "zero", fixture: "list-zero-match-v0.5.0.json", matchCount: 0},
		{name: "multiple", fixture: "list-multiple-match-v0.5.0.json", matchCount: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &scriptedRunner{steps: []scriptedStep{{err: ErrResponseLost}, {stdout: fixture(t, tc.fixture)}}}
			outcome, err := newTestAdapter(runner).Create(context.Background(), testCreateRequest())
			assertErrorCode(t, err, CodeAmbiguousCreate)
			if outcome.Status != CreateStatusQuarantined || outcome.MatchCount != tc.matchCount {
				t.Fatalf("unexpected quarantine outcome: %#v", outcome)
			}
		})
	}
}

func TestLostCreateResponseQuarantinesPartialListings(t *testing.T) {
	base := fixture(t, "list-one-match-v0.5.0.json")
	for _, test := range []struct {
		name    string
		payload string
	}{
		{name: "truncated", payload: strings.Replace(base, `"truncated": false`, `"truncated": true`, 1)},
		{name: "profile failure", payload: strings.Replace(base, `"truncated": false`, `"truncated": false, "failures": [{"profile":"local-pg18","category":"io","message":"unavailable"}]`, 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &scriptedRunner{steps: []scriptedStep{{err: ErrResponseLost}, {stdout: test.payload}}}
			outcome, err := newTestAdapter(runner).Create(context.Background(), testCreateRequest())
			assertErrorCode(t, err, CodeAmbiguousCreate)
			if outcome.Status != CreateStatusQuarantined {
				t.Fatalf("partial listing was accepted: %#v", outcome)
			}
		})
	}
}

func TestCreateDoesNotRecoverDeterministicSubprocessStartupFailure(t *testing.T) {
	runner := &scriptedRunner{steps: []scriptedStep{{err: errors.New("binary not found")}}}
	_, err := newTestAdapter(runner).Create(context.Background(), testCreateRequest())
	assertErrorCode(t, err, CodeSubprocessFailure)
	if len(runner.calls) != 1 {
		t.Fatalf("deterministic startup failure triggered recovery: calls=%d", len(runner.calls))
	}
}

func TestExecRunnerRejectsRelativeExecutableBeforeProcessCreation(t *testing.T) {
	_, err := (ExecRunner{}).Run(context.Background(), Command{Name: "pgsandbox"})
	if err == nil || !strings.Contains(err.Error(), "absolute path") {
		t.Fatalf("relative executable was not rejected: %v", err)
	}
}

func TestCreateQuarantinesUnknownProviderSchemaWithoutAcceptingRediscovery(t *testing.T) {
	runner := &scriptedRunner{steps: []scriptedStep{
		{stdout: fixture(t, "unknown-envelope-v0.6.0.json")},
		{stdout: fixture(t, "list-one-match-v0.5.0.json")},
	}}
	outcome, err := newTestAdapter(runner).Create(context.Background(), testCreateRequest())
	assertErrorCode(t, err, CodeUnknownSchema)
	if outcome.Status != CreateStatusQuarantined || len(runner.calls) != 1 {
		t.Fatalf("unknown schema was accepted through rediscovery: outcome=%#v calls=%d", outcome, len(runner.calls))
	}
}

func TestSchemaDigestAndDelete(t *testing.T) {
	runner := &scriptedRunner{steps: []scriptedStep{
		{stdout: fixture(t, "schema-digest-success-v0.5.0.json")},
		{stdout: fixture(t, "delete-success-v0.5.0.json")},
	}}
	adapter := newTestAdapter(runner)
	digest, err := adapter.SchemaDigest(context.Background(), "db-018f")
	if err != nil || digest.DigestVersion != 3 || digest.Checksum != "sha256:abc123" {
		t.Fatalf("SchemaDigest() = %#v, %v", digest, err)
	}
	deleted, err := adapter.Delete(context.Background(), "db-018f")
	if err != nil || !deleted.Deleted || deleted.DatabaseID != "db-018f" {
		t.Fatalf("Delete() = %#v, %v", deleted, err)
	}
}

func TestCancellationAndSubprocessFailureAreTypedAndSecretSafe(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code ErrorCode
	}{
		{name: "canceled", err: context.Canceled, code: CodeCanceled},
		{name: "subprocess", err: errors.New("opaque-authority-super-secret-canary"), code: CodeSubprocessFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &scriptedRunner{steps: []scriptedStep{{stderr: "super-secret-canary", err: tc.err}}}
			_, err := newTestAdapter(runner).List(context.Background(), ListRequest{Owner: "dbworktree"})
			assertErrorCode(t, err, tc.code)
			if strings.Contains(fmt.Sprint(err), "super-secret-canary") {
				t.Fatalf("typed error leaked subprocess material: %v", err)
			}
		})
	}
}

func assertErrorCode(t *testing.T, err error, want ErrorCode) {
	t.Helper()
	var providerErr *Error
	if !errors.As(err, &providerErr) {
		t.Fatalf("error %v is not a typed provider error", err)
	}
	if providerErr.Code != want {
		t.Fatalf("error code = %q, want %q (error: %v)", providerErr.Code, want, err)
	}
}
