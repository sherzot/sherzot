package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/domain"
	"github.com/sherzot/sherzot/internal/infrastructure/evidencejson"
	"github.com/sherzot/sherzot/internal/infrastructure/render"
	"github.com/sherzot/sherzot/internal/infrastructure/staging"
)

func privateStage(path string) error {
	// Stage.Write creates private directories and files. Validate rejects
	// less restrictive modes as well as unexpected entries via P2 Store.
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return staging.ErrStage
	}
	for _, rel := range []string{".", "assets", "assets/profile-sync", "data", "data/profile-sync", application.ReadmePath, application.SVGPath, application.SnapshotPath, application.ManifestPath} {
		info, err := os.Lstat(filepath.Join(path, rel))
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return staging.ErrStage
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || stat.Uid != uint32(os.Geteuid()) {
			return staging.ErrStage
		}
		switch rel {
		case ".", "assets", "assets/profile-sync", "data", "data/profile-sync":
			if !info.IsDir() || info.Mode().Perm() != 0700 {
				return staging.ErrStage
			}
		default:
			if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || stat.Nlink != 1 {
				return staging.ErrStage
			}
		}
	}
	return nil
}
func enrichedPreview(ctx context.Context, cmd string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	input := fs.String("enrichment", "", "v2 snapshot")
	readme := fs.String("readme", "README.md", "base README")
	out := fs.String("out", "", "absolute fresh stage")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *input == "" || cmd == "plan-evidence" && *out != "" || cmd != "plan-evidence" && *out == "" {
		usage(stderr)
		return 2
	}
	b, err := evidenceInput(*input, domain.MaxEvidenceBytes)
	if err != nil {
		fmt.Fprintln(stderr, "invalid enrichment input")
		return 2
	}
	codec := evidencejson.JSON{}
	s, err := codec.Load(ctx, b)
	if err != nil {
		fmt.Fprintln(stderr, "invalid enrichment snapshot")
		return 2
	}
	r, err := evidenceInput(*readme, application.MaxReadme)
	if err != nil {
		fmt.Fprintln(stderr, "invalid README input")
		return 2
	}
	c, err := (application.EnrichedPreview{Renderer: render.Renderer{}, Codec: codec}).Plan(ctx, r, s)
	if err != nil {
		fmt.Fprintln(stderr, "enriched preview validation failed")
		return 1
	}
	store := staging.Store{}
	switch cmd {
	case "generate-evidence":
		err = store.Write(ctx, *out, c)
		if err == nil {
			err = privateStage(*out)
		}
	case "validate-evidence":
		if err = store.Validate(ctx, *out, c); err == nil {
			err = privateStage(*out)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "enriched preview staging failed")
		return 1
	}
	if _, err = stdout.Write(c.Manifest); err != nil {
		fmt.Fprintln(stderr, "enriched preview output failed")
		return 1
	}
	return 0
}
