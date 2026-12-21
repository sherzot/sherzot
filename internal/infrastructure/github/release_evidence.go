package github

import (
	"context"
	"time"

	"github.com/sherzot/sherzot/internal/domain"
)

type releaseDTO struct {
	ID         int64   `json:"id"`
	Tag        string  `json:"tag_name"`
	Draft      *bool   `json:"draft"`
	Prerelease *bool   `json:"prerelease"`
	Published  *string `json:"published_at"`
}
type tagDTO struct {
	SHA    string    `json:"sha"`
	Object objectRef `json:"object"`
}

func (e *EvidenceClient) release(ctx context.Context, r domain.Repository, rev, tree string) (domain.PinnedSource, domain.Fact, bool, error) {
	var rows []releaseDTO
	h, err := e.getEvidence(ctx, r.Name, "/releases?per_page=10", evidenceResponse, &rows)
	no := func() (domain.PinnedSource, domain.Fact, bool, error) {
		return domain.PinnedSource{}, domain.Fact{}, false, nil
	}
	if err != nil {
		if e.publication && err != errEvidenceTooLarge {
			return domain.PinnedSource{}, domain.Fact{}, false, err
		}
		return no()
	}
	if rows == nil || len(rows) > 10 {
		if e.publication {
			return domain.PinnedSource{}, domain.Fact{}, false, ErrResponse
		}
		return no()
	}
	for _, v := range rows {
		if domain.CredentialShaped(v.Tag) {
			return domain.PinnedSource{}, domain.Fact{}, false, domain.ErrEvidence
		}
	}
	if h.Get("Link") != "" {
		return no()
	}
	var picked releaseDTO
	ids := map[int64]bool{}
	for _, v := range rows {
		if v.ID <= 0 || ids[v.ID] || e.publication && (v.Draft == nil || v.Prerelease == nil) {
			if e.publication {
				return domain.PinnedSource{}, domain.Fact{}, false, ErrResponse
			}
			return no()
		}
		ids[v.ID] = true
		if v.ID > picked.ID && v.Draft != nil && !*v.Draft && v.Prerelease != nil && v.Published != nil && *v.Published != "" {
			if _, err := time.Parse(time.RFC3339, *v.Published); err == nil {
				picked = v
			}
		}
	}
	if picked.ID == 0 || !domain.ValidTag(picked.Tag) || !domain.SafeFactText(picked.Tag) {
		return no()
	}
	o, err := e.ref(ctx, r.Name, "tags", picked.Tag)
	if err != nil {
		if e.publication && err != errEvidenceAbsent {
			return domain.PinnedSource{}, domain.Fact{}, false, err
		}
		return no()
	}
	for i := 0; o.Type == "tag" && i < 2; i++ {
		var tag tagDTO
		if _, err := e.getEvidence(ctx, r.Name, "/git/tags/"+o.SHA, evidenceResponse, &tag); err != nil || tag.SHA != o.SHA || !domain.IsSHA(tag.Object.SHA) {
			if e.publication {
				return domain.PinnedSource{}, domain.Fact{}, false, ErrResponse
			}
			return no()
		}
		o = tag.Object
	}
	if o.Type != "commit" || o.SHA != rev {
		return no()
	}
	release := domain.ReleaseEvidence{ID: picked.ID, Tag: picked.Tag, Prerelease: *picked.Prerelease, Commit: rev}
	s := domain.PinnedSource{OwnerID: r.OwnerID, RepositoryID: r.ID, Revision: rev, TreeSHA: tree, ContentSHA256: domain.CanonicalDigest(&release), Release: &release}
	return s, domain.NewFact(domain.ReleaseFact, s, "release", 0, picked.Tag), true, nil
}
