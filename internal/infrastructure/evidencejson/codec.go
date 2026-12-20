package evidencejson

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/sherzot/sherzot/internal/domain"
)

type JSON struct{}

func (JSON) Encode(ctx context.Context, s domain.EnrichedSnapshot) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	b, err := json.Marshal(s)
	if err != nil || len(b)+1 > domain.MaxEvidenceBytes {
		return nil, domain.ErrEvidence
	}
	return append(b, '\n'), nil
}
func (j JSON) Load(ctx context.Context, b []byte) (domain.EnrichedSnapshot, error) {
	var s domain.EnrichedSnapshot
	if err := ctx.Err(); err != nil {
		return s, err
	}
	if len(b) > domain.MaxEvidenceBytes || json.Unmarshal(b, &s) != nil {
		return domain.EnrichedSnapshot{}, domain.ErrEvidence
	}
	c, err := j.Encode(ctx, s)
	if err != nil || !bytes.Equal(c, b) {
		return domain.EnrichedSnapshot{}, domain.ErrEvidence
	}
	return s, nil
}
