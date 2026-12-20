package application

import (
	"context"

	"github.com/sherzot/sherzot/internal/domain"
)

type EnrichedPreview struct {
	Renderer EnrichedRenderer
	Codec    EnrichedCodec
}

func (p EnrichedPreview) Plan(ctx context.Context, readme []byte, s domain.EnrichedSnapshot) (Candidate, error) {
	if p.Renderer == nil || p.Codec == nil {
		return Candidate{}, ErrArtifact
	}
	b, err := p.Codec.Encode(ctx, s)
	if err != nil {
		return Candidate{}, err
	}
	if _, err = p.Codec.Load(ctx, b); err != nil {
		return Candidate{}, err
	}
	as, err := p.Renderer.RenderEnriched(ctx, readme, s)
	if err != nil {
		return Candidate{}, err
	}
	if len(as) != 2 {
		return Candidate{}, ErrArtifact
	}
	return NewCandidate(append(as, Artifact{SnapshotPath, b}))
}
