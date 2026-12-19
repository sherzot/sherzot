package snapshot

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/domain"
)

type JSON struct{}

func (JSON) Encode(ctx context.Context, s domain.Snapshot) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	b, err := json.Marshal(s)
	if err != nil || len(b)+1 > application.MaxSnapshot {
		return nil, domain.ErrSnapshot
	}
	return append(b, '\n'), nil
}

// Load accepts only canonical exact bytes, so duplicate, unknown, missing,
// reordered, or ambiguous keys and trailing data cannot survive round-trip.
func (j JSON) Load(ctx context.Context, b []byte) (domain.Snapshot, error) {
	var s domain.Snapshot
	if err := ctx.Err(); err != nil {
		return s, err
	}
	if len(b) > application.MaxSnapshot || json.Unmarshal(b, &s) != nil {
		return domain.Snapshot{}, domain.ErrSnapshot
	}
	canonical, err := j.Encode(ctx, s)
	if err != nil || !bytes.Equal(canonical, b) {
		return domain.Snapshot{}, domain.ErrSnapshot
	}
	return s, nil
}
