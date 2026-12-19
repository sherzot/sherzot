package render

import (
	"bytes"
	"context"
	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/config"
	"github.com/sherzot/sherzot/internal/domain"
	"github.com/sherzot/sherzot/internal/infrastructure/discoveryjson"
	"github.com/sherzot/sherzot/internal/infrastructure/snapshot"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureInput(t *testing.T) application.RenderInput {
	t.Helper()
	raw, e := os.ReadFile("../../../testdata/renderer/discovery.json")
	if e != nil {
		t.Fatal(e)
	}
	d, e := discoveryjson.Decode(raw)
	if e != nil {
		t.Fatal(e)
	}
	j, e := config.LoadProjects("../../../config/projects.json")
	if e != nil {
		t.Fatal(e)
	}
	return application.RenderInput{Discovery: d, Readme: baseReadme(t), Policy: j.Policy(), Concepts: j.Concepts}
}
func plan(t *testing.T, in application.RenderInput) application.Candidate {
	t.Helper()
	p := application.Preview{Renderer: Renderer{}, Snapshots: snapshot.JSON{}}
	c, e := p.Plan(context.Background(), in)
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func TestGoldenPreview(t *testing.T) {
	in := fixtureInput(t)
	c := plan(t, in)
	for _, a := range append(c.Artifacts, application.Artifact{Path: application.ManifestPath, Content: c.Manifest}) {
		want, e := os.ReadFile(filepath.Join("../../../testdata/renderer/golden", a.Path))
		if e != nil || !bytes.Equal(want, a.Content) {
			t.Fatalf("golden mismatch: %s %v", a.Path, e)
		}
	}
	// Deliberately shuffle group and repository order.
	in.Discovery.Groups[0].Repositories[0], in.Discovery.Groups[0].Repositories[1] = in.Discovery.Groups[0].Repositories[1], in.Discovery.Groups[0].Repositories[0]
	in.Discovery.Groups[0], in.Discovery.Groups[4] = in.Discovery.Groups[4], in.Discovery.Groups[0]
	c2 := plan(t, in)
	if !bytes.Equal(c.Manifest, c2.Manifest) {
		t.Fatal("noncanonical")
	}
}
func TestPreviewEscaping(t *testing.T) {
	in := fixtureInput(t)
	in.Discovery.Groups[0].Repositories[0].Description = `<script>alert("X")</script> [evil](javascript:alert(1)) @everyone ![x](https://evil.invalid) & <foreignObject>`
	c := plan(t, in)
	for _, a := range c.Artifacts {
		switch a.Path {
		case application.ReadmePath:
			for _, s := range []string{"<script>", "javascript:", "@everyone", "![x](https://evil.invalid)", "<foreignObject>"} {
				if bytes.Contains(a.Content, []byte(s)) {
					t.Fatal("unescaped markdown")
				}
			}
			if !bytes.Contains(a.Content, []byte("&#60;script&#62;")) {
				t.Fatal("no escaped text")
			}
		case application.SVGPath:
			if ValidateSVG(a.Content) != nil || bytes.Contains(a.Content, []byte("<script>")) || !bytes.Contains(a.Content, []byte("&lt;script&gt;")) {
				t.Fatal("unescaped SVG")
			}
		}
	}
	in.Discovery.Groups[0].Repositories[0].Description = Start
	p := application.Preview{Renderer: Renderer{}, Snapshots: snapshot.JSON{}}
	if _, e := p.Plan(context.Background(), in); e == nil {
		t.Fatal("marker injection")
	}
}
func TestEmptyAndRenderErrors(t *testing.T) {
	in := fixtureInput(t)
	for i := range in.Discovery.Groups {
		in.Discovery.Groups[i].Repositories = []domain.Repository{}
	}
	in.Concepts = []domain.Concept{}
	s, e := application.BuildSnapshot(context.Background(), in.Discovery, in.Policy, in.Concepts)
	if e != nil {
		t.Fatal(e)
	}
	r := Renderer{}
	a, e := r.Render(context.Background(), in.Readme, s)
	if e != nil || len(a) != 2 || !bytes.Contains(a[0].Content, []byte("No public repositories")) {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := r.Render(ctx, in.Readme, s); e == nil {
		t.Fatal("cancel")
	}
	if _, e := r.Render(context.Background(), nil, s); e == nil {
		t.Fatal("marker")
	}
	s.SchemaVersion = 3
	if _, e := r.Render(context.Background(), in.Readme, s); e == nil {
		t.Fatal("snapshot")
	}
	if short(strings.Repeat("日", 49), 48) != strings.Repeat("日", 47)+"…" {
		t.Fatal("title bound")
	}
	if md("a@b.com") != "a&#64;b&#46;com" {
		t.Fatal("md")
	}
}

func TestMetadataChangeAndRemoval(t *testing.T) {
	in := fixtureInput(t)
	a := plan(t, in)
	in.Discovery.Groups[0].Repositories[0].Description = "Updated metadata description"
	b := plan(t, in)
	if bytes.Equal(a.Manifest, b.Manifest) {
		t.Fatal("metadata change did not affect artifacts")
	}
	in.Discovery.Groups[0].Repositories = in.Discovery.Groups[0].Repositories[1:]
	c := plan(t, in)
	for _, x := range c.Artifacts {
		if bytes.Contains(x.Content, []byte("1409425295")) || bytes.Contains(x.Content, []byte("github.com/sherzot/nexora")) {
			t.Fatal("removed repository reused")
		}
	}
}
