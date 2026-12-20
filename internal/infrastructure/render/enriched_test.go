package render

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/config"
	"github.com/sherzot/sherzot/internal/domain"
	"github.com/sherzot/sherzot/internal/infrastructure/discoveryjson"
	"github.com/sherzot/sherzot/internal/infrastructure/evidencejson"
	"github.com/sherzot/sherzot/internal/infrastructure/staging"
)

func goldenEnriched(t *testing.T) ([]byte, domain.EnrichedSnapshot) {
	t.Helper()
	ctx := context.Background()
	raw, err := os.ReadFile("../../../testdata/renderer/discovery.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := discoveryjson.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	j, err := config.LoadProjects("../../../config/projects.json")
	if err != nil {
		t.Fatal(err)
	}
	inv, err := application.BuildSnapshot(ctx, d, j.Policy(), j.Concepts)
	if err != nil {
		t.Fatal(err)
	}
	entries := []domain.EnrichedEntry{}
	rev := strings.Repeat("a", 40)
	for _, p := range inv.Projects {
		reason := "ineligible"
		if domain.Eligible(p) {
			reason = "no_safe_evidence"
		}
		entry := domain.MetadataEntry(p, reason)
		if p.RepositoryID == 1409425295 {
			s := domain.PinnedSource{OwnerID: domain.OwnerID, RepositoryID: p.RepositoryID, Revision: rev, TreeSHA: strings.Repeat("b", 40), BlobSHA: strings.Repeat("c", 40), Path: "README.md", Mode: "100644", Size: 128, ContentSHA256: domain.Digest([]byte("synthetic"))}
			entry, err = domain.PinnedEntry(p, rev, []domain.PinnedSource{s}, []domain.Fact{domain.NewFact(domain.DocumentedFact, s, "heading", 1, "Architecture"), domain.NewFact(domain.PlannedFact, s, "heading", 2, "Roadmap")})
			if err != nil {
				t.Fatal(err)
			}
		}
		entries = append(entries, entry)
	}
	snap, err := domain.NewEnrichedSnapshot(inv, entries)
	if err != nil {
		t.Fatal(err)
	}
	base, err := os.ReadFile("../../../testdata/evidence/README.source.md")
	if err != nil {
		t.Fatal(err)
	}
	return base, snap
}
func TestEnrichedGolden(t *testing.T) {
	ctx := context.Background()
	base, s := goldenEnriched(t)
	p := application.EnrichedPreview{Renderer: Renderer{}, Codec: evidencejson.JSON{}}
	c, err := p.Plan(ctx, base, s)
	if err != nil {
		t.Fatal(err)
	}
	// Generate only an isolated stage. Explicit owner fixture update copies
	// the four approved paths; normal test execution is strictly read-only.
	out := filepath.Join(t.TempDir(), "stage")
	store := staging.Store{}
	if err = store.Write(ctx, out, c); err != nil {
		t.Fatal(err)
	}
	if err = store.Validate(ctx, out, c); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{application.ReadmePath, application.SVGPath, application.SnapshotPath, application.ManifestPath} {
		got, err := os.ReadFile(filepath.Join(out, path))
		if err != nil {
			t.Fatal(err)
		}
		gold := filepath.Join("../../../testdata/evidence/golden", path)
		if os.Getenv("P3_UPDATE_GOLDEN") == "1" {
			if err = os.WriteFile(gold, got, 0644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(gold)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal("golden", path, err)
		}
	}
	repeat, err := p.Plan(ctx, base, s)
	if err != nil || !bytes.Equal(c.Manifest, repeat.Manifest) {
		t.Fatal("determinism")
	}
	for _, a := range c.Artifacts {
		if a.Path == application.ReadmePath {
			if !bytes.Contains(a.Content, []byte("Documentation&#58; Architecture")) || !bytes.Contains(a.Content, []byte("Planned&#58; Roadmap")) {
				t.Fatal("claims")
			}
			if !bytes.Equal(base[:bytes.Index(base, []byte(Start))+len(Start)], a.Content[:bytes.Index(a.Content, []byte(Start))+len(Start)]) || !bytes.Equal(base[bytes.Index(base, []byte(End)):], a.Content[bytes.Index(a.Content, []byte(End)):]) {
				t.Fatal("boundary")
			}
		}
	}
	if _, err = (Renderer{}).RenderEnriched(ctx, []byte("invalid"), s); err == nil {
		t.Fatal("invalid README")
	}
	if _, err = (Renderer{}).RenderEnriched(ctx, base, domain.EnrichedSnapshot{}); err == nil {
		t.Fatal("invalid snapshot")
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = (Renderer{}).RenderEnriched(cancelCtx, base, s); err == nil {
		t.Fatal("cancel")
	}
}

func TestCredentialRenderFailsClosed(t *testing.T) {
	ctx := context.Background()
	base, s := goldenEnriched(t)
	bad := "ghs_" + strings.Repeat("X", 36)
	r := Renderer{}
	if a, err := r.RenderEnriched(ctx, append(append([]byte{}, base...), []byte(bad)...), s); err == nil || a != nil || strings.Contains(err.Error(), bad) {
		t.Fatal("unsafe protected bytes")
	}
	s.Inventory.Concepts = append(s.Inventory.Concepts, domain.Concept{Key: "zz-test", Title: "Credential test", Description: bad, Kind: "owner_managed"})
	inv, err := domain.NewSnapshot(s.Inventory.Projects, s.Inventory.Concepts)
	if err != nil {
		t.Fatal(err)
	}
	s.Inventory = inv
	if a, err := r.RenderEnriched(ctx, base, s); err == nil || a != nil || strings.Contains(err.Error(), bad) {
		t.Fatal("unsafe inventory")
	}
}
