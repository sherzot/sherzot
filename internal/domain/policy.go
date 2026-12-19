package domain

import "errors"

type Policy struct {
	FeaturedIDs       []int64
	InfrastructureIDs []int64
}

func (p Policy) Validate() error {
	seen := make(map[int64]bool)
	for _, ids := range [][]int64{p.FeaturedIDs, p.InfrastructureIDs} {
		for _, id := range ids {
			if id <= 0 || seen[id] {
				return errors.New("invalid or duplicate project ID")
			}
			seen[id] = true
		}
	}
	return nil
}

func contains(ids []int64, id int64) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func (p Policy) Classify(r Repository) (Category, error) {
	if _, err := r.Normalize(); err != nil {
		return "", err
	}
	switch {
	case r.Disabled, contains(p.InfrastructureIDs, r.ID):
		return Infrastructure, nil
	case r.Archived:
		return Archived, nil
	case r.Fork:
		return Forked, nil
	case contains(p.FeaturedIDs, r.ID):
		return Featured, nil
	default:
		return Standard, nil
	}
}
