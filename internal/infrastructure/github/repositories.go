package github

import (
	"context"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/sherzot/sherzot/internal/domain"
)

// ListPublicRepositories returns only a complete inventory, never a partial page result.
func (c *Client) ListPublicRepositories(ctx context.Context) ([]domain.Repository, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(c.profile.DiscoveryTimeout)*time.Second)
	defer cancel()
	u := c.pageURL(1)
	seen := map[int64]domain.Repository{}
	excluded := map[int64]bool{}
	count := 0
	for page := 1; ; page++ {
		if page > c.profile.MaxPages {
			return nil, ErrLimit
		}
		b, h, err := c.get(ctx, u)
		if err != nil {
			return nil, err
		}
		ds, err := decodePage(b)
		if err != nil || len(ds) > c.profile.PageSize {
			return nil, ErrResponse
		}
		count += len(ds)
		if count > c.profile.MaxRepositories {
			return nil, ErrLimit
		}
		for _, d := range ds {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			r, include, err := d.repository(c)
			if err != nil {
				return nil, err
			}
			if !include {
				if _, ok := seen[d.ID]; ok {
					return nil, ErrVisibility
				}
				excluded[d.ID] = true
				continue
			}
			if excluded[r.ID] {
				return nil, ErrVisibility
			}
			if previous, ok := seen[r.ID]; ok && !reflect.DeepEqual(previous, r) {
				return nil, ErrResponse
			}
			seen[r.ID] = r
		}
		u, err = c.nextPage(strings.Join(h.Values("Link"), ","), page)
		if err != nil {
			return nil, err
		}
		if u == nil {
			break
		}
	}
	out := make([]domain.Repository, 0, len(seen))
	for _, r := range seen {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
