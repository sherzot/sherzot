package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/infrastructure/evidencejson"
	"github.com/sherzot/sherzot/internal/infrastructure/publication"
	"github.com/sherzot/sherzot/internal/infrastructure/render"
)

// The caller must run from trusted main, independently recollect public
// evidence in the publisher job, and compare the first job's report digest.
type publicationClient interface {
	Publish(context.Context, string, string, application.Candidate) (publication.PublishResult, error)
}

func publish(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	return publishWith(ctx, args, stdout, stderr, getenv, func(token string) (publicationClient, error) {
		return publication.NewPublisher(token)
	})
}

func publishWith(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string, factory func(string) (publicationClient, error)) int {
	fail := func() int {
		fmt.Fprintln(stderr, `{"status":"blocked","reason":"publication_blocked"}`)
		return 1
	}
	if len(args) != 12 {
		return fail()
	}
	opts := map[string]string{}
	for i := 0; i < len(args); i += 2 {
		switch args[i] {
		case "--repo", "--base", "--tree", "--enrichment", "--stage", "--report-sha256":
		default:
			return fail()
		}
		if opts[args[i]] != "" || args[i+1] == "" {
			return fail()
		}
		opts[args[i]] = args[i+1]
	}
	repo, input, stage := opts["--repo"], opts["--enrichment"], opts["--stage"]
	base, tree := opts["--base"], opts["--tree"]
	if !application.ValidGitIdentity(base) || !application.ValidGitIdentity(tree) || !publication.ExactPath(repo) || !publication.ExactPath(input) || !publication.ExactPath(stage) || overlaps(repo, input) || overlaps(repo, stage) || overlaps(stage, input) {
		return fail()
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	old, err := publication.ReadBaseline(ctx, repo)
	if err != nil {
		return fail()
	}
	current, err := publication.ReadEnrichment(ctx, input)
	if err != nil {
		return fail()
	}
	codec := evidencejson.JSON{}
	s, err := codec.Load(ctx, current.Data)
	if err != nil {
		return fail()
	}
	var candidate application.Candidate
	var observed publication.LocalStage
	p := application.PublicationPreflight{Preview: application.EnrichedPreview{Renderer: render.Renderer{}, Codec: codec}, ValidateStage: func(ctx context.Context, c application.Candidate) error {
		candidate = c
		var err error
		observed, err = publication.ReadStage(ctx, stage, c)
		return err
	}}
	report, err := p.Plan(ctx, base, tree, old.Contents, s)
	if errors.Is(err, application.ErrRedactionRequired) && old.Recheck(ctx) == nil && current.Recheck(ctx) == nil {
		fmt.Fprintln(stderr, "REDACTION_REVIEW_REQUIRED")
		return 1
	}
	if err != nil {
		return fail()
	}
	digest := sha256.Sum256(report)
	if hex.EncodeToString(digest[:]) != opts["--report-sha256"] || old.Recheck(ctx) != nil || current.Recheck(ctx) != nil || observed.Recheck(ctx) != nil || ctx.Err() != nil {
		return fail()
	}
	client, err := factory(getenv("PROFILE_ENGINE_APP_TOKEN"))
	if err != nil {
		return fail()
	}
	result, err := client.Publish(ctx, base, tree, candidate)
	if err != nil {
		return fail()
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return fail()
	}
	if n, err := stdout.Write(append(raw, '\n')); err != nil || n != len(raw)+1 {
		return fail()
	}
	return 0
}
