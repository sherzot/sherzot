package application

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/sherzot/sherzot/internal/domain"
)

// Selection is a future provider fixture contract, not a runtime integration.
// Exact canonical bytes intentionally reject aliases, duplicate keys, unknowns,
// extra tokens and null/missing members.
func DecodeSelection(b []byte) (Selection, error) {
	var s Selection
	if len(b) > 4096 || json.Unmarshal(b, &s) != nil || s.SchemaVersion != 1 || s.SelectedFactIDs == nil || len(s.SelectedFactIDs) > 3 {
		return Selection{}, domain.ErrEvidence
	}
	canonical, err := json.Marshal(s)
	if err != nil || !bytes.Equal(canonical, b) {
		return Selection{}, domain.ErrEvidence
	}
	return s, nil
}
func ValidateSelection(s Selection, fs []domain.Fact, ss []domain.PinnedSource) (string, error) {
	if s.SchemaVersion != 1 || len(s.SelectedFactIDs) == 0 {
		return "", domain.ErrEvidence
	}
	return domain.SummaryFor(fs, ss, s.SelectedFactIDs)
}
func FixtureSelection(ctx context.Context, p SummaryProvider, request SelectionRequest, ss []domain.PinnedSource) []string {
	if request.RepositoryID <= 0 || !domain.IsSHA(request.Revision) || domain.ValidateReferences(request.Facts, ss) != nil {
		return []string{}
	}
	for _, s := range ss {
		if s.RepositoryID != request.RepositoryID || s.Revision != request.Revision || s.OwnerID != domain.OwnerID {
			return []string{}
		}
	}
	fallback := domain.DeterministicIDs(request.Facts, ss)
	if len(fallback) == 0 || p == nil || ctx.Err() != nil {
		return fallback
	}
	copyRequest := request
	copyRequest.Facts = append([]domain.Fact{}, request.Facts...)
	result, err := p.Select(ctx, copyRequest)
	if err != nil || ctx.Err() != nil {
		return fallback
	}
	if _, err = ValidateSelection(result, request.Facts, ss); err != nil {
		return fallback
	}
	return result.SelectedFactIDs
}
