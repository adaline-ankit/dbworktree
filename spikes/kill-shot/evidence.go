package killshot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

type Artifact struct {
	Name      string
	MediaType string
	Content   []byte
}

type RepositoryEvidence struct {
	HeadCommit       string   `json:"headCommit"`
	DirtyDigest      string   `json:"dirtyDigest"`
	MigrationDigests []string `json:"migrationDigests"`
}

type ProviderEvidence struct {
	Name              string `json:"name"`
	Version           string `json:"version"`
	BeforeFingerprint string `json:"beforeFingerprint"`
	AfterFingerprint  string `json:"afterFingerprint"`
}

type EvidenceInput struct {
	LeaseHandle     string
	LeaseGeneration uint64
	Repository      RepositoryEvidence
	Provider        ProviderEvidence
	Limitations     []string
	Artifacts       []Artifact
}

type Occurrence struct {
	FinalizedAt time.Time `json:"finalizedAt"`
	TraceID     string    `json:"traceId,omitempty"`
}

type artifactReference struct {
	Name      string `json:"name"`
	MediaType string `json:"mediaType"`
	SHA256    string `json:"sha256"`
	Bytes     int    `json:"bytes"`
}

type subjectManifest struct {
	SchemaVersion   int                 `json:"schemaVersion"`
	LeaseHandle     string              `json:"leaseHandle"`
	LeaseGeneration uint64              `json:"leaseGeneration"`
	Repository      RepositoryEvidence  `json:"repository"`
	Provider        ProviderEvidence    `json:"provider"`
	Artifacts       []artifactReference `json:"artifacts"`
	Limitations     []string            `json:"limitations"`
}

type runEnvelope struct {
	SchemaVersion int        `json:"schemaVersion"`
	SubjectRoot   string     `json:"subjectRoot"`
	Occurrence    Occurrence `json:"occurrence"`
}

type EvidenceBundle struct {
	SubjectRoot  string
	SubjectJSON  []byte
	EnvelopeJSON []byte
	Artifacts    map[string][]byte
}

func FinalizeEvidence(input EvidenceInput, occurrence Occurrence) (EvidenceBundle, error) {
	if input.LeaseHandle == "" || input.LeaseGeneration == 0 || input.Repository.HeadCommit == "" || input.Provider.Name == "" {
		return EvidenceBundle{}, typed(CodeInvalidRequest, "finalize_evidence")
	}
	migrations := append([]string(nil), input.Repository.MigrationDigests...)
	slices.Sort(migrations)
	input.Repository.MigrationDigests = migrations
	limitations := append([]string(nil), input.Limitations...)
	slices.Sort(limitations)
	references := make([]artifactReference, 0, len(input.Artifacts))
	contents := make(map[string][]byte, len(input.Artifacts))
	for _, artifact := range input.Artifacts {
		if artifact.Name == "" || artifact.MediaType == "" {
			return EvidenceBundle{}, typed(CodeInvalidRequest, "finalize_evidence")
		}
		if _, duplicate := contents[artifact.Name]; duplicate {
			return EvidenceBundle{}, typed(CodeInvalidRequest, "finalize_evidence")
		}
		copied := append([]byte(nil), artifact.Content...)
		contents[artifact.Name] = copied
		references = append(references, artifactReference{Name: artifact.Name, MediaType: artifact.MediaType, SHA256: digest(copied), Bytes: len(copied)})
	}
	slices.SortFunc(references, func(a, b artifactReference) int {
		if a.Name < b.Name {
			return -1
		}
		if a.Name > b.Name {
			return 1
		}
		return 0
	})
	subject := subjectManifest{SchemaVersion: 1, LeaseHandle: input.LeaseHandle, LeaseGeneration: input.LeaseGeneration, Repository: input.Repository, Provider: input.Provider, Artifacts: references, Limitations: limitations}
	subjectJSON, err := json.Marshal(subject)
	if err != nil {
		return EvidenceBundle{}, typed(CodeInvalidRequest, "finalize_evidence")
	}
	root := digest(subjectJSON)
	envelopeJSON, err := json.Marshal(runEnvelope{SchemaVersion: 1, SubjectRoot: root, Occurrence: occurrence})
	if err != nil {
		return EvidenceBundle{}, typed(CodeInvalidRequest, "finalize_evidence")
	}
	return EvidenceBundle{SubjectRoot: root, SubjectJSON: subjectJSON, EnvelopeJSON: envelopeJSON, Artifacts: contents}, nil
}

func VerifyEvidence(expectedRoot string, subjectJSON []byte, artifacts map[string][]byte) error {
	if digest(subjectJSON) != expectedRoot {
		return errors.New("subject root mismatch")
	}
	var subject subjectManifest
	if err := json.Unmarshal(subjectJSON, &subject); err != nil || subject.SchemaVersion != 1 {
		return errors.New("invalid subject manifest")
	}
	if len(subject.Artifacts) != len(artifacts) {
		return errors.New("artifact set mismatch")
	}
	for _, reference := range subject.Artifacts {
		content, ok := artifacts[reference.Name]
		if !ok || len(content) != reference.Bytes || digest(content) != reference.SHA256 {
			return fmt.Errorf("artifact verification failed: %s", reference.Name)
		}
	}
	return nil
}

func digest(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}
