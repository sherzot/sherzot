package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/domain"
	"github.com/sherzot/sherzot/internal/infrastructure/evidencejson"
	"github.com/sherzot/sherzot/internal/infrastructure/publication"
)

type pfFiles struct {
	repo, input, stage string
	args               []string
}

func copyPF(t *testing.T, p string, b []byte, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

func readPF(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func fixturePF(t *testing.T, existing bool, remove bool) pfFiles {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	stage := filepath.Join(root, "stage")
	input := filepath.Join(root, "input.json")
	golden := "../../testdata/evidence/golden/"
	readme := readPF(t, "../../testdata/evidence/README.source.md")
	snapshot := readPF(t, golden+application.SnapshotPath)
	if existing {
		readme = readPF(t, golden+application.ReadmePath)
		copyPF(t, filepath.Join(repo, application.SVGPath), readPF(t, golden+application.SVGPath), 0644)
		copyPF(t, filepath.Join(repo, application.SnapshotPath), snapshot, 0644)
	}
	if remove {
		codec := evidencejson.JSON{}
		s, err := codec.Load(ctx, snapshot)
		if err != nil {
			t.Fatal(err)
		}
		inv, err := domain.NewSnapshot(s.Inventory.Projects[1:], s.Inventory.Concepts)
		if err != nil {
			t.Fatal(err)
		}
		s, err = domain.NewEnrichedSnapshot(inv, s.Entries[1:])
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err = codec.Encode(ctx, s)
		if err != nil {
			t.Fatal(err)
		}
	}
	copyPF(t, filepath.Join(repo, application.ReadmePath), readme, 0644)
	copyPF(t, input, snapshot, 0600)
	if enrichedPreview(ctx, "generate-evidence", []string{"--enrichment", input, "--readme", filepath.Join(repo, application.ReadmePath), "--out", stage}, io.Discard, io.Discard) != 0 {
		t.Fatal("fixture stage generation")
	}
	return pfFiles{repo, input, stage, []string{"--repo", repo, "--base", strings.Repeat("a", 40), "--tree", strings.Repeat("b", 40), "--enrichment", input, "--stage", stage}}
}

func dispatchPF(ctx context.Context, t *testing.T, args []string, want int, stdout io.Writer) string {
	t.Helper()
	var stderr bytes.Buffer
	c := run(ctx, append([]string{"preflight"}, args...), stdout, &stderr, func(string) string {
		t.Fatal("preflight tried reading token")
		return ""
	}, nil)
	if c != want || strings.Contains(stderr.String(), "ghs_") {
		t.Fatalf("exit %d, want %d; diagnostic %q", c, want, stderr.String())
	}
	return stderr.String()
}

func TestPreflightCLIEndToEnd(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name, want := "initial", "changes_proposed"
		if existing {
			name, want = "existing", "no_change"
		}
		t.Run(name, func(t *testing.T) {
			f := fixturePF(t, existing, false)
			files := []string{f.input, filepath.Join(f.repo, application.ReadmePath)}
			for _, p := range []string{application.ReadmePath, application.SVGPath, application.SnapshotPath, application.ManifestPath} {
				files = append(files, filepath.Join(f.stage, p))
			}
			if existing {
				files = append(files, filepath.Join(f.repo, application.SVGPath), filepath.Join(f.repo, application.SnapshotPath))
			}
			before := make([][]byte, len(files))
			for i, p := range files {
				before[i] = readPF(t, p)
			}
			var a, b bytes.Buffer
			dispatchPF(context.Background(), t, f.args, 0, &a)
			dispatchPF(context.Background(), t, f.args, 0, &b)
			var report application.PreflightReport
			if !bytes.Equal(a.Bytes(), b.Bytes()) || json.Unmarshal(a.Bytes(), &report) != nil || report.Status != want || strings.Contains(a.String(), "sherzot/") || len(a.Bytes()) > application.MaxPreflightReport {
				t.Fatal("unexpected digest-only report")
			}
			for i, p := range files {
				if !bytes.Equal(before[i], readPF(t, p)) {
					t.Fatal("input mutated")
				}
			}
			if !existing {
				if _, err := os.Stat(filepath.Join(f.repo, application.SVGPath)); !os.IsNotExist(err) {
					t.Fatal("publication write")
				}
			}
			dispatchPF(context.Background(), t, f.args, 1, badWriter{})
			dispatchPF(context.Background(), t, f.args, 1, shortPFWriter{})
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			var out bytes.Buffer
			dispatchPF(ctx, t, f.args, 1, &out)
			if out.Len() != 0 {
				t.Fatal("canceled output")
			}
		})
	}
}

type shortPFWriter struct{}

func (shortPFWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

func TestPreflightCLIInvalidFlags(t *testing.T) {
	f := fixturePF(t, false, false)
	for _, tc := range []struct {
		name  string
		index int
		value string
	}{
		{"unknown", 0, "--other"}, {"duplicate", 0, "--stage"}, {"empty", 1, ""},
		{"relative", 1, "repo"}, {"unclean", 1, f.repo + "/."}, {"missing", 1, f.repo + "/missing"},
		{"bad-sha", 3, "bad"}, {"zero-sha", 5, strings.Repeat("0", 40)}, {"upper-sha", 3, strings.Repeat("A", 40)},
		{"overlap-repo-stage", 9, f.repo}, {"overlap-input-stage", 7, filepath.Join(f.stage, application.SnapshotPath)},
		{"overlap-repo-input", 7, filepath.Join(f.repo, application.ReadmePath)}, {"missing-stage", 9, f.stage + "/missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string(nil), f.args...)
			args[tc.index] = tc.value
			var out bytes.Buffer
			dispatchPF(context.Background(), t, args, 2, &out)
			if out.Len() != 0 {
				t.Fatal("invalid flags emitted output")
			}
		})
	}
	for _, args := range [][]string{nil, f.args[:9], append(append([]string(nil), f.args...), "extra")} {
		dispatchPF(context.Background(), t, args, 2, io.Discard)
	}
}

func TestPreflightCLIRejectsTampering(t *testing.T) {
	for _, name := range []string{"manifest", "svg", "snapshot", "readme", "extra", "mode", "special-mode", "directory-mode", "hardlink", "symlink", "invalid-input", "credential-input", "baseline"} {
		t.Run(name, func(t *testing.T) {
			f := fixturePF(t, false, false)
			want := 1
			switch name {
			case "manifest":
				copyPF(t, filepath.Join(f.stage, application.ManifestPath), []byte("{}"), 0600)
			case "svg":
				copyPF(t, filepath.Join(f.stage, application.SVGPath), []byte("tamper"), 0600)
			case "snapshot":
				copyPF(t, filepath.Join(f.stage, application.SnapshotPath), []byte("{}"), 0600)
			case "readme":
				copyPF(t, filepath.Join(f.stage, application.ReadmePath), []byte("tamper"), 0600)
			case "extra":
				copyPF(t, filepath.Join(f.stage, "extra"), []byte("x"), 0600)
			case "mode":
				if err := os.Chmod(filepath.Join(f.stage, application.ReadmePath), 0644); err != nil {
					t.Fatal(err)
				}
			case "special-mode":
				if err := os.Chmod(filepath.Join(f.stage, application.ReadmePath), 0600|os.ModeSetuid); err != nil {
					t.Fatal(err)
				}
			case "directory-mode":
				if err := os.Chmod(filepath.Join(f.stage, "assets"), 0755); err != nil {
					t.Fatal(err)
				}
			case "hardlink":
				if err := os.Link(filepath.Join(f.stage, application.ReadmePath), filepath.Join(t.TempDir(), "link")); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Symlink(f.input, filepath.Join(f.stage, "extra")); err != nil {
					t.Fatal(err)
				}
			case "invalid-input":
				copyPF(t, f.input, []byte("{}"), 0600)
				want = 2
			case "credential-input":
				copyPF(t, f.input, []byte("ghs_"+strings.Repeat("X", 36)), 0600)
				want = 2
			case "baseline":
				copyPF(t, filepath.Join(f.repo, application.ReadmePath), []byte("wrong"), 0644)
			}
			var out bytes.Buffer
			dispatchPF(context.Background(), t, f.args, want, &out)
			if out.Len() != 0 {
				t.Fatal("invalid stage emitted report")
			}
		})
	}
}

func TestPreflightCLIRedaction(t *testing.T) {
	f := fixturePF(t, true, true)
	var out bytes.Buffer
	if got := dispatchPF(context.Background(), t, f.args, 1, &out); got != "REDACTION_REVIEW_REQUIRED\n" || out.Len() != 0 {
		t.Fatal("redaction not sanitized")
	}
}

func TestPreflightStageOwnerPolicy(t *testing.T) {
	f := fixturePF(t, false, false)
	info, err := os.Lstat(filepath.Join(f.stage, application.ReadmePath))
	if err != nil {
		t.Fatal(err)
	}
	if !publication.StageEntryPolicy(info, false, uint32(os.Geteuid())) || publication.StageEntryPolicy(info, false, uint32(os.Geteuid())+1) || publication.StageEntryPolicy(info, true, uint32(os.Geteuid())) {
		t.Fatal("wrong owner/type policy")
	}
}

func TestPreflightRedactionTakesPrecedenceOverStageFailure(t *testing.T) {
	f := fixturePF(t, true, true)
	copyPF(t, filepath.Join(f.stage, application.ManifestPath), []byte("{}"), 0600)
	var out bytes.Buffer
	if got := dispatchPF(context.Background(), t, f.args, 1, &out); got != "REDACTION_REVIEW_REQUIRED\n" || out.Len() != 0 {
		t.Fatal("known redaction masked")
	}
}
