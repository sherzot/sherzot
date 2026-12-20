package publication

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/domain"
)

func put(t *testing.T, root, name string, b []byte, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLocalBaselineReadAndRecheck(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	p := put(t, root, application.ReadmePath, []byte("readme"), 0644)
	first, err := ReadBaseline(ctx, root)
	if err != nil || first.Recheck(ctx) != nil || first.Contents.SVG != nil || first.Contents.Snapshot != nil {
		t.Fatal("initial baseline")
	}
	put(t, root, application.SVGPath, []byte("svg"), 0644)
	if _, err := ReadBaseline(ctx, root); err == nil {
		t.Fatal("partial pair")
	}
	put(t, root, application.SnapshotPath, []byte("json"), 0644)
	current, err := ReadBaseline(ctx, root)
	if err != nil || current.Recheck(ctx) != nil || first.Recheck(ctx) == nil || !bytes.Equal(current.Contents.Readme, []byte("readme")) {
		t.Fatal("existing pair")
	}
	if os.WriteFile(p, []byte("change"), 0644) != nil || current.Recheck(ctx) == nil {
		t.Fatal("drift not detected")
	}
}

func TestBaselineRejectsUnsafeFiles(t *testing.T) {
	ctx := context.Background()
	for _, name := range []string{"missing", "empty", "mode", "executable", "setuid", "symlink", "hardlink", "fifo", "directory", "oversized", "parent-symlink", "generated-symlink", "generated-hardlink", "snapshot-size", "snapshot-without-svg"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			p := filepath.Join(root, application.ReadmePath)
			other := t.TempDir()
			switch name {
			case "missing":
			case "empty":
				put(t, root, application.ReadmePath, nil, 0644)
			case "mode":
				put(t, root, application.ReadmePath, []byte("x"), 0600)
			case "executable":
				put(t, root, application.ReadmePath, []byte("x"), 0755)
			case "setuid":
				put(t, root, application.ReadmePath, []byte("x"), 0644|os.ModeSetuid)
			case "symlink":
				if err := os.Symlink(put(t, other, "x", []byte("x"), 0644), p); err != nil {
					t.Fatal(err)
				}
			case "hardlink":
				if err := os.Link(put(t, other, "x", []byte("x"), 0644), p); err != nil {
					t.Fatal(err)
				}
			case "fifo":
				if err := syscall.Mkfifo(p, 0644); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := os.Mkdir(p, 0755); err != nil {
					t.Fatal(err)
				}
			case "oversized":
				put(t, root, application.ReadmePath, make([]byte, application.MaxReadme+1), 0644)
			case "parent-symlink":
				put(t, root, application.ReadmePath, []byte("x"), 0644)
				put(t, other, "profile-sync/featured.svg", []byte("x"), 0644)
				if err := os.Symlink(other, filepath.Join(root, "assets")); err != nil {
					t.Fatal(err)
				}
			case "generated-symlink", "generated-hardlink":
				put(t, root, application.ReadmePath, []byte("x"), 0644)
				put(t, root, application.SnapshotPath, []byte("x"), 0644)
				if err := os.MkdirAll(filepath.Join(root, "assets/profile-sync"), 0700); err != nil {
					t.Fatal(err)
				}
				source := put(t, other, "x", []byte("x"), 0644)
				fn := os.Symlink
				if name == "generated-hardlink" {
					fn = os.Link
				}
				if err := fn(source, filepath.Join(root, application.SVGPath)); err != nil {
					t.Fatal(err)
				}
			case "snapshot-size":
				put(t, root, application.ReadmePath, []byte("x"), 0644)
				put(t, root, application.SVGPath, []byte("x"), 0644)
				put(t, root, application.SnapshotPath, make([]byte, domain.MaxEvidenceBytes+1), 0644)
			case "snapshot-without-svg":
				put(t, root, application.ReadmePath, []byte("x"), 0644)
				put(t, root, application.SnapshotPath, []byte("x"), 0644)
			}
			if _, err := ReadBaseline(ctx, root); err == nil {
				t.Fatal("unsafe baseline accepted")
			}
		})
	}
}

func TestLocalEnrichmentAndPaths(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	p := put(t, root, "enrichment", []byte("sample"), 0600)
	a, err := ReadEnrichment(ctx, p)
	if err != nil || a.Recheck(ctx) != nil || string(a.Data) != "sample" {
		t.Fatal("read enrichment")
	}
	other := put(t, root, "replacement", []byte("sample"), 0600)
	if err := os.Rename(other, p); err != nil {
		t.Fatal(err)
	}
	if a.Recheck(ctx) == nil {
		t.Fatal("same-byte identity replacement")
	}
	for _, bad := range []string{"relative", root + "/../" + filepath.Base(root), root + "/.", root + "/missing", root + "/\x00", p} {
		if _, err := ReadBaseline(ctx, bad); err == nil {
			t.Fatal("bad root")
		}
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadBaseline(ctx, link); err == nil {
		t.Fatal("symlink root")
	}
	if _, err := ReadEnrichment(ctx, filepath.Join(link, "enrichment")); err == nil {
		t.Fatal("symlink parent")
	}
	for _, bad := range []string{root, "relative", put(t, root, "bad-mode", []byte("x"), 0666), put(t, root, "huge", make([]byte, domain.MaxEvidenceBytes+1), 0600)} {
		if _, err := ReadEnrichment(ctx, bad); err == nil {
			t.Fatal("unsafe input")
		}
	}
	c, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := ReadEnrichment(c, p); err == nil {
		t.Fatal("canceled read")
	}
	if _, err := ReadBaseline(c, root); err == nil {
		t.Fatal("canceled baseline")
	}
}
