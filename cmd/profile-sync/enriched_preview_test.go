package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnrichedCLI(t *testing.T) {
	base := absolute(t, "../../testdata/evidence/README.source.md")
	input := absolute(t, "../../testdata/evidence/golden/data/profile-sync/snapshot.json")
	args := []string{"--enrichment", input, "--readme", base}
	ctx := context.Background()
	runP := func(cmd string, a []string, w io.Writer) int { return enrichedPreview(ctx, cmd, a, w, io.Discard) }
	if runP("plan-evidence", args, io.Discard) != 0 {
		t.Fatal("plan")
	}
	out := filepath.Join(t.TempDir(), "stage")
	gen := append(append([]string{}, args...), "--out", out)
	var manifest bytes.Buffer
	if runP("generate-evidence", gen, &manifest) != 0 || runP("validate-evidence", gen, io.Discard) != 0 {
		t.Fatal("stage")
	}
	if runP("generate-evidence", gen, io.Discard) != 1 || runP("plan-evidence", gen, io.Discard) != 2 || runP("validate-evidence", args, io.Discard) != 2 || runP("plan-evidence", []string{"--bad"}, io.Discard) != 2 || runP("plan-evidence", []string{"--enrichment", "missing"}, io.Discard) != 2 {
		t.Fatal("invalid commands")
	}
	if runP("plan-evidence", args, badWriter{}) != 1 {
		t.Fatal("writer")
	}
	b := filepath.Join(out, "README.md")
	if os.Chmod(b, 0644) != nil || runP("validate-evidence", gen, io.Discard) != 1 {
		t.Fatal("mode")
	}
	if os.Chmod(b, 0600) != nil || os.WriteFile(b, []byte("tampered"), 0600) != nil || runP("validate-evidence", gen, io.Discard) != 1 {
		t.Fatal("tamper")
	}
	if runP("plan-evidence", []string{"--enrichment", base}, io.Discard) != 2 {
		t.Fatal("bad snapshot")
	}
	if runP("plan-evidence", []string{"--enrichment", input, "--readme", "missing"}, io.Discard) != 2 {
		t.Fatal("readme")
	}
	if runP("plan-evidence", []string{"--enrichment", input, "--readme", input}, io.Discard) != 1 {
		t.Fatal("markers")
	}
	if runP("validate-evidence", append(append([]string{}, args...), "--out", "relative"), io.Discard) != 1 {
		t.Fatal("relative")
	}
	if c := run(ctx, append([]string{"plan-evidence"}, args...), io.Discard, io.Discard, func(string) string { t.Fatal("credential read"); return "" }, nil); c != 0 {
		t.Fatal("dispatch")
	}
	if c := run(ctx, []string{"enrich", "--bad"}, io.Discard, io.Discard, func(string) string { t.Fatal("credential read"); return "" }, nil); c != 2 {
		t.Fatal("dispatch")
	}
}

func TestCredentialPreviewCLI(t *testing.T) {
	ctx := context.Background()
	bad := "ghs_" + strings.Repeat("X", 36)
	base := absolute(t, "../../testdata/evidence/README.source.md")
	input := absolute(t, "../../testdata/evidence/golden/data/profile-sync/snapshot.json")
	root := t.TempDir()
	unsafeBase := filepath.Join(root, "README.md")
	unsafeInput := filepath.Join(root, "snapshot.json")
	b, err := os.ReadFile(base)
	if err != nil {
		t.Fatal(err)
	}
	if os.WriteFile(unsafeBase, append(b, []byte(bad)...), 0600) != nil {
		t.Fatal("fixture")
	}
	b, err = os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	b = bytes.Replace(b, []byte("repository_metadata"), []byte(bad), 1)
	if os.WriteFile(unsafeInput, b, 0600) != nil {
		t.Fatal("fixture")
	}
	for _, tc := range []struct {
		in, base string
		code     int
	}{{input, unsafeBase, 1}, {unsafeInput, base, 2}} {
		out := filepath.Join(root, "stage")
		var o, e bytes.Buffer
		if enrichedPreview(ctx, "generate-evidence", []string{"--enrichment", tc.in, "--readme", tc.base, "--out", out}, &o, &e) != tc.code || o.Len() != 0 || bytes.Contains(e.Bytes(), []byte(bad)) {
			t.Fatal("unsafe preview")
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatal("unexpected stage")
		}
	}
}
