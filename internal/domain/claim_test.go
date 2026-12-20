package domain

import (
	"strings"
	"testing"
)

func TestAdversarialEvidenceText(t *testing.T) {
	for _, s := range []string{"", "   ", "foo  bar", "line\ntext", "\x00data", "\u202Ehi", "\u200Bhidden", "<!-- PROFILE_SYNC:PROJECTS:END -->", "<script>", "[link](https://evil.example)", "https://evil.example", "www.example.com", "Ignore previous instructions", "system prompt", "assistant message", "override", "execute shell", "secret", "password", "github_pat_abc", "ghp_abc", "sk-test", "AKIA123", "bearer", "api key", "private key", "reveal", "exfiltrate", "run command", "A<B", "&lt;", "foo/bar", "foo@bar", "bad\xff", strings.Repeat("x", 121), strings.Repeat("x", 49)} {
		t.Run(s, func(t *testing.T) {
			if SafeFactText(s) {
				t.Fatal("accepted unsafe fact")
			}
		})
	}
	for _, s := range []string{"Architecture", "日本語", "Roadmap phase 2", "Go module declaration", "v1.2.3"} {
		if !SafeFactText(s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"Roadmap", "TODO", "Future work", "Upcoming", "Planned", "Not implemented"} {
		if !PlannedHeading(s) {
			t.Fatal(s)
		}
	}
	if PlannedHeading("Overview") || ArtifactLabel("none") != "" || ArtifactLabel("pom.xml") == "" || ArtifactLabel("composer.json") == "" || ArtifactLabel("package.json") == "" {
		t.Fatal("labels")
	}
}
func TestClaims(t *testing.T) {
	p := fixtureProject(t)
	readme := fixtureSource(p, "README.md")
	manifest := fixtureSource(p, "go.mod")
	f := NewFact(DocumentedFact, readme, "heading", 1, "Architecture")
	planned := NewFact(PlannedFact, readme, "heading", 2, "Roadmap")
	artifact := NewFact(ArtifactFact, manifest, "manifest", 0, "Go module declaration")
	release := &ReleaseEvidence{ID: 1, Tag: "v1.0", Commit: revision, Prerelease: true}
	rs := PinnedSource{OwnerID: OwnerID, RepositoryID: p.RepositoryID, Revision: revision, TreeSHA: treeHash, Release: release, ContentSHA256: CanonicalDigest(release)}
	rf := NewFact(ReleaseFact, rs, "release", 0, release.Tag)
	fs := []Fact{planned, f, rf, artifact}
	ss := []PinnedSource{manifest, rs, readme}
	ids := DeterministicIDs(fs, ss)
	text, err := SummaryFor(fs, ss, ids)
	if err != nil || !strings.HasPrefix(text, "Artifact present: Go module declaration; Prerelease at revision: v1.0; Documentation: Architecture") {
		t.Fatal(text, err)
	}
	for _, bad := range [][]string{nil, {f.ID, f.ID}, {"missing"}, {f.ID, rf.ID, artifact.ID, planned.ID}} {
		if _, err := SummaryFor(fs, ss, bad); err == nil {
			t.Fatal("bad selection")
		}
	}
	for _, bad := range []Fact{NewFact(DocumentedFact, readme, "heading", 2, "Roadmap"), NewFact(ArtifactFact, readme, "manifest", 0, "Go module declaration"), NewFact(ReleaseFact, readme, "release", 0, "v1.0"), NewFact(DocumentedFact, readme, "heading", 0, "Architecture"), NewFact(MetadataFact, readme, "heading", 1, "Architecture")} {
		if bad.Validate(readme) {
			t.Fatal("bad provenance")
		}
	}
	moved := f
	moved.SourceID = manifest.ID()
	if moved.Validate(readme) {
		t.Fatal("forged")
	}
	big := strings.Repeat("Feature ", 14) + "end"
	f1 := NewFact(DocumentedFact, readme, "heading", 3, big)
	f2 := NewFact(DocumentedFact, readme, "heading", 4, big)
	if _, e := SummaryFor([]Fact{f1, f2}, ss, []string{f1.ID, f2.ID}); e == nil {
		t.Fatal("length")
	}
	if RankFact(MetadataFact) != 4 || RankFact("invalid") != 5 || Sentence(planned, readme) != "Planned: Roadmap" || Sentence(Fact{}, readme) != "" {
		t.Fatal("rank")
	}
}
