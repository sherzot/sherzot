package application

import (
	"context"

	"github.com/sherzot/sherzot/internal/domain"
)

type EvidenceResult struct {
	Revision string
	Sources  []domain.PinnedSource
	Facts    []domain.Fact
	Reason   string
}
type SourceEvidence interface {
	RepositorySource
	ReserveFinalDiscovery()
	CanCollect() bool
	Collect(context.Context, domain.Repository) (EvidenceResult, error)
}
type SelectionRequest struct {
	RepositoryID int64
	Revision     string
	Facts        []domain.Fact
}
type Selection struct {
	SchemaVersion   int      `json:"schema_version"`
	SelectedFactIDs []string `json:"selected_fact_ids"`
}
type SummaryProvider interface {
	Select(context.Context, SelectionRequest) (Selection, error)
}
type EnrichedRenderer interface {
	RenderEnriched(context.Context, []byte, domain.EnrichedSnapshot) ([]Artifact, error)
}
type EnrichedCodec interface {
	Encode(context.Context, domain.EnrichedSnapshot) ([]byte, error)
	Load(context.Context, []byte) (domain.EnrichedSnapshot, error)
}
