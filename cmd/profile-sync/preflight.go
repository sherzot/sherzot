package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/infrastructure/evidencejson"
	"github.com/sherzot/sherzot/internal/infrastructure/publication"
	"github.com/sherzot/sherzot/internal/infrastructure/render"
	"github.com/sherzot/sherzot/internal/infrastructure/staging"
)

func overlaps(a, b string) bool {
	inside := func(parent, child string) bool {
		r, err := filepath.Rel(parent, child)
		return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
	}
	return inside(a, b) || inside(b, a)
}

// Supplement the existing P3 stage guard with exact mode bits (including
// rejection of setuid/setgid/sticky) and a testable owner predicate.
func stageEntryPolicy(info os.FileInfo, directory bool, uid uint32) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uid {
		return false
	}
	if directory {
		return info.Mode() == os.ModeDir|0700
	}
	return info.Mode() == 0600 && stat.Nlink == 1
}

func strictPrivateStage(path string) error {
	if err := privateStage(path); err != nil {
		return err
	}
	dirs := []string{".", "assets", "assets/profile-sync", "data", "data/profile-sync"}
	files := []string{application.ReadmePath, application.SVGPath, application.SnapshotPath, application.ManifestPath}
	for _, group := range []struct {
		paths     []string
		directory bool
	}{{dirs, true}, {files, false}} {
		for _, rel := range group.paths {
			info, err := os.Lstat(filepath.Join(path, rel))
			if err != nil || !stageEntryPolicy(info, group.directory, uint32(os.Geteuid())) {
				return staging.ErrStage
			}
		}
	}
	return nil
}

func preflight(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	invalid := func() int {
		fmt.Fprintln(stderr, "invalid preflight input")
		return 2
	}
	failed := func() int {
		fmt.Fprintln(stderr, "preflight validation failed")
		return 1
	}
	if len(args) != 10 {
		return invalid()
	}
	// No flag aliases, repeated flags, implicit defaults, equals shorthand
	// or trailing positionals. Each required flag appears exactly once.
	opts := make(map[string]string, 5)
	for i := 0; i < len(args); i += 2 {
		switch args[i] {
		case "--repo", "--base", "--tree", "--enrichment", "--stage":
		default:
			return invalid()
		}
		if _, exists := opts[args[i]]; exists || args[i+1] == "" {
			return invalid()
		}
		opts[args[i]] = args[i+1]
	}
	repo, input, stage := opts["--repo"], opts["--enrichment"], opts["--stage"]
	base, tree := opts["--base"], opts["--tree"]
	if !application.ValidGitIdentity(base) || !application.ValidGitIdentity(tree) ||
		!publication.ExactPath(repo) || !publication.ExactPath(input) || !publication.ExactPath(stage) ||
		overlaps(repo, input) || overlaps(repo, stage) || overlaps(stage, input) {
		return invalid()
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	enrichment, err := publication.ReadEnrichment(ctx, input)
	if err != nil {
		if ctx.Err() != nil {
			return failed()
		}
		return invalid()
	}
	codec := evidencejson.JSON{}
	s, err := codec.Load(ctx, enrichment.Data)
	if err != nil {
		if ctx.Err() != nil {
			return failed()
		}
		return invalid()
	}
	baseline, err := publication.ReadBaseline(ctx, repo)
	if err != nil {
		return failed()
	}
	validate := func(ctx context.Context, c application.Candidate) error {
		if err := strictPrivateStage(stage); err != nil {
			return err
		}
		if err := (staging.Store{}).Validate(ctx, stage, c); err != nil {
			return err
		}
		return strictPrivateStage(stage)
	}
	p := application.PublicationPreflight{
		Preview:       application.EnrichedPreview{Renderer: render.Renderer{}, Codec: codec},
		ValidateStage: validate,
	}
	report, err := p.Plan(ctx, base, tree, baseline.Contents, s)
	if errors.Is(err, application.ErrRedactionRequired) {
		fmt.Fprintln(stderr, "REDACTION_REVIEW_REQUIRED")
		return 1
	}
	if err != nil || baseline.Recheck(ctx) != nil || enrichment.Recheck(ctx) != nil || ctx.Err() != nil {
		return failed()
	}
	if n, err := stdout.Write(report); err != nil || n != len(report) {
		return failed()
	}
	return 0
}
