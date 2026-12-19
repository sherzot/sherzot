package application

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/sherzot/sherzot/internal/domain"
)

type source struct {
	rs  []domain.Repository
	err error
}

func (s source) ListPublicRepositories(context.Context) ([]domain.Repository, error) {
	return s.rs, s.err
}

func repo(id int64, name string) domain.Repository {
	return domain.Repository{ID: id, OwnerID: 102805587, Owner: "sherzot", Name: name, FullName: "sherzot/" + name, URL: "https://github.com/sherzot/" + name, Visibility: "public", DefaultBranch: "main", Topics: []string{"go", "AI"}}
}
func use(s source) Discover {
	return Discover{Source: s, Owner: "sherzot", OwnerID: 102805587, Policy: domain.Policy{FeaturedIDs: []int64{1}, InfrastructureIDs: []int64{9}}}
}

func encode(t *testing.T, rs []domain.Repository) []byte {
	t.Helper()
	result, err := use(source{rs: rs}).Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDiscoveryCanonical(t *testing.T) {
	a, b, c := repo(1, "NEXORA"), repo(2, "b"), repo(3, "A")
	d := repo(4, "private")
	d.Visibility = "private"
	d.Description = "PRIVATE-SECRET"
	e := repo(5, "internal")
	e.Visibility = "internal"
	f := repo(6, "transfer")
	f.OwnerID = 7
	x := repo(7, "a")
	a2 := a
	a2.Topics = []string{"AI", "go", "go"}
	got := encode(t, []domain.Repository{b, d, a, c, e, f, a2, x})
	want := encode(t, []domain.Repository{x, c, a, b})
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("noncanonical output: %s != %s", got, want)
	}
	r, err := use(source{rs: []domain.Repository{b, a, x, c}}).Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Groups) != 5 || len(r.Groups[0].Repositories) != 1 || r.Groups[1].Repositories[0].ID != 3 || r.Groups[1].Repositories[1].ID != 7 {
		t.Fatal("sort/category")
	}
	renamed := repo(1, "renamed")
	renamed.DefaultBranch = "dev"
	r, err = use(source{rs: []domain.Repository{renamed}}).Run(context.Background())
	if err != nil || r.Groups[0].Repositories[0].ID != 1 || r.Groups[0].Repositories[0].DefaultBranch != "dev" {
		t.Fatal("rename")
	}
	empty, err := use(source{}).Run(context.Background())
	if err != nil || len(empty.Groups) != 5 || empty.Groups[0].Repositories == nil {
		t.Fatal("empty")
	}
}
func TestFailClosed(t *testing.T) {
	a, b := repo(1, "old"), repo(1, "new")
	bad := repo(2, "bad")
	bad.Visibility = ""
	for _, s := range []source{{rs: []domain.Repository{a, b}}, {rs: []domain.Repository{a, bad}}, {err: errors.New("source failure")}} {
		got, err := use(s).Run(context.Background())
		if err == nil || got.Groups != nil {
			t.Fatal("partial result")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := use(source{rs: []domain.Repository{a}}).Run(ctx); err == nil {
		t.Fatal("cancel")
	}
	if _, err := use(source{}).Run(ctx); err == nil {
		t.Fatal("empty cancel")
	}
	if _, err := (Discover{}).Run(context.Background()); err == nil {
		t.Fatal("invalid configuration")
	}
	d := use(source{})
	d.Policy.FeaturedIDs = []int64{-1}
	if _, err := d.Run(context.Background()); err == nil {
		t.Fatal("invalid policy")
	}
}

func TestSourceMixedIdentityVisibility(t *testing.T) {
	a := repo(1, "nexora")
	p := a
	p.Visibility = "private"
	m := a
	m.OwnerID = 7
	for _, rs := range [][]domain.Repository{{a, p}, {p, a}, {a, m}, {m, a}} {
		got, err := use(source{rs: rs}).Run(context.Background())
		if err == nil || got.Groups != nil {
			t.Fatal("ambiguous source identity accepted")
		}
	}
}
