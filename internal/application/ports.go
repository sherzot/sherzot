package application

import (
	"context"
	"github.com/sherzot/sherzot/internal/domain"
)

// RepositorySource has no mutation capability.
type RepositorySource interface {
	ListPublicRepositories(context.Context) ([]domain.Repository, error)
}

// Renderer produces only candidate README and SVG bytes; it cannot publish.
type Renderer interface {
	Render(context.Context, []byte, domain.Snapshot) ([]Artifact, error)
}

// SnapshotStore encodes and reads the versioned candidate snapshot.
// No previous inventory is reused as a discovery source.
type SnapshotStore interface {
	Encode(context.Context, domain.Snapshot) ([]byte, error)
	Load(context.Context, []byte) (domain.Snapshot, error)
}

// Stage is the isolated filesystem boundary. Validate never writes.
type Stage interface {
	Write(context.Context, string, Candidate) error
	Validate(context.Context, string, Candidate) error
}
