package application

import (
	"context"
	"errors"
	"strings"

	"github.com/sherzot/sherzot/internal/domain"
)

var ErrDiscoveryPreview = errors.New("invalid discovery preview")

type RenderInput struct {
	Discovery Discovery
	Readme    []byte
	Policy    domain.Policy
	Concepts  []domain.Concept
}
type Preview struct {
	Renderer  Renderer
	Snapshots SnapshotStore
}

func BuildSnapshot(ctx context.Context, d Discovery, policy domain.Policy, concepts []domain.Concept) (domain.Snapshot, error) {
	if d.SchemaVersion != domain.SchemaVersion || len(d.Groups) != len(domain.Categories()) ||
		policy.Validate() != nil || domain.ValidateConcepts(concepts) != nil {
		return domain.Snapshot{}, ErrDiscoveryPreview
	}
	known := map[domain.Category]bool{}
	for _, c := range domain.Categories() {
		known[c] = true
	}
	seenGroups := map[domain.Category]bool{}
	seenIDs := map[int64]bool{}
	names := map[string]bool{}
	projects := []domain.Project{}
	for _, g := range d.Groups {
		if !known[g.Category] || seenGroups[g.Category] || g.Repositories == nil {
			return domain.Snapshot{}, ErrDiscoveryPreview
		}
		seenGroups[g.Category] = true
		for _, r := range g.Repositories {
			if err := ctx.Err(); err != nil {
				return domain.Snapshot{}, err
			}
			if len(projects) >= domain.MaxRepositories || r.Visibility != "public" || r.OwnerID != domain.OwnerID ||
				!strings.EqualFold(r.Owner, domain.Owner) || seenIDs[r.ID] || names[strings.ToLower(r.FullName)] {
				return domain.Snapshot{}, ErrDiscoveryPreview
			}
			category, err := policy.Classify(r)
			if err != nil || category != g.Category {
				return domain.Snapshot{}, ErrDiscoveryPreview
			}
			p, err := domain.ProjectFromRepository(r, category)
			if err != nil {
				return domain.Snapshot{}, err
			}
			seenIDs[r.ID] = true
			names[strings.ToLower(r.FullName)] = true
			projects = append(projects, p)
		}
	}
	if err := ctx.Err(); err != nil {
		return domain.Snapshot{}, err
	}
	return domain.NewSnapshot(projects, concepts)
}
func (p Preview) Plan(ctx context.Context, in RenderInput) (Candidate, error) {
	if p.Renderer == nil || p.Snapshots == nil {
		return Candidate{}, ErrArtifact
	}
	s, err := BuildSnapshot(ctx, in.Discovery, in.Policy, in.Concepts)
	if err != nil {
		return Candidate{}, err
	}
	b, err := p.Snapshots.Encode(ctx, s)
	if err != nil {
		return Candidate{}, err
	}
	// Round-trip strict versioned contract. No old candidate is a data source.
	if _, err = p.Snapshots.Load(ctx, b); err != nil {
		return Candidate{}, err
	}
	as, err := p.Renderer.Render(ctx, in.Readme, s)
	if err != nil {
		return Candidate{}, err
	}
	if len(as) != 2 {
		return Candidate{}, ErrArtifact
	}
	as = append(as, Artifact{SnapshotPath, b})
	return NewCandidate(as)
}
