package domain

import (
	"reflect"
	"testing"
)

func sampleRepository() Repository {
	return Repository{ID: 1, OwnerID: 2, Owner: "Sherzot", Name: "NEXORA", FullName: "Sherzot/NEXORA", URL: "https://github.com/Sherzot/NEXORA", DefaultBranch: "main", Visibility: "public", Topics: []string{"Go", " ai ", "go", ""}}
}

func TestNormalize(t *testing.T) {
	r := sampleRepository()
	n, err := r.Normalize()
	if err != nil || n.Owner != "sherzot" || n.FullName != "sherzot/NEXORA" || n.URL != "https://github.com/sherzot/NEXORA" || !reflect.DeepEqual(n.Topics, []string{"ai", "go"}) {
		t.Fatalf("normalize: %#v %v", n, err)
	}
	if r.Topics[0] != "Go" {
		t.Fatal("input mutated")
	}
	for _, edit := range []func(*Repository){
		func(r *Repository) { r.ID = 0 }, func(r *Repository) { r.OwnerID = 0 }, func(r *Repository) { r.Visibility = "private" },
		func(r *Repository) { r.Owner = "." }, func(r *Repository) { r.Name = "a/b" }, func(r *Repository) { r.FullName = "wrong/name" },
		func(r *Repository) { r.DefaultBranch = "" }, func(r *Repository) { r.URL = "%" }, func(r *Repository) { r.URL = "http://github.com/Sherzot/NEXORA" },
		func(r *Repository) { r.URL = "https://evil.example/Sherzot/NEXORA" }, func(r *Repository) { r.URL = "https://user@github.com/Sherzot/NEXORA" },
		func(r *Repository) { r.URL += "?x=1" }, func(r *Repository) { r.URL += "?" }, func(r *Repository) { r.URL += "#x" },
		func(r *Repository) { r.URL = "https://github.com/Sherzot/%4eEXORA" }, func(r *Repository) { r.URL = "https://github.com/Sherzot/another" },
	} {
		r := sampleRepository()
		edit(&r)
		if _, err := r.Normalize(); err == nil {
			t.Errorf("accepted invalid %#v", r)
		}
	}
}
