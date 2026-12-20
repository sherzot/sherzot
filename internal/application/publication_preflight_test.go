package application_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/domain"
	"github.com/sherzot/sherzot/internal/infrastructure/evidencejson"
	"github.com/sherzot/sherzot/internal/infrastructure/render"
)

func pfFixture(t *testing.T) (application.PublicationPreflight, application.PublicationBaseline, domain.EnrichedSnapshot) {
	t.Helper()
	ctx := context.Background()
	read := func(p string) []byte {
		b, err := os.ReadFile("../../testdata/evidence/" + p)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	codec := evidencejson.JSON{}
	b := read("golden/data/profile-sync/snapshot.json")
	s, err := codec.Load(ctx, b)
	if err != nil {
		t.Fatal(err)
	}
	return application.PublicationPreflight{
		Preview: application.EnrichedPreview{Renderer: render.Renderer{}, Codec: codec},
		ValidateStage: func(_ context.Context, c application.Candidate) error {
			if len(c.Artifacts) != 3 || !bytes.Contains(c.Manifest, []byte(`"preview_only":true`)) {
				return application.ErrArtifact
			}
			return nil
		},
	}, application.PublicationBaseline{Readme: read("README.source.md")}, s
}

func pfExisting(t *testing.T, p application.PublicationPreflight, b application.PublicationBaseline, s domain.EnrichedSnapshot) application.PublicationBaseline {
	t.Helper()
	c, err := p.Preview.Plan(context.Background(), b.Readme, s)
	if err != nil {
		t.Fatal(err)
	}
	return application.PublicationBaseline{Readme: c.Artifacts[0].Content, SVG: c.Artifacts[1].Content, Snapshot: c.Artifacts[2].Content}
}

func pfPlan(t *testing.T, p application.PublicationPreflight, b application.PublicationBaseline, s domain.EnrichedSnapshot) (application.PreflightReport, []byte) {
	t.Helper()
	out, err := p.Plan(context.Background(), strings.Repeat("a", 40), strings.Repeat("b", 40), b, s)
	var report application.PreflightReport
	if err != nil || len(out) > application.MaxPreflightReport || json.Unmarshal(out, &report) != nil || len(report.Files) != 3 || !report.PreviewOnly || report.SchemaVersion != 1 {
		t.Fatalf("invalid report: %v", err)
	}
	return report, out
}

func pfHash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func pfChanged(t *testing.T, old domain.EnrichedSnapshot, projects []domain.Project) domain.EnrichedSnapshot {
	t.Helper()
	inv, err := domain.NewSnapshot(projects, old.Inventory.Concepts)
	if err != nil {
		t.Fatal(err)
	}
	entries := make([]domain.EnrichedEntry, 0, len(projects))
	for _, p := range inv.Projects {
		var entry domain.EnrichedEntry
		for _, e := range old.Entries {
			if e.RepositoryID == p.RepositoryID {
				entry = e
				break
			}
		}
		if entry.RepositoryID == 0 {
			reason := "ineligible"
			if domain.Eligible(p) {
				reason = "no_safe_evidence"
			}
			entry = domain.MetadataEntry(p, reason)
		} else {
			entry.Seal(p)
		}
		entries = append(entries, entry)
	}
	s, err := domain.NewEnrichedSnapshot(inv, entries)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPublicationPreflightFirstAndNoOp(t *testing.T) {
	p, b, s := pfFixture(t)
	existing := pfExisting(t, p, b, s)
	initial, raw := pfPlan(t, p, b, s)
	_, repeat := pfPlan(t, p, b, s)
	if !bytes.Equal(raw, repeat) || initial.Status != "changes_proposed" || initial.BaselineCommit != strings.Repeat("a", 40) || initial.BaselineTree != strings.Repeat("b", 40) {
		t.Fatal("not deterministic")
	}
	c, err := p.Preview.Plan(context.Background(), b.Readme, s)
	if err != nil || initial.CandidateManifestSHA256 != pfHash(c.Manifest) {
		t.Fatal("manifest digest")
	}
	for i, f := range initial.Files {
		if f.Path != c.Artifacts[i].Path || f.AfterSHA256 != pfHash(c.Artifacts[i].Content) {
			t.Fatal("wrong path/digest")
		}
		if i == 0 {
			if f.Operation != "modify" || f.BeforeSHA256 == nil || *f.BeforeSHA256 != pfHash(b.Readme) {
				t.Fatal("README operation")
			}
		} else if f.Operation != "add" || f.BeforeSHA256 != nil {
			t.Fatal("initial add")
		}
	}
	noOp, _ := pfPlan(t, p, existing, s)
	if noOp.Status != "no_change" {
		t.Fatal("no-op not detected")
	}
	for _, f := range noOp.Files {
		if f.Operation != "unchanged" || f.BeforeSHA256 == nil || *f.BeforeSHA256 != f.AfterSHA256 {
			t.Fatal("unexpected change")
		}
	}
}

func TestPublicationPreflightChangesAndRedaction(t *testing.T) {
	p, b, s := pfFixture(t)
	existing := pfExisting(t, p, b, s)
	ctx := context.Background()
	cp := func() []domain.Project { return append([]domain.Project(nil), s.Inventory.Projects...) }
	t.Run("snapshot-only", func(t *testing.T) {
		ps := cp()
		ps[0].Topics = []string{"new-topic"}
		r, _ := pfPlan(t, p, existing, pfChanged(t, s, ps))
		if r.Status != "changes_proposed" || r.Files[0].Operation != "unchanged" || r.Files[1].Operation != "unchanged" || r.Files[2].Operation != "modify" {
			t.Fatal("wrong single-path change")
		}
	})
	t.Run("stable-id-rename", func(t *testing.T) {
		ps := cp()
		ps[0].FullName = "sherzot/renamed-public-project"
		ps[0].URL = "https://github.com/" + ps[0].FullName
		r, _ := pfPlan(t, p, existing, pfChanged(t, s, ps))
		if r.Status != "changes_proposed" || r.Files[0].Operation != "modify" || r.Files[2].Operation != "modify" {
			t.Fatal("rename not detected")
		}
	})
	t.Run("addition", func(t *testing.T) {
		ps := cp()
		r, err := domain.ProjectFromRepository(domain.Repository{ID: 987654321, OwnerID: domain.OwnerID, Owner: domain.Owner, Name: "new-public-project", FullName: "sherzot/new-public-project", URL: "https://github.com/sherzot/new-public-project", Visibility: "public", DefaultBranch: "main", Topics: []string{}}, domain.Standard)
		if err != nil {
			t.Fatal(err)
		}
		report, _ := pfPlan(t, p, existing, pfChanged(t, s, append(ps, r)))
		if report.Files[0].Operation != "modify" || report.Files[2].Operation != "modify" {
			t.Fatal("new project not detected")
		}
	})
	t.Run("removal", func(t *testing.T) {
		s := pfChanged(t, s, cp()[1:])
		out, err := p.Plan(ctx, strings.Repeat("a", 40), strings.Repeat("b", 40), existing, s)
		if !errors.Is(err, application.ErrRedactionRequired) || len(out) != 0 {
			t.Fatal("removal did not fail closed")
		}
	})
}

func TestPublicationPreflightRejects(t *testing.T) {
	p, b, s := pfFixture(t)
	existing := pfExisting(t, p, b, s)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	bad := func(p application.PublicationPreflight, old application.PublicationBaseline, current domain.EnrichedSnapshot, base, tree string, c context.Context) {
		t.Helper()
		out, err := p.Plan(c, base, tree, old, current)
		if !errors.Is(err, application.ErrPreflight) || len(out) != 0 {
			t.Fatal("invalid preflight accepted")
		}
	}
	a, z := strings.Repeat("a", 40), strings.Repeat("b", 40)
	for _, tc := range []struct {
		name string
		old  application.PublicationBaseline
	}{
		{"missing-readme", application.PublicationBaseline{}},
		{"initial-tamper", application.PublicationBaseline{Readme: append([]byte("wrong"), b.Readme...)}},
		{"partial-pair", application.PublicationBaseline{Readme: b.Readme, SVG: []byte("svg")}},
		{"oversize-readme", application.PublicationBaseline{Readme: make([]byte, application.MaxReadme+1)}},
		{"oversize-svg", application.PublicationBaseline{Readme: b.Readme, SVG: make([]byte, application.MaxSVG+1), Snapshot: []byte("x")}},
		{"oversize-snapshot", application.PublicationBaseline{Readme: b.Readme, SVG: []byte("svg"), Snapshot: make([]byte, domain.MaxEvidenceBytes+1)}},
		{"bad-prior", application.PublicationBaseline{Readme: existing.Readme, SVG: existing.SVG, Snapshot: []byte("{}")}},
		{"bad-prior-svg", application.PublicationBaseline{Readme: existing.Readme, SVG: []byte("tamper"), Snapshot: existing.Snapshot}},
		{"bad-prior-readme", application.PublicationBaseline{Readme: append([]byte("tamper"), existing.Readme...), SVG: existing.SVG, Snapshot: existing.Snapshot}},
		{"not-rendered-prior", application.PublicationBaseline{Readme: b.Readme, SVG: existing.SVG, Snapshot: existing.Snapshot}},
	} {
		t.Run(tc.name, func(t *testing.T) { bad(p, tc.old, s, a, z, context.Background()) })
	}
	for _, sha := range []string{"", strings.Repeat("0", 40), strings.Repeat("A", 40), strings.Repeat("x", 40), "a"} {
		bad(p, b, s, sha, z, context.Background())
		bad(p, b, s, a, sha, context.Background())
	}
	bad(p, b, s, a, z, ctx)
	bad(p, b, domain.EnrichedSnapshot{}, a, z, context.Background())
	bad(application.PublicationPreflight{}, b, s, a, z, context.Background())
	p.ValidateStage = func(context.Context, application.Candidate) error { return errors.New("secret sentinel") }
	bad(p, b, s, a, z, context.Background())
}

func TestPublicationRedactionDoesNotInvokeStageValidation(t *testing.T) {
	p, b, s := pfFixture(t)
	existing := pfExisting(t, p, b, s)
	p.ValidateStage = func(context.Context, application.Candidate) error {
		t.Fatal("stage must not mask redaction")
		return application.ErrPreflight
	}
	removed := pfChanged(t, s, append([]domain.Project(nil), s.Inventory.Projects[1:]...))
	out, err := p.Plan(context.Background(), strings.Repeat("a", 40), strings.Repeat("b", 40), existing, removed)
	if !errors.Is(err, application.ErrRedactionRequired) || len(out) != 0 {
		t.Fatal("redaction not prioritized")
	}
}
