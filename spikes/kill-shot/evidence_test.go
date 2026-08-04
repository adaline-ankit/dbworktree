package killshot

import (
	"bytes"
	"testing"
	"time"
)

func TestEvidenceSubjectRootIsDeterministicAndIndependentlyVerifiable(t *testing.T) {
	input := EvidenceInput{
		LeaseID: "lease-record-01", LeaseGeneration: 3,
		Repository:  RepositoryEvidence{HeadCommit: "abc", DirtyDigest: "sha256:clean", MigrationDigests: []string{"sha256:m2", "sha256:m1"}},
		Provider:    ProviderEvidence{Name: "pgsandbox", Version: "0.5.0", BeforeFingerprint: "sha256:before", AfterFingerprint: "sha256:after"},
		Limitations: []string{"no row-level diff", "same-user shell is outside boundary"},
		Artifacts:   []Artifact{{Name: "migration.sql", MediaType: "application/sql", Content: []byte("create table t(id bigint);\n")}, {Name: "tests.txt", MediaType: "text/plain", Content: []byte("ok\n")}},
	}

	first, err := FinalizeEvidence(input, Occurrence{FinalizedAt: time.Unix(1, 0), TraceID: "trace-a"})
	if err != nil {
		t.Fatal(err)
	}
	input.Artifacts[0], input.Artifacts[1] = input.Artifacts[1], input.Artifacts[0]
	second, err := FinalizeEvidence(input, Occurrence{FinalizedAt: time.Unix(2, 0), TraceID: "trace-b"})
	if err != nil {
		t.Fatal(err)
	}
	if first.SubjectRoot != second.SubjectRoot || !bytes.Equal(first.SubjectJSON, second.SubjectJSON) {
		t.Fatalf("occurrence or input ordering changed subject identity: %s != %s", first.SubjectRoot, second.SubjectRoot)
	}
	if bytes.Equal(first.EnvelopeJSON, second.EnvelopeJSON) {
		t.Fatal("occurrence envelope should remain separate from deterministic subject")
	}
	if err := VerifyEvidence(first.SubjectRoot, first.SubjectJSON, first.Artifacts); err != nil {
		t.Fatalf("VerifyEvidence() error = %v", err)
	}
	if bytes.Contains(first.SubjectJSON, []byte("leaseHandle")) {
		t.Fatalf("evidence subject contains an agent capability handle: %s", first.SubjectJSON)
	}

	tampered := map[string][]byte{}
	for name, content := range first.Artifacts {
		tampered[name] = append([]byte(nil), content...)
	}
	tampered["migration.sql"][0] = 'X'
	if err := VerifyEvidence(first.SubjectRoot, first.SubjectJSON, tampered); err == nil {
		t.Fatal("tampered artifact verified")
	}
}
