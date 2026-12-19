package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func previewRepo(id int64, name string) Repository {
	return Repository{ID: id, OwnerID: OwnerID, Owner: Owner, Name: name, FullName: Owner + "/" + name, URL: "https://github.com/" + Owner + "/" + name, Visibility: "public", DefaultBranch: "main", Language: " Go ", Description: "hello\n世界", Topics: []string{"Go", "go", "AI"}}
}
func TestProjectNormalization(t *testing.T) {
	r := previewRepo(1, "nexora")
	p, e := ProjectFromRepository(r, Featured)
	if e != nil || p.Summary.Text != "hello 世界" || p.Language != "Go" || p.SourceRevision != nil || len(p.Topics) != 2 || p.Topics[0] != "ai" {
		t.Fatal(p, e)
	}
	for _, change := range []func(*Repository){
		func(r *Repository) { r.Visibility = "private" }, func(r *Repository) { r.URL = "javascript:alert(1)" }, func(r *Repository) { r.Description = strings.Repeat("x", 4097) },
		func(r *Repository) { r.Description = "\xff" }, func(r *Repository) { r.Description = "text\u202e" }, func(r *Repository) { r.Description = "\x00" },
		func(r *Repository) { r.Description = "PROFILE_SYNC:PROJECTS:END" }, func(r *Repository) { r.Language = "\x00" },
		func(r *Repository) { r.DefaultBranch = " main " }, func(r *Repository) { r.Topics = []string{"\x00"} }, func(r *Repository) { r.Topics = []string{"a b\n c"} },
		func(r *Repository) {
			r.Name = strings.Repeat("x", 161)
			r.FullName = Owner + "/" + r.Name
			r.URL = "https://github.com/" + r.FullName
		},
	} {
		r := previewRepo(1, "nexora")
		change(&r)
		if _, e := ProjectFromRepository(r, Featured); e == nil {
			t.Fatal("invalid metadata accepted")
		}
	}
	if got := Display(strings.Repeat("日", 241)); len([]rune(got)) != 240 || !strings.HasSuffix(got, "…") {
		t.Fatal("display limit")
	}
	if Display("short") != "short" {
		t.Fatal("display")
	}
}
func TestConceptValidation(t *testing.T) {
	c := Concept{Key: "sophia", Title: "Sophia", Description: "Architecture concept", Kind: "architecture_concept"}
	if c.Validate() != nil || ValidateConcepts([]Concept{c}) != nil {
		t.Fatal("valid concept")
	}
	for _, bad := range []Concept{{Key: ".."}, {Key: "X", Title: "x", Description: "y", Kind: "owner_managed"}, {Key: "x", Kind: "invalid"}, {Key: "x", Kind: "owner_managed", Title: " x", Description: "ok"}, {Key: "x", Kind: "owner_managed", Title: "x", Description: "\u202e"}} {
		if bad.Validate() == nil {
			t.Fatal("invalid concept")
		}
	}
	if ValidateConcepts(nil) == nil || ValidateConcepts([]Concept{c, c}) == nil || ValidateConcepts([]Concept{{}}) == nil {
		t.Fatal("invalid concept list")
	}
	for _, raw := range []string{`{}`, `{"KEY":"a","title":"a","description":"b","kind":"owner_managed"}`, `{"key":null,"title":"a","description":"b","kind":"owner_managed"}`, `{"key":12,"title":"a","description":"b","kind":"owner_managed"}`, `{"key":"a","title":"a","description":"b","kind":"bad"}`} {
		var v Concept
		if json.Unmarshal([]byte(raw), &v) == nil {
			t.Fatal("invalid concept JSON")
		}
	}
	b, _ := json.Marshal(c)
	var v Concept
	if json.Unmarshal(b, &v) != nil || v != c {
		t.Fatal("round trip")
	}
}
