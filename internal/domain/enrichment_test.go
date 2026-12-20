package domain

import (
	"reflect"
	"testing"
)

func TestEnrichedContract(t *testing.T) {
	p := fixtureProject(t)
	s := fixtureSource(p, "README.md")
	f := NewFact(DocumentedFact, s, "heading", 1, "Overview")
	g := NewFact(PlannedFact, s, "heading", 2, "Roadmap")
	e, err := PinnedEntry(p, revision, []PinnedSource{s}, []Fact{f, g})
	if err != nil || !e.Valid(p) {
		t.Fatal(err)
	}
	reversed, err := PinnedEntry(p, revision, []PinnedSource{s}, []Fact{g, f})
	if err != nil || !reflect.DeepEqual(e, reversed) {
		t.Fatal("ordering")
	}
	inventory, err := NewSnapshot([]Project{p}, []Concept{})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := NewEnrichedSnapshot(inventory, []EnrichedEntry{e})
	if err != nil || snap.Validate() != nil {
		t.Fatal(err)
	}
	for _, mut := range []func(*EnrichedEntry){func(e *EnrichedEntry) { e.RepositoryID++ }, func(e *EnrichedEntry) { e.SourceRevision = nil }, func(e *EnrichedEntry) { e.SummaryText = "false" }, func(e *EnrichedEntry) { e.SelectedFactIDs = []string{"forged"} }, func(e *EnrichedEntry) { e.Sources = nil }, func(e *EnrichedEntry) { e.Facts = nil }, func(e *EnrichedEntry) { e.EvidenceState = "unknown" }, func(e *EnrichedEntry) { e.ReasonCode = "bad" }, func(e *EnrichedEntry) { e.Facts = append(e.Facts, e.Facts[0]) }} {
		c := e
		mut(&c)
		c.Seal(p)
		if c.Valid(p) {
			t.Fatal("invalid entry")
		}
	}
	copy := snap
	copy.Entries = nil
	if copy.Validate() == nil {
		t.Fatal("entry count")
	}
	for _, reason := range []string{"budget", "no_safe_evidence", "revision_unavailable"} {
		v := MetadataEntry(p, reason)
		if !v.Valid(p) || v.SourceRevision != nil {
			t.Fatal(reason)
		}
	}
	if MetadataEntry(p, "ineligible").Valid(p) || MetadataEntry(p, "bad").Valid(p) {
		t.Fatal("reason")
	}
	p.Category = Archived
	p.Fingerprint = Fingerprint(p)
	if !MetadataEntry(p, "ineligible").Valid(p) || e.Valid(p) {
		t.Fatal("category")
	}
	p = fixtureProject(t)
	p.Summary.Text = "changed"
	p.Fingerprint = Fingerprint(p)
	changed, err := PinnedEntry(p, revision, []PinnedSource{s}, []Fact{f, g})
	if err != nil || e.CacheKey == changed.CacheKey {
		t.Fatal("cache")
	}
	no, err := PinnedEntry(p, revision, nil, nil)
	if err != nil || no.SourceRevision != nil {
		t.Fatal("fallback")
	}
	if _, err = PinnedEntry(p, revision, []PinnedSource{s}, []Fact{{}}); err == nil {
		t.Fatal("invalid facts")
	}
}

func TestCacheRevisionAndRename(t *testing.T) {
	p := fixtureProject(t)
	s := fixtureSource(p, "README.md")
	f := NewFact(DocumentedFact, s, "heading", 1, "Overview")
	a, err := PinnedEntry(p, revision, []PinnedSource{s}, []Fact{f})
	if err != nil {
		t.Fatal(err)
	}
	for _, mut := range []func(*PinnedSource){func(s *PinnedSource) { s.Revision = treeHash }, func(s *PinnedSource) { s.ContentSHA256 = Digest([]byte("changed")) }, func(s *PinnedSource) { s.BlobSHA = treeHash }} {
		other := s
		mut(&other)
		g := NewFact(DocumentedFact, other, "heading", 1, "Overview")
		b, err := PinnedEntry(p, other.Revision, []PinnedSource{other}, []Fact{g})
		if err != nil || a.CacheKey == b.CacheKey {
			t.Fatal("source cache", err)
		}
	}
	p.FullName = "sherzot/new-name"
	p.URL = "https://github.com/sherzot/new-name"
	p.Fingerprint = Fingerprint(p)
	b, err := PinnedEntry(p, revision, []PinnedSource{s}, []Fact{f})
	if err != nil || a.RepositoryID != b.RepositoryID || a.CacheKey == b.CacheKey {
		t.Fatal("rename", err)
	}
}
