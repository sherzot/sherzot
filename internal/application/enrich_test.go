package application

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sherzot/sherzot/internal/domain"
)

type evidenceStub struct {
	rows, last                  []domain.Repository
	calls, collects             int
	reserve, allow              bool
	err, errorCollect, finalErr error
	change                      bool
	result                      EvidenceResult
}

func (s *evidenceStub) ListPublicRepositories(context.Context) ([]domain.Repository, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	if s.calls > 1 && s.finalErr != nil {
		return nil, s.finalErr
	}
	if s.calls > 1 && s.change {
		return s.last, nil
	}
	return s.rows, nil
}
func (s *evidenceStub) ReserveFinalDiscovery() { s.reserve = true }
func (s *evidenceStub) CanCollect() bool       { return s.allow }
func (s *evidenceStub) Collect(context.Context, domain.Repository) (EvidenceResult, error) {
	s.collects++
	return s.result, s.errorCollect
}
func fixtureRepo(id int64, name string) domain.Repository {
	return domain.Repository{ID: id, OwnerID: domain.OwnerID, Owner: domain.Owner, Name: name, FullName: domain.Owner + "/" + name, URL: "https://github.com/" + domain.Owner + "/" + name, Visibility: "public", DefaultBranch: "main", Description: "Metadata", Topics: []string{}}
}
func fixtureEnrich(s *evidenceStub) Enrich {
	return Enrich{Source: s, Policy: domain.Policy{FeaturedIDs: []int64{1}}, Concepts: []domain.Concept{}, Timeout: time.Second}
}
func TestEnrichFreshAndPrior(t *testing.T) {
	ctx := context.Background()
	r := fixtureRepo(1, "sample")
	rev := strings.Repeat("a", 40)
	s := domain.PinnedSource{OwnerID: r.OwnerID, RepositoryID: r.ID, Revision: rev, TreeSHA: strings.Repeat("b", 40), BlobSHA: strings.Repeat("c", 40), Path: "README.md", Mode: "100644", Size: 20, ContentSHA256: domain.Digest([]byte("heading"))}
	f := domain.NewFact(domain.DocumentedFact, s, "heading", 1, "Overview")
	stub := &evidenceStub{rows: []domain.Repository{r}, allow: true, result: EvidenceResult{Revision: rev, Sources: []domain.PinnedSource{s}, Facts: []domain.Fact{f}}}
	v, err := fixtureEnrich(stub).Run(ctx, nil)
	if err != nil || stub.calls != 2 || !stub.reserve || stub.collects != 1 {
		t.Fatal(err, stub)
	}
	stub.calls = 0
	next, err := fixtureEnrich(stub).Run(ctx, &v)
	if err != nil || !reflect.DeepEqual(v, next) || stub.collects != 2 {
		t.Fatal(err)
	}
	stub.result = EvidenceResult{Reason: "no_safe_evidence"}
	stub.calls = 0
	next, err = fixtureEnrich(stub).Run(ctx, &v)
	if err != nil || next.Entries[0].SourceRevision != nil || v.Entries[0].CacheKey == next.Entries[0].CacheKey {
		t.Fatal(err)
	}
	stub.allow = false
	stub.calls = 0
	next, err = fixtureEnrich(stub).Run(ctx, &v)
	if err != nil || next.Entries[0].ReasonCode != "budget" {
		t.Fatal(err)
	}
	stub.rows = []domain.Repository{}
	stub.calls = 0
	next, err = fixtureEnrich(stub).Run(ctx, &v)
	if err != nil || len(next.Entries) != 0 {
		t.Fatal("stale", err)
	}
}
func TestEnrichDrift(t *testing.T) {
	ctx := context.Background()
	r := fixtureRepo(1, "one")
	for _, mut := range []func(*domain.Repository){func(r *domain.Repository) { r.Visibility = "private" }, func(r *domain.Repository) { r.Visibility = "internal" }, func(r *domain.Repository) { r.OwnerID++ }, func(r *domain.Repository) { r.DefaultBranch = "dev" }, func(r *domain.Repository) {
		r.Name = "renamed"
		r.FullName = "sherzot/renamed"
		r.URL = "https://github.com/sherzot/renamed"
	}, func(r *domain.Repository) { r.Description = "changed" }} {
		other := r
		mut(&other)
		stub := &evidenceStub{rows: []domain.Repository{r}, last: []domain.Repository{other}, change: true}
		if _, err := fixtureEnrich(stub).Run(ctx, nil); err == nil {
			t.Fatal("drift")
		}
	}
	for _, stub := range []*evidenceStub{{err: errors.New("unavailable")}, {rows: []domain.Repository{r}, allow: true, errorCollect: errors.New("drift")}, {rows: []domain.Repository{r}, allow: true, result: EvidenceResult{Reason: "bad"}}, {rows: []domain.Repository{r}, allow: true, result: EvidenceResult{Revision: "invalid", Facts: []domain.Fact{{}}}}} {
		if _, err := fixtureEnrich(stub).Run(ctx, nil); err == nil {
			t.Fatal("bad source")
		}
	}
	if _, err := (Enrich{}).Run(ctx, nil); err == nil {
		t.Fatal("config")
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := fixtureEnrich(&evidenceStub{rows: []domain.Repository{r}}).Run(ctx, nil); err == nil {
		t.Fatal("cancel")
	}
}

func TestEnrichOrderingBoundsAndFinalFailure(t *testing.T) {
	ctx := context.Background()
	var rows []domain.Repository
	for i := int64(1); i <= 25; i++ {
		rows = append(rows, fixtureRepo(i, fmt.Sprintf("project-%02d", i)))
	}
	stub := &evidenceStub{rows: rows, allow: true, result: EvidenceResult{Reason: "no_safe_evidence"}}
	a, err := fixtureEnrich(stub).Run(ctx, nil)
	if err != nil || len(a.Entries) != 25 || stub.collects != 20 || stub.calls != 2 {
		t.Fatal(err, stub.collects)
	}
	reversed := append([]domain.Repository{}, rows...)
	slices.Reverse(reversed)
	stub = &evidenceStub{rows: reversed, last: rows, change: true, allow: true, result: EvidenceResult{Reason: "no_safe_evidence"}}
	b, err := fixtureEnrich(stub).Run(ctx, &a)
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatal("reorder", err)
	}
	stub = &evidenceStub{rows: rows, last: rows[:24], change: true, allow: false}
	if _, err = fixtureEnrich(stub).Run(ctx, nil); err == nil {
		t.Fatal("final incomplete")
	}
}

func TestEnrichCredentialAndFinalFailure(t *testing.T) {
	ctx := context.Background()
	bad := "ghr_" + strings.Repeat("X", 36)
	r := fixtureRepo(1, "sample")
	for _, mut := range []func(*domain.Repository){func(v *domain.Repository) { v.Description = bad }, func(v *domain.Repository) { v.DefaultBranch = bad }, func(v *domain.Repository) { v.Language = bad }, func(v *domain.Repository) { v.Topics = []string{bad} }, func(v *domain.Repository) {
		v.Name = bad
		v.FullName = domain.Owner + "/" + bad
		v.URL = "https://github.com/" + v.FullName
	}} {
		unsafe := r
		mut(&unsafe)
		for _, archived := range []bool{false, true} {
			unsafe.Archived = archived
			stub := &evidenceStub{rows: []domain.Repository{unsafe}, allow: true}
			if got, err := fixtureEnrich(stub).Run(ctx, nil); err == nil || got.Entries != nil || stub.collects != 0 {
				t.Fatal("unsafe inventory")
			}
		}
	}
	stub := &evidenceStub{rows: []domain.Repository{r}, allow: true}
	engine := fixtureEnrich(stub)
	engine.Concepts = []domain.Concept{{Key: "test", Title: "Test", Description: bad, Kind: "owner_managed"}}
	if _, err := engine.Run(ctx, nil); err == nil || stub.collects != 0 {
		t.Fatal("unsafe concept")
	}
	unsafe := r
	unsafe.Description = bad
	stub = &evidenceStub{rows: []domain.Repository{r}, last: []domain.Repository{unsafe}, change: true}
	if got, err := fixtureEnrich(stub).Run(ctx, nil); err == nil || got.Entries != nil {
		t.Fatal("unsafe final")
	}
	stub = &evidenceStub{rows: []domain.Repository{r}, finalErr: errors.New("invalid pagination")}
	if got, err := fixtureEnrich(stub).Run(ctx, nil); err == nil || got.Entries != nil {
		t.Fatal("partial final inventory")
	}
	stub = &evidenceStub{rows: []domain.Repository{r}, allow: true, errorCollect: domain.ErrEvidence}
	if got, err := fixtureEnrich(stub).Run(ctx, nil); err == nil || got.Entries != nil {
		t.Fatal("fatal evidence fallback")
	}
}
