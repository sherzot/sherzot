package application

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"strings"

	"github.com/sherzot/sherzot/internal/domain"
)

type Group struct {
	Category     domain.Category     `json:"category"`
	Repositories []domain.Repository `json:"repositories"`
}

type Discovery struct {
	SchemaVersion int     `json:"schema_version"`
	Groups        []Group `json:"groups"`
}

type Discover struct {
	Source  RepositorySource
	Owner   string
	OwnerID int64
	Policy  domain.Policy
}

func (d Discover) Run(ctx context.Context) (Discovery, error) {
	if d.Source == nil || d.Owner == "" || d.OwnerID <= 0 {
		return Discovery{}, errors.New("invalid discovery configuration")
	}
	if err := d.Policy.Validate(); err != nil {
		return Discovery{}, err
	}
	repos, err := d.Source.ListPublicRepositories(ctx)
	if err != nil {
		return Discovery{}, err
	}
	seen := make(map[int64]domain.Repository)
	excluded := make(map[int64]bool)
	for _, r := range repos {
		if err := ctx.Err(); err != nil {
			return Discovery{}, err
		}
		if r.Visibility == "private" || r.Visibility == "internal" {
			if _, ok := seen[r.ID]; ok {
				return Discovery{}, errors.New("conflicting repository visibility")
			}
			excluded[r.ID] = true
			continue
		}
		r, err = r.Normalize()
		if err != nil {
			return Discovery{}, err
		}
		if r.OwnerID != d.OwnerID || !strings.EqualFold(r.Owner, d.Owner) {
			if _, ok := seen[r.ID]; ok {
				return Discovery{}, errors.New("conflicting repository ownership")
			}
			excluded[r.ID] = true
			continue
		}
		if excluded[r.ID] {
			return Discovery{}, errors.New("conflicting repository visibility or ownership")
		}
		if prior, ok := seen[r.ID]; ok && !reflect.DeepEqual(prior, r) {
			return Discovery{}, errors.New("conflicting repository identity")
		}
		seen[r.ID] = r
	}
	groups := make(map[domain.Category][]domain.Repository)
	for _, r := range seen {
		category, err := d.Policy.Classify(r)
		if err != nil {
			return Discovery{}, err
		}
		groups[category] = append(groups[category], r)
	}
	result := Discovery{SchemaVersion: 1, Groups: make([]Group, 0, len(domain.Categories()))}
	for _, c := range domain.Categories() {
		rs := groups[c]
		if rs == nil {
			rs = []domain.Repository{}
		}
		sort.Slice(rs, func(i, j int) bool {
			a, b := strings.ToLower(rs[i].FullName), strings.ToLower(rs[j].FullName)
			if a == b {
				return rs[i].ID < rs[j].ID
			}
			return a < b
		})
		result.Groups = append(result.Groups, Group{Category: c, Repositories: rs})
	}
	if err := ctx.Err(); err != nil {
		return Discovery{}, err
	}
	return result, nil
}
