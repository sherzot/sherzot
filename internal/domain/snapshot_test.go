package domain

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func makeProject(t *testing.T, id int64, name string, c Category) Project {
	t.Helper()
	p, e := ProjectFromRepository(previewRepo(id, name), c)
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestSnapshotCanonical(t *testing.T) {
	a, b, c := makeProject(t, 1, "nexora", Featured), makeProject(t, 2, "B", Standard), makeProject(t, 3, "a", Standard)
	d := makeProject(t, 4, "a2", Infrastructure)
	cs := []Concept{{"z", "Z", "Concept", "owner_managed"}, {"a", "A", "Concept", "architecture_concept"}}
	x, e := NewSnapshot([]Project{b, c, d, a}, cs)
	if e != nil {
		t.Fatal(e)
	}
	y, e := NewSnapshot([]Project{d, a, c, b}, []Concept{cs[1], cs[0]})
	if e != nil || !reflect.DeepEqual(x, y) {
		t.Fatal("canonical")
	}
	if x.Projects[0].RepositoryID != 1 || x.Projects[1].RepositoryID != 3 || x.Concepts[0].Key != "a" {
		t.Fatal("ordering")
	}
	a.Summary.Text = "changed"
	a.EvidenceRefs = []EvidenceRef{{a.RepositoryID, "repository_metadata", "description"}}
	z, e := NewSnapshot([]Project{a}, nil)
	if e != nil || z.Projects[0].Fingerprint == x.Projects[0].Fingerprint || len(z.Projects) != 1 {
		t.Fatal("update")
	}
	if _, e := NewSnapshot([]Project{a, a}, nil); e == nil {
		t.Fatal("duplicate id")
	}
	if _, e := NewSnapshot([]Project{makeProject(t, 1, "same", Standard), makeProject(t, 2, "SAME", Standard)}, nil); e == nil {
		t.Fatal("duplicate name")
	}
	featured := []Project{}
	for i := 0; i < 21; i++ {
		featured = append(featured, makeProject(t, int64(i+1), fmt.Sprintf("r%d", i), Featured))
	}
	if _, e := NewSnapshot(featured, nil); e == nil {
		t.Fatal("featured limit")
	}
	if _, e := NewSnapshot(nil, nil); e != nil {
		t.Fatal("empty snapshot", e)
	}
}
func TestSnapshotInvalid(t *testing.T) {
	s, e := NewSnapshot([]Project{makeProject(t, 1, "a", Featured), makeProject(t, 2, "b", Standard)}, []Concept{{"a", "A", "Concept", "owner_managed"}, {"b", "B", "Concept", "owner_managed"}})
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(s)
	for _, edit := range []func(*Snapshot){
		func(s *Snapshot) { s.SchemaVersion = 2 }, func(s *Snapshot) { s.OwnerID = 0 }, func(s *Snapshot) { s.Projects = nil },
		func(s *Snapshot) { s.Concepts[0], s.Concepts[1] = s.Concepts[1], s.Concepts[0] },
		func(s *Snapshot) {
			s.Projects[0].Category = "unknown"
			s.Projects[0].Fingerprint = Fingerprint(s.Projects[0])
		},
		func(s *Snapshot) {
			s.Projects[0].SourceRevision = new(string)
			s.Projects[0].Fingerprint = Fingerprint(s.Projects[0])
		},
		func(s *Snapshot) {
			s.Projects[0].FullName = "wrong"
			s.Projects[0].Fingerprint = Fingerprint(s.Projects[0])
		},
		func(s *Snapshot) {
			s.Projects[0].URL = "http://example.org"
			s.Projects[0].Fingerprint = Fingerprint(s.Projects[0])
		},
		func(s *Snapshot) {
			s.Projects[0].Summary.Kind = "AI"
			s.Projects[0].Fingerprint = Fingerprint(s.Projects[0])
		},
		func(s *Snapshot) { s.Projects[0].Fingerprint = "fake" },
		func(s *Snapshot) { s.Projects[0], s.Projects[1] = s.Projects[1], s.Projects[0] },
	} {
		var v Snapshot
		if json.Unmarshal(raw, &v) != nil {
			t.Fatal("fixture")
		}
		edit(&v)
		if v.Validate() == nil {
			t.Fatal("invalid snapshot")
		}
	}
}
