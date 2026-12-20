package domain

import (
	"strings"
	"testing"
)

var revision = strings.Repeat("a", 40)
var treeHash = strings.Repeat("b", 40)
var blobHash = strings.Repeat("c", 40)

func fixtureProject(t *testing.T) Project {
	t.Helper()
	p, e := ProjectFromRepository(Repository{ID: 123, OwnerID: OwnerID, Owner: Owner, Name: "sample", FullName: Owner + "/sample", URL: "https://github.com/" + Owner + "/sample", Visibility: "public", DefaultBranch: "main", Description: "Metadata", Topics: []string{}}, Featured)
	if e != nil {
		t.Fatal(e)
	}
	p.Fingerprint = Fingerprint(p)
	return p
}
func fixtureSource(p Project, path string) PinnedSource {
	return PinnedSource{OwnerID: OwnerID, RepositoryID: p.RepositoryID, Revision: revision, TreeSHA: treeHash, Path: path, Mode: "100644", BlobSHA: blobHash, Size: 100, ContentSHA256: Digest([]byte("sample"))}
}
func TestEvidenceRef(t *testing.T) {
	p := fixtureProject(t)
	s := fixtureSource(p, "README.md")
	if !s.Validate(p, revision) || !IsSHA(revision) || len(ReadmePaths()) != 3 || len(ManifestPaths()) != 8 || PathLimit("go.mod") != MaxManifestEvidence || PathLimit("nested/README.md") != 0 {
		t.Fatal("valid source")
	}
	for _, mut := range []func(*PinnedSource){func(s *PinnedSource) { s.OwnerID++ }, func(s *PinnedSource) { s.RepositoryID++ }, func(s *PinnedSource) { s.Revision = treeHash }, func(s *PinnedSource) { s.TreeSHA = "bad" }, func(s *PinnedSource) { s.ContentSHA256 = "bad" }, func(s *PinnedSource) { s.BlobSHA = "bad" }, func(s *PinnedSource) { s.Mode = "120000" }, func(s *PinnedSource) { s.Path = "../README.md" }, func(s *PinnedSource) { s.Size = 0 }, func(s *PinnedSource) { s.Size = MaxReadmeEvidence + 1 }} {
		c := s
		mut(&c)
		if c.Validate(p, revision) {
			t.Fatal("invalid source")
		}
	}
	r := &ReleaseEvidence{ID: 1, Tag: "v1.2.3", Commit: revision}
	rel := PinnedSource{OwnerID: OwnerID, RepositoryID: p.RepositoryID, Revision: revision, TreeSHA: treeHash, Release: r, ContentSHA256: CanonicalDigest(r)}
	if !rel.Validate(p, revision) {
		t.Fatal("release")
	}
	for _, tag := range []string{"", "../x", "v1/x", "bad.lock", "a..b", strings.Repeat("a", 129), "secret"} {
		c := *r
		c.Tag = tag
		if c.Validate(revision) {
			t.Fatalf("tag %q", tag)
		}
	}
	rel.ContentSHA256 = Digest(nil)
	if rel.Validate(p, revision) {
		t.Fatal("release digest")
	}
}
