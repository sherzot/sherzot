package application

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/sherzot/sherzot/internal/domain"
)

type providerFixture struct {
	result Selection
	err    error
}

func (p providerFixture) Select(context.Context, SelectionRequest) (Selection, error) {
	return p.result, p.err
}
func TestSelectionFixtures(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/evidence/selection-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []string
	if json.Unmarshal(raw, &cases) != nil {
		t.Fatal("fixture")
	}
	for i, b := range cases {
		_, err := DecodeSelection([]byte(b))
		if (err == nil) != (i == 0) {
			t.Fatal(i, err)
		}
	}
	if _, err = DecodeSelection([]byte(strings.Repeat(" ", 4097))); err == nil {
		t.Fatal("limit")
	}
	rev := strings.Repeat("a", 40)
	s := domain.PinnedSource{OwnerID: domain.OwnerID, RepositoryID: 1, Revision: rev, TreeSHA: strings.Repeat("b", 40), Path: "README.md", Mode: "100644", BlobSHA: strings.Repeat("c", 40), Size: 100, ContentSHA256: domain.Digest([]byte("sample"))}
	f := domain.NewFact(domain.DocumentedFact, s, "heading", 1, "Overview")
	g := domain.NewFact(domain.PlannedFact, s, "heading", 2, "Roadmap")
	req := SelectionRequest{1, rev, []domain.Fact{f, g}}
	ss := []domain.PinnedSource{s}
	fallback := domain.DeterministicIDs(req.Facts, ss)
	good := Selection{1, []string{g.ID}}
	if out := FixtureSelection(context.Background(), providerFixture{result: good}, req, ss); !reflect.DeepEqual(out, good.SelectedFactIDs) {
		t.Fatal(out)
	}
	for _, p := range []SummaryProvider{nil, providerFixture{err: errors.New("fail")}, providerFixture{result: Selection{2, []string{g.ID}}}, providerFixture{result: Selection{1, []string{"unknown"}}}, providerFixture{result: Selection{1, []string{f.ID, f.ID}}}, providerFixture{result: Selection{1, []string{}}}} {
		if got := FixtureSelection(context.Background(), p, req, ss); !reflect.DeepEqual(got, fallback) {
			t.Fatal(got)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := FixtureSelection(ctx, providerFixture{result: good}, req, ss); !reflect.DeepEqual(got, fallback) {
		t.Fatal(got)
	}
}

type countingProvider struct {
	calls  int
	mutate bool
	id     string
}

func (p *countingProvider) Select(_ context.Context, r SelectionRequest) (Selection, error) {
	p.calls++
	if p.mutate {
		r.Facts[0].Value = "Altered"
	}
	return Selection{1, []string{p.id}}, nil
}
func TestSelectionRejectsAmbiguityAndMutation(t *testing.T) {
	rev := strings.Repeat("a", 40)
	s := domain.PinnedSource{OwnerID: domain.OwnerID, RepositoryID: 1, Revision: rev, TreeSHA: strings.Repeat("b", 40), Path: "README.md", Mode: "100644", BlobSHA: strings.Repeat("c", 40), Size: 100, ContentSHA256: domain.Digest([]byte("sample"))}
	f := domain.NewFact(domain.DocumentedFact, s, "heading", 1, "Overview")
	selected := Selection{1, []string{f.ID}}
	p := &countingProvider{id: f.ID, mutate: true}
	for _, tc := range []struct {
		req SelectionRequest
		ss  []domain.PinnedSource
	}{
		{SelectionRequest{1, rev, []domain.Fact{f, f}}, []domain.PinnedSource{s}},
		{SelectionRequest{1, rev, []domain.Fact{f}}, []domain.PinnedSource{s, s}},
		{SelectionRequest{1, rev, []domain.Fact{f, {}}}, []domain.PinnedSource{s}},
		{SelectionRequest{2, rev, []domain.Fact{f}}, []domain.PinnedSource{s}},
		{SelectionRequest{1, strings.Repeat("d", 40), []domain.Fact{f}}, []domain.PinnedSource{s}},
		{SelectionRequest{0, rev, []domain.Fact{f}}, []domain.PinnedSource{s}},
	} {
		if got := FixtureSelection(context.Background(), p, tc.req, tc.ss); len(got) != 0 || p.calls != 0 {
			t.Fatal("invalid request reached provider")
		}
	}
	if _, err := ValidateSelection(selected, []domain.Fact{f, f}, []domain.PinnedSource{s}); err == nil {
		t.Fatal("duplicate fact")
	}
	if _, err := ValidateSelection(selected, []domain.Fact{f}, []domain.PinnedSource{s, s}); err == nil {
		t.Fatal("duplicate source")
	}
	req := SelectionRequest{1, rev, []domain.Fact{f}}
	got := FixtureSelection(context.Background(), p, req, []domain.PinnedSource{s})
	if p.calls != 1 || req.Facts[0] != f || !reflect.DeepEqual(got, []string{f.ID}) {
		t.Fatal("mutation reached authority")
	}
}
