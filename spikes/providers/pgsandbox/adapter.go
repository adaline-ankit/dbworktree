package pgsandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"strings"
	"time"
)

const (
	clientRequestIDLabel = "clientRequestId"
	ownershipNonceLabel  = "ownershipNonce"
)

var pinnedCapabilities = map[Capability]bool{
	CapabilityFreshCreate:          true,
	CapabilityList:                 true,
	CapabilityConnectionResolution: true,
	CapabilitySchemaDigest:         true,
	CapabilityOwnedDelete:          true,
}

// Adapter invokes the external PGSandbox binary without a shell.
type Adapter struct {
	config Config
	runner Runner
}

func New(config Config, runner Runner) *Adapter {
	if config.ExpectedVersion == "" {
		config.ExpectedVersion = PinnedVersion
	}
	if config.MaxOutputBytes <= 0 {
		config.MaxOutputBytes = defaultOutputLimit
	}
	if runner == nil {
		runner = ExecRunner{}
	}
	return &Adapter{config: config, runner: runner}
}

func (a *Adapter) Probe(ctx context.Context, required ...Capability) (ProviderInfo, error) {
	if strings.TrimSpace(a.config.Binary) == "" {
		return ProviderInfo{}, typed(CodeInvalidRequest, "probe")
	}
	result, err := a.runner.Run(ctx, Command{
		Name: a.config.Binary, Args: []string{"--version"}, MaxOutputBytes: a.config.MaxOutputBytes,
	})
	if err != nil {
		return ProviderInfo{}, commandError(ctx, "probe", err)
	}
	if result.ExitCode != 0 {
		return ProviderInfo{}, typed(CodeSubprocessFailure, "probe")
	}
	version := strings.TrimSpace(string(result.Stdout))
	if version != a.config.ExpectedVersion || version != PinnedVersion {
		return ProviderInfo{}, typed(CodeIncompatibleVersion, "probe")
	}
	for _, capability := range required {
		if !pinnedCapabilities[capability] {
			return ProviderInfo{}, typed(CodeCapabilityUnavailable, "probe")
		}
	}
	capabilities := make(map[Capability]bool, len(pinnedCapabilities))
	for capability, supported := range pinnedCapabilities {
		capabilities[capability] = supported
	}
	return ProviderInfo{
		Version:               version,
		Contract:              "pgsandbox-cli/v" + version,
		EnvelopeSchemaVersion: "",
		Capabilities:          capabilities,
		CompatibilityGaps: []string{
			"PGSandbox v0.5.0 tool envelopes do not declare a schemaVersion; compatibility depends on the exact binary pin and strict golden response schemas",
		},
	}, nil
}

func (a *Adapter) Create(ctx context.Context, request CreateRequest) (CreateOutcome, error) {
	if err := validateCreateRequest(request); err != nil {
		return CreateOutcome{}, err
	}
	input := createInput{
		PostgresVersion: request.PostgresVersion,
		NameHint:        request.NameHint,
		TTLMinutes:      request.TTLMinutes,
		Owner:           request.Owner,
		Labels: map[string]string{
			clientRequestIDLabel: request.RequestID,
			ownershipNonceLabel:  request.OwnershipNonce,
		},
		Extensions: request.Extensions,
	}
	var output createOutput
	err := a.invoke(ctx, "create_database", input, &output)
	if err == nil {
		workspace, mapErr := output.workspace(request.Owner, input.Labels)
		if mapErr != nil {
			return a.recoverCreate(ctx, request)
		}
		return CreateOutcome{Status: CreateStatusCreated, Workspace: workspace, MatchCount: 1}, nil
	}

	var providerErr *Error
	if errors.As(err, &providerErr) {
		if providerErr.Code == CodeProviderRejected ||
			(providerErr.Code == CodeSubprocessFailure && !providerErr.Ambiguous) ||
			providerErr.Code == CodeInvalidRequest || providerErr.Code == CodeIncompatibleVersion || providerErr.Code == CodeCapabilityUnavailable {
			return CreateOutcome{}, err
		}
		if providerErr.Code == CodeUnknownSchema || providerErr.Code == CodeMalformedResponse {
			return CreateOutcome{Status: CreateStatusQuarantined}, err
		}
	}
	if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return CreateOutcome{Status: CreateStatusQuarantined}, typed(CodeCanceled, "create_database")
	}
	return a.recoverCreate(ctx, request)
}

func (a *Adapter) recoverCreate(ctx context.Context, request CreateRequest) (CreateOutcome, error) {
	listed, err := a.List(ctx, ListRequest{Owner: request.Owner, IncludeExpired: true, AllVersions: true})
	if err != nil {
		var providerErr *Error
		if errors.As(err, &providerErr) && (providerErr.Code == CodeUnknownSchema || providerErr.Code == CodeMalformedResponse) {
			return CreateOutcome{Status: CreateStatusQuarantined}, err
		}
		return CreateOutcome{Status: CreateStatusQuarantined}, typed(CodeAmbiguousCreate, "create_database")
	}
	if listed.Truncated || listed.Failures != 0 {
		return CreateOutcome{Status: CreateStatusQuarantined}, typed(CodeAmbiguousCreate, "create_database")
	}
	matches := make([]Workspace, 0, 1)
	for _, workspace := range listed.Workspaces {
		if workspace.Labels[clientRequestIDLabel] == request.RequestID &&
			workspace.Labels[ownershipNonceLabel] == request.OwnershipNonce {
			matches = append(matches, workspace)
		}
	}
	if len(matches) != 1 {
		return CreateOutcome{Status: CreateStatusQuarantined, MatchCount: len(matches)}, typed(CodeAmbiguousCreate, "create_database")
	}
	return CreateOutcome{Status: CreateStatusRediscovered, Workspace: matches[0], MatchCount: 1}, nil
}

func (a *Adapter) List(ctx context.Context, request ListRequest) (ListResult, error) {
	var output listOutput
	err := a.invoke(ctx, "list_databases", listInput{
		IncludeAllVersions: request.AllVersions,
		IncludeExpired:     request.IncludeExpired,
		Owner:              request.Owner,
	}, &output)
	if err != nil {
		return ListResult{}, err
	}
	if (request.AllVersions && output.Scope != "allVersions") ||
		(!request.AllVersions && output.Scope != "profile") ||
		output.Profiles == nil || output.Databases == nil {
		return ListResult{}, typed(CodeUnknownSchema, "list_databases")
	}
	workspaces := make([]Workspace, 0, len(output.Databases))
	for _, database := range output.Databases {
		workspace, err := database.workspace()
		if err != nil {
			return ListResult{}, err
		}
		workspaces = append(workspaces, workspace)
	}
	return ListResult{Workspaces: workspaces, Truncated: output.Truncated, Failures: len(output.Failures)}, nil
}

func (a *Adapter) ResolveConnection(ctx context.Context, databaseID string) (ConnectionAuthority, error) {
	if strings.TrimSpace(databaseID) == "" {
		return ConnectionAuthority{}, typed(CodeInvalidRequest, "get_connection_string")
	}
	var output connectionOutput
	if err := a.invoke(ctx, "get_connection_string", connectionInput{DatabaseID: databaseID, IncludeCredentials: true}, &output); err != nil {
		return ConnectionAuthority{}, err
	}
	if output.DatabaseID != databaseID || output.ConnectionString == "" || output.ConnectionStrings.Direct != output.ConnectionString {
		return ConnectionAuthority{}, typed(CodeUnknownSchema, "get_connection_string")
	}
	return ConnectionAuthority{databaseID: databaseID, direct: output.ConnectionString}, nil
}

func (a *Adapter) SchemaDigest(ctx context.Context, databaseID string) (SchemaDigest, error) {
	if strings.TrimSpace(databaseID) == "" {
		return SchemaDigest{}, typed(CodeInvalidRequest, "schema_digest")
	}
	var output schemaDigestOutput
	if err := a.invoke(ctx, "schema_digest", databaseInput{DatabaseID: databaseID}, &output); err != nil {
		return SchemaDigest{}, err
	}
	if output.DatabaseID != databaseID || output.DigestVersion <= 0 || output.Checksum == "" {
		return SchemaDigest{}, typed(CodeUnknownSchema, "schema_digest")
	}
	return SchemaDigest(output), nil
}

func (a *Adapter) Delete(ctx context.Context, databaseID string) (DeleteResult, error) {
	if strings.TrimSpace(databaseID) == "" {
		return DeleteResult{}, typed(CodeInvalidRequest, "delete_database")
	}
	var output deleteOutput
	if err := a.invoke(ctx, "delete_database", databaseInput{DatabaseID: databaseID}, &output); err != nil {
		return DeleteResult{}, err
	}
	if output.DatabaseID != databaseID {
		return DeleteResult{}, typed(CodeUnknownSchema, "delete_database")
	}
	return DeleteResult(output), nil
}

func (a *Adapter) invoke(ctx context.Context, tool string, input, output any) error {
	encoded, err := json.Marshal(input)
	if err != nil {
		return typed(CodeInvalidRequest, tool)
	}
	result, err := a.runner.Run(ctx, Command{
		Name:           a.config.Binary,
		Args:           []string{"tool", tool, "--input", string(encoded)},
		MaxOutputBytes: a.config.MaxOutputBytes,
	})
	if err != nil {
		return commandError(ctx, tool, err)
	}
	if len(result.Stdout) == 0 {
		return &Error{Code: CodeSubprocessFailure, Operation: tool, Ambiguous: true}
	}
	if err := decodeEnvelope(tool, result.Stdout, output); err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return &Error{Code: CodeSubprocessFailure, Operation: tool, Ambiguous: true}
	}
	return nil
}

type envelopeError struct {
	Code     string  `json:"code"`
	Category string  `json:"category"`
	Message  string  `json:"message"`
	Hint     *string `json:"hint,omitempty"`
	SQLState *string `json:"sqlstate,omitempty"`
}

func decodeEnvelope(operation string, payload []byte, output any) error {
	var fields struct {
		OK            json.RawMessage `json:"ok"`
		Summary       json.RawMessage `json:"summary"`
		Warnings      json.RawMessage `json:"warnings"`
		Errors        json.RawMessage `json:"errors"`
		DetailHandles json.RawMessage `json:"detailHandles"`
		Result        json.RawMessage `json:"result"`
	}
	if err := strictDecode(payload, &fields); err != nil {
		if strings.Contains(err.Error(), "unknown field") {
			return typed(CodeUnknownSchema, operation)
		}
		return typed(CodeMalformedResponse, operation)
	}
	for _, required := range []json.RawMessage{fields.OK, fields.Summary, fields.Warnings, fields.Errors, fields.DetailHandles} {
		if len(required) == 0 || bytes.Equal(bytes.TrimSpace(required), []byte("null")) {
			return typed(CodeUnknownSchema, operation)
		}
	}
	var ok bool
	var summary string
	var warnings []string
	var providerErrors []envelopeError
	var detailHandles []json.RawMessage
	if strictDecode(fields.OK, &ok) != nil ||
		strictDecode(fields.Summary, &summary) != nil ||
		strictDecode(fields.Warnings, &warnings) != nil ||
		strictDecode(fields.Errors, &providerErrors) != nil ||
		strictDecode(fields.DetailHandles, &detailHandles) != nil {
		return typed(CodeUnknownSchema, operation)
	}
	if !ok {
		providerErr := &Error{Code: CodeProviderRejected, Operation: operation}
		if len(providerErrors) > 0 {
			providerErr.ProviderCode = providerErrors[0].Code
			providerErr.Category = providerErrors[0].Category
		}
		return providerErr
	}
	if len(fields.Result) == 0 || bytes.Equal(bytes.TrimSpace(fields.Result), []byte("null")) {
		return typed(CodeUnknownSchema, operation)
	}
	if err := strictDecode(fields.Result, output); err != nil {
		if strings.Contains(err.Error(), "unknown field") {
			return typed(CodeUnknownSchema, operation)
		}
		return typed(CodeMalformedResponse, operation)
	}
	return nil
}

func strictDecode(payload []byte, destination any) error {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values")
		}
		return err
	}
	return nil
}

func validateCreateRequest(request CreateRequest) error {
	if strings.TrimSpace(request.RequestID) == "" || strings.TrimSpace(request.OwnershipNonce) == "" ||
		strings.TrimSpace(request.Owner) == "" || request.TTLMinutes <= 0 {
		return typed(CodeInvalidRequest, "create_database")
	}
	return nil
}

func commandError(ctx context.Context, operation string, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return &Error{Code: CodeCanceled, Operation: operation, Ambiguous: true}
	}
	return &Error{Code: CodeSubprocessFailure, Operation: operation, Ambiguous: errors.Is(err, ErrResponseLost) || errors.Is(err, ErrOutputLimit)}
}

func typed(code ErrorCode, operation string) *Error {
	return &Error{Code: code, Operation: operation}
}

type createInput struct {
	PostgresVersion string            `json:"postgresVersion,omitempty"`
	NameHint        string            `json:"nameHint,omitempty"`
	TTLMinutes      int               `json:"ttlMinutes"`
	Owner           string            `json:"owner"`
	Labels          map[string]string `json:"labels"`
	Extensions      []string          `json:"extensions,omitempty"`
}

type connectionVariants struct {
	Direct         string  `json:"direct"`
	LocalContainer *string `json:"localContainer,omitempty"`
}

type connectionUsage struct {
	Direct         string  `json:"direct"`
	LocalContainer *string `json:"localContainer,omitempty"`
}

type createOutput struct {
	DatabaseID                string             `json:"databaseId"`
	Profile                   string             `json:"profile"`
	ResolvedProfile           string             `json:"resolvedProfile"`
	ResolvedPostgresVersion   string             `json:"resolvedPostgresVersion"`
	DatabaseName              string             `json:"databaseName"`
	RoleName                  string             `json:"roleName"`
	ExpiresAt                 time.Time          `json:"expiresAt"`
	ConnectionStringRedacted  string             `json:"connectionStringRedacted"`
	ConnectionStringsRedacted connectionVariants `json:"connectionStringsRedacted"`
	ConnectionUsage           connectionUsage    `json:"connectionUsage"`
	InstalledExtensions       []string           `json:"installedExtensions"`
}

func (output createOutput) workspace(owner string, labels map[string]string) (Workspace, error) {
	if output.DatabaseID == "" || output.Profile == "" || output.ResolvedProfile == "" ||
		output.DatabaseName == "" || output.RoleName == "" || output.ResolvedPostgresVersion == "" ||
		output.ConnectionStringRedacted == "" || output.ConnectionStringsRedacted.Direct == "" || output.ConnectionUsage.Direct == "" {
		return Workspace{}, typed(CodeUnknownSchema, "create_database")
	}
	return Workspace{
		DatabaseID: output.DatabaseID, Profile: output.Profile, PostgresVersion: output.ResolvedPostgresVersion,
		DatabaseName: output.DatabaseName, RoleName: output.RoleName, Owner: owner, Labels: cloneLabels(labels), ExpiresAt: output.ExpiresAt,
	}, nil
}

type listInput struct {
	IncludeAllVersions bool   `json:"includeAllVersions"`
	IncludeExpired     bool   `json:"includeExpired"`
	Owner              string `json:"owner,omitempty"`
}

type listOutput struct {
	Scope     string           `json:"scope"`
	Profiles  []string         `json:"profiles"`
	Databases []databaseOutput `json:"databases"`
	Truncated bool             `json:"truncated"`
	Failures  []listFailure    `json:"failures"`
}

type listFailure struct {
	Profile  string `json:"profile"`
	Category string `json:"category"`
	Message  string `json:"message"`
}

type databaseOutput struct {
	DatabaseID       string                     `json:"databaseId"`
	Profile          string                     `json:"profile"`
	DatabaseName     string                     `json:"databaseName"`
	RoleName         string                     `json:"roleName"`
	Owner            *string                    `json:"owner"`
	Purpose          *string                    `json:"purpose"`
	Labels           map[string]json.RawMessage `json:"labels"`
	CreatedAt        time.Time                  `json:"createdAt"`
	ExpiresAt        time.Time                  `json:"expiresAt"`
	DeletedAt        *time.Time                 `json:"deletedAt"`
	Expired          bool                       `json:"expired"`
	TTLStatus        string                     `json:"ttlStatus"`
	ExpiresInSeconds int64                      `json:"expiresInSeconds"`
}

func (output databaseOutput) workspace() (Workspace, error) {
	if output.DatabaseID == "" || output.Profile == "" || output.DatabaseName == "" || output.RoleName == "" || output.Labels == nil {
		return Workspace{}, typed(CodeUnknownSchema, "list_databases")
	}
	owner := ""
	if output.Owner != nil {
		owner = *output.Owner
	}
	labels := make(map[string]string, len(output.Labels))
	for key, raw := range output.Labels {
		var value string
		if json.Unmarshal(raw, &value) != nil {
			return Workspace{}, typed(CodeUnknownSchema, "list_databases")
		}
		labels[key] = value
	}
	return Workspace{
		DatabaseID: output.DatabaseID, Profile: output.Profile, DatabaseName: output.DatabaseName,
		RoleName: output.RoleName, Owner: owner, Labels: labels, ExpiresAt: output.ExpiresAt,
	}, nil
}

type connectionInput struct {
	DatabaseID         string `json:"databaseId"`
	IncludeCredentials bool   `json:"includeCredentials"`
}

type connectionOutput struct {
	DatabaseID                string             `json:"databaseId"`
	DatabaseName              string             `json:"databaseName"`
	ExpiresAt                 time.Time          `json:"expiresAt"`
	ConnectionString          string             `json:"connectionString"`
	ConnectionStrings         connectionVariants `json:"connectionStrings"`
	ConnectionStringRedacted  string             `json:"connectionStringRedacted"`
	ConnectionStringsRedacted connectionVariants `json:"connectionStringsRedacted"`
	ConnectionUsage           connectionUsage    `json:"connectionUsage"`
}

type databaseInput struct {
	DatabaseID string `json:"databaseId"`
}

type schemaDigestOutput SchemaDigest

func (output *schemaDigestOutput) UnmarshalJSON(payload []byte) error {
	type wire struct {
		DatabaseID      string            `json:"databaseId"`
		DatabaseName    string            `json:"databaseName"`
		DigestVersion   int               `json:"digestVersion"`
		Checksum        string            `json:"checksum"`
		RelationCounts  RelationCounts    `json:"relationCounts"`
		ColumnCount     int               `json:"columnCount"`
		ConstraintCount int               `json:"constraintCount"`
		IndexCount      int               `json:"indexCount"`
		ExtensionCount  int               `json:"extensionCount"`
		Tables          []DigestTable     `json:"tables"`
		Extensions      []DigestExtension `json:"extensions"`
	}
	var decoded wire
	if err := strictDecode(payload, &decoded); err != nil {
		return err
	}
	*output = schemaDigestOutput(SchemaDigest(decoded))
	return nil
}

type deleteOutput DeleteResult

func (output *deleteOutput) UnmarshalJSON(payload []byte) error {
	var decoded struct {
		DatabaseID   string `json:"databaseId"`
		DatabaseName string `json:"databaseName"`
		Deleted      bool   `json:"deleted"`
	}
	if err := strictDecode(payload, &decoded); err != nil {
		return err
	}
	*output = deleteOutput(DeleteResult(decoded))
	return nil
}

func cloneLabels(labels map[string]string) map[string]string {
	return maps.Clone(labels)
}
