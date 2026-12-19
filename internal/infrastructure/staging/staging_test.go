package staging

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/sherzot/sherzot/internal/application"
)

func candidate(t *testing.T) application.Candidate {
	t.Helper()
	c, e := application.NewCandidate([]application.Artifact{{Path: application.ReadmePath, Content: []byte("readme")}, {Path: application.SVGPath, Content: []byte("svg")}, {Path: application.SnapshotPath, Content: []byte("snapshot")}})
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func TestStageRoundTrip(t *testing.T) {
	ctx := context.Background()
	c := candidate(t)
	s := Store{}
	p := filepath.Join(t.TempDir(), "new")
	if e := s.Write(ctx, p, c); e != nil {
		t.Fatal(e)
	}
	if e := s.Validate(ctx, p, c); e != nil {
		t.Fatal(e)
	}
	if e := s.Write(ctx, p, c); e == nil {
		t.Fatal("overwrite")
	}
	if e := os.WriteFile(filepath.Join(p, application.ReadmePath), []byte("tamper"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := s.Validate(ctx, p, c); e == nil {
		t.Fatal("tampering accepted")
	}
}
func TestUnexpectedStageEntries(t *testing.T) {
	for _, kind := range []string{"file", "directory", "symlink", "short", "missing-manifest"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			c := candidate(t)
			s := Store{}
			parent := t.TempDir()
			p := filepath.Join(parent, "stage")
			if kind == "missing-manifest" {
				if e := os.Mkdir(p, 0700); e != nil {
					t.Fatal(e)
				}
			} else {
				if e := s.Write(ctx, p, c); e != nil {
					t.Fatal(e)
				}
				switch kind {
				case "file":
					if e := os.WriteFile(filepath.Join(p, "extra"), []byte("x"), 0600); e != nil {
						t.Fatal(e)
					}
				case "directory":
					if e := os.Mkdir(filepath.Join(p, "extra"), 0700); e != nil {
						t.Fatal(e)
					}
				case "symlink":
					if e := os.Symlink(parent, filepath.Join(p, "escape")); e != nil {
						t.Fatal(e)
					}
				case "short":
					if e := os.WriteFile(filepath.Join(p, application.ReadmePath), []byte("r"), 0600); e != nil {
						t.Fatal(e)
					}
				}
			}
			if e := s.Validate(ctx, p, c); e == nil {
				t.Fatal("accepted invalid stage")
			}
		})
	}
}
func TestStagePaths(t *testing.T) {
	s := Store{}
	c := candidate(t)
	ctx := context.Background()
	parent := t.TempDir()
	alias := filepath.Join(parent, "alias")
	if e := os.Symlink(parent, alias); e != nil {
		t.Fatal(e)
	}
	repo := filepath.Join(parent, "repo")
	if e := os.MkdirAll(filepath.Join(repo, ".git"), 0700); e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{"relative", parent + "/../bad", filepath.Join(parent, "missing", "stage"), filepath.Join(alias, "stage"), filepath.Join(repo, "stage"), "/"} {
		if e := s.Write(ctx, p, c); e == nil {
			t.Fatalf("unsafe output: %s", p)
		}
	}
	if e := s.Validate(ctx, alias, c); e == nil {
		t.Fatal("symlink root")
	}
	c.Manifest = []byte("fake")
	if e := s.Write(ctx, filepath.Join(parent, "new"), c); e == nil {
		t.Fatal("manifest mismatch")
	}
	if e := s.Validate(ctx, parent, c); e == nil {
		t.Fatal("manifest mismatch")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := s.Write(ctx, filepath.Join(parent, "cancel"), candidate(t)); e == nil {
		t.Fatal("cancelled")
	}
	if e := s.Validate(ctx, parent, candidate(t)); e == nil {
		t.Fatal("cancelled")
	}
	// Direct adapter defense: no overwrites and no symlink parent.
	root, e := os.OpenRoot(parent)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	if e := exclusive(root, application.Artifact{Path: "alias/x", Content: []byte("x")}); e == nil {
		t.Fatal("symlink parent")
	}
	if e := exclusive(root, application.Artifact{Path: "missing/x", Content: []byte("x")}); e == nil {
		t.Fatal("missing parent")
	}
	a := application.Artifact{Path: "test", Content: []byte("x")}
	if e := exclusive(root, a); e != nil {
		t.Fatal(e)
	}
	if e := exclusive(root, a); e == nil {
		t.Fatal("existing file")
	}
}
func TestBoundedInput(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "file")
	if e := os.WriteFile(p, []byte("abc"), 0600); e != nil {
		t.Fatal(e)
	}
	b, e := ReadInput(p, 3)
	if e != nil || string(b) != "abc" {
		t.Fatal(e)
	}
	link := filepath.Join(d, "link")
	if e := os.Symlink(p, link); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{link, d, filepath.Join(d, "missing"), p} {
		if _, e := ReadInput(path, 2); e == nil {
			t.Fatal("unsafe or oversized input")
		}
	}
}
