package domain

import (
	"reflect"
	"strings"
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

func TestCredentialSnapshotAndPolicyKey(t *testing.T) {
	p := fixtureProject(t)
	e := MetadataEntry(p, "budget")
	// Reconstruct the retired key exactly, then reseal the old fingerprint.
	oldKey := CanonicalDigest(struct {
		Schema                                                   int
		Generator, Extractor, Selection, Provider, Model, Prompt string
		OwnerID, RepoID                                          int64
		Metadata                                                 string
		Revision                                                 *string
		Sources                                                  []PinnedSource
		Facts                                                    []Fact
		Reason                                                   string
	}{EvidenceSchema, EvidenceGenerator, "root-allowlist-v1", "rank-v1", "deterministic", "none", "none", OwnerID, p.RepositoryID, p.Fingerprint, e.SourceRevision, e.Sources, e.Facts, e.ReasonCode})
	if e.CacheKey == oldKey {
		t.Fatal("policy cache not invalidated")
	}
	old := e
	old.CacheKey = oldKey
	old.Fingerprint = old.fingerprint()
	if old.Valid(p) {
		t.Fatal("retired cache accepted")
	}
	bad := "ghs_" + strings.Repeat("X", 36)
	for _, cat := range Categories() {
		for _, mut := range []func(*Project){func(v *Project) { v.Summary.Text = bad }, func(v *Project) { v.Topics = []string{strings.ToLower(bad)} }, func(v *Project) { v.Language = bad }, func(v *Project) { v.DefaultBranch = bad }, func(v *Project) { v.FullName = Owner + "/" + bad; v.URL = "https://github.com/" + v.FullName }} {
			q := p
			q.Category = cat
			mut(&q)
			q.Fingerprint = Fingerprint(q)
			reason := "ineligible"
			if Eligible(q) {
				reason = "budget"
			}
			inv, err := NewSnapshot([]Project{q}, []Concept{})
			if err != nil {
				t.Fatal("v1 compatibility", err)
			}
			m := MetadataEntry(q, reason)
			if _, err := NewEnrichedSnapshot(inv, []EnrichedEntry{m}); err == nil || m.Valid(q) {
				t.Fatal("unsafe metadata")
			}
			if _, err := PinnedEntry(q, revision, nil, nil); err == nil {
				t.Fatal("unsafe fallback")
			}
		}
	}
	inv, err := NewSnapshot([]Project{p}, []Concept{{Key: "test", Title: "Test", Description: bad, Kind: "owner_managed"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewEnrichedSnapshot(inv, []EnrichedEntry{e}); err == nil {
		t.Fatal("unsafe concept")
	}
	s := fixtureSource(p, "README.md")
	f := NewFact(DocumentedFact, s, "heading", 1, bad)
	if _, err := PinnedEntry(p, revision, []PinnedSource{s}, []Fact{f}); err == nil {
		t.Fatal("unsafe fact")
	}
	e.SummaryText = bad
	e.Seal(p)
	if e.Valid(p) {
		t.Fatal("resealed unsafe summary")
	}
}
