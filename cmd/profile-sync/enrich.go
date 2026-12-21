package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/config"
	"github.com/sherzot/sherzot/internal/domain"
	"github.com/sherzot/sherzot/internal/infrastructure/evidencejson"
	"github.com/sherzot/sherzot/internal/infrastructure/github"
	"github.com/sherzot/sherzot/internal/infrastructure/staging"
)

type evidenceFactory func(config.Profile, bool) (application.SourceEvidence, error)

func newEvidence(p config.Profile, publication bool) (application.SourceEvidence, error) {
	if publication {
		if token, supplied := os.LookupEnv("PROFILE_ENGINE_READ_TOKEN"); supplied {
			return github.NewPublicationReadEvidenceClient(p, token)
		}
		return github.NewPublicationEvidenceClient(p)
	}
	return github.NewEvidenceClient(p)
}
func publicationFailure(err error) string {
	switch err {
	case github.ErrLimit:
		return "local_budget_exhausted"
	case github.ErrRateLimit:
		return "remote_rate_limit"
	case github.ErrStatus, github.ErrRequest:
		return "upstream_unavailable"
	case github.ErrResponse, github.ErrPagination, github.ErrVisibility, domain.ErrEvidence:
		return "integrity_or_visibility"
	default:
		return "collection_failed"
	}
}

func evidenceInput(path string, max int) ([]byte, error) {
	for _, v := range strings.Split(filepath.ToSlash(path), "/") {
		if v == ".." {
			return nil, domain.ErrEvidence
		}
	}
	return staging.ReadInput(path, max)
}
func enrich(ctx context.Context, args []string, stdout, stderr io.Writer, factory evidenceFactory) int {
	fs := flag.NewFlagSet("enrich", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	profile := fs.String("config", "config/profile.json", "profile config")
	projects := fs.String("projects", "config/projects.json", "projects config")
	priorPath := fs.String("prior", "", "prior v2 snapshot")
	publication := fs.Bool("publication", false, "strict independent publication collection")
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		usage(stderr)
		return 2
	}
	// Inspect original components; config.Load additionally validates regular files.
	for _, path := range []string{*profile, *projects} {
		if _, err := evidenceInput(path, 65536); err != nil {
			fmt.Fprintln(stderr, "invalid evidence configuration")
			return 2
		}
	}
	p, j, err := config.Load(*profile, *projects)
	if err != nil {
		fmt.Fprintln(stderr, "invalid evidence configuration")
		return 2
	}
	codec := evidencejson.JSON{}
	var prior *domain.EnrichedSnapshot
	if *priorPath != "" {
		b, err := evidenceInput(*priorPath, domain.MaxEvidenceBytes)
		if err != nil {
			fmt.Fprintln(stderr, "invalid prior snapshot")
			return 2
		}
		s, err := codec.Load(ctx, b)
		if err != nil {
			fmt.Fprintln(stderr, "invalid prior snapshot")
			return 2
		}
		prior = &s
	}
	source, err := factory(p, *publication)
	if err != nil {
		fmt.Fprintln(stderr, "invalid evidence client")
		return 2
	}
	s, err := (application.Enrich{Source: source, Policy: j.Policy(), Concepts: j.Concepts, Timeout: time.Duration(p.DiscoveryTimeout) * time.Second}).Run(ctx, prior)
	if err != nil {
		fmt.Fprintln(stderr, "evidence collection failed; no candidate produced")
		if *publication {
			// Never print an upstream error string or source content.
			fmt.Fprintln(stderr, "publication collection failure:", publicationFailure(err))
		}
		return 1
	}
	b, err := codec.Encode(ctx, s)
	if err != nil {
		fmt.Fprintln(stderr, "evidence encoding failed")
		return 1
	}
	if _, err = stdout.Write(b); err != nil {
		fmt.Fprintln(stderr, "evidence output failed")
		return 1
	}
	return 0
}
