package application

import (
	"context"
	"reflect"
	"time"

	"github.com/sherzot/sherzot/internal/domain"
)

type Enrich struct {
	Source   SourceEvidence
	Policy   domain.Policy
	Concepts []domain.Concept
	Timeout  time.Duration
}

func (e Enrich) Run(ctx context.Context, prior *domain.EnrichedSnapshot) (domain.EnrichedSnapshot, error) {
	if e.Source == nil || e.Timeout <= 0 || e.Timeout > 120*time.Second || prior != nil && prior.Validate() != nil {
		return domain.EnrichedSnapshot{}, domain.ErrEvidence
	}
	ctx, cancel := context.WithTimeout(ctx, e.Timeout)
	defer cancel()
	d := Discover{Source: e.Source, Owner: domain.Owner, OwnerID: domain.OwnerID, Policy: e.Policy}
	first, err := d.Run(ctx)
	if err != nil {
		return domain.EnrichedSnapshot{}, err
	}
	for _, g := range first.Groups {
		for _, r := range g.Repositories {
			if !domain.CredentialSafeRepository(r) {
				return domain.EnrichedSnapshot{}, domain.ErrEvidence
			}
		}
	}
	inv, err := BuildSnapshot(ctx, first, e.Policy, e.Concepts)
	if err != nil {
		return domain.EnrichedSnapshot{}, err
	}
	if !domain.CredentialSafeInventory(inv) {
		return domain.EnrichedSnapshot{}, domain.ErrEvidence
	}
	e.Source.ReserveFinalDiscovery()
	repos := map[int64]domain.Repository{}
	for _, g := range first.Groups {
		for _, r := range g.Repositories {
			repos[r.ID] = r
		}
	}
	old := map[int64]domain.EnrichedEntry{}
	if prior != nil {
		for _, v := range prior.Entries {
			old[v.RepositoryID] = v
		}
	}
	entries := make([]domain.EnrichedEntry, 0, len(inv.Projects))
	count := 0
	for _, p := range inv.Projects {
		if err := ctx.Err(); err != nil {
			return domain.EnrichedSnapshot{}, err
		}
		v := domain.MetadataEntry(p, "ineligible")
		if domain.Eligible(p) {
			v = domain.MetadataEntry(p, "budget")
			if count < domain.MaxEvidenceProjects && e.Source.CanCollect() {
				count++
				r, err := e.Source.Collect(ctx, repos[p.RepositoryID])
				if err != nil {
					return domain.EnrichedSnapshot{}, err
				}
				if len(r.Facts) > 0 {
					v, err = domain.PinnedEntry(p, r.Revision, r.Sources, r.Facts)
					if err != nil {
						return domain.EnrichedSnapshot{}, err
					}
				} else {
					v = domain.MetadataEntry(p, r.Reason)
				}
			}
		}
		if !v.Valid(p) {
			return domain.EnrichedSnapshot{}, domain.ErrEvidence
		}
		// Prior output has no authority. Re-fetch and derive first; reuse only a
		// byte-equivalent entry, never a previous inventory or stale evidence.
		if previous, ok := old[p.RepositoryID]; ok && previous.CacheKey == v.CacheKey && reflect.DeepEqual(previous, v) {
			v = previous
		}
		entries = append(entries, v)
	}
	last, err := d.Run(ctx)
	if err != nil {
		return domain.EnrichedSnapshot{}, err
	}
	for _, g := range last.Groups {
		for _, r := range g.Repositories {
			if !domain.CredentialSafeRepository(r) {
				return domain.EnrichedSnapshot{}, domain.ErrEvidence
			}
		}
	}
	if !reflect.DeepEqual(first, last) {
		return domain.EnrichedSnapshot{}, domain.ErrEvidence
	}
	if err := ctx.Err(); err != nil {
		return domain.EnrichedSnapshot{}, err
	}
	return domain.NewEnrichedSnapshot(inv, entries)
}
