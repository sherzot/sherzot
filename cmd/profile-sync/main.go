package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/config"
	"github.com/sherzot/sherzot/internal/infrastructure/github"
)

const version = "0.3.0"

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: profile-sync [--help | version | discover [--config PATH] [--projects PATH] | plan | generate | validate | enrich | plan-evidence | generate-evidence | validate-evidence | preflight | publish]\nPreview: --discovery PATH [--readme PATH] [--projects PATH] [--out ABSOLUTE_PATH (generate/validate only)]\nEvidence: enrich [--config PATH] [--projects PATH] [--prior PATH] [--publication]; plan-evidence | generate-evidence | validate-evidence --enrichment PATH [--readme PATH] [--out ABSOLUTE_PATH (generate/validate only)]\nPreflight: --repo ABSOLUTE_PATH --base SHA --tree SHA --enrichment ABSOLUTE_PATH --stage ABSOLUTE_PATH\nPublish: same flags plus --report-sha256 SHA256 (trusted workflow only)")
}

type sourceFactory func(config.Profile, string) (application.RepositorySource, error)

func run(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string, factory sourceFactory) int {
	if len(args) == 0 || (len(args) == 1 && (args[0] == "--help" || args[0] == "-h" || args[0] == "help")) {
		usage(stdout)
		return 0
	}
	switch args[0] {
	case "version":
		if len(args) != 1 {
			usage(stderr)
			return 2
		}
		fmt.Fprintln(stdout, version)
		return 0
	case "plan", "generate", "validate":
		return preview(ctx, args[0], args[1:], stdout, stderr)
	case "enrich":
		return enrich(ctx, args[1:], stdout, stderr, newEvidence)
	case "plan-evidence", "generate-evidence", "validate-evidence":
		return enrichedPreview(ctx, args[0], args[1:], stdout, stderr)
	case "preflight":
		return preflight(ctx, args[1:], stdout, stderr)
	case "publish":
		return publish(ctx, args[1:], stdout, stderr, getenv)
	case "discover":
		fs := flag.NewFlagSet("discover", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		profile := fs.String("config", "config/profile.json", "profile configuration")
		projects := fs.String("projects", "config/projects.json", "project configuration")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			usage(stderr)
			return 2
		}
		p, j, err := config.Load(*profile, *projects)
		if err != nil {
			fmt.Fprintln(stderr, "invalid discovery configuration")
			return 2
		}
		source, err := factory(p, getenv("GITHUB_TOKEN"))
		if err != nil {
			fmt.Fprintln(stderr, "invalid github client configuration")
			return 2
		}
		result, err := (application.Discover{Source: source, Owner: p.Owner, OwnerID: p.OwnerID, Policy: j.Policy()}).Run(ctx)
		if err != nil {
			fmt.Fprintln(stderr, "discovery failed; no result produced")
			return 1
		}
		// Marshal before writing: failure never emits a partial JSON representation.
		b, err := json.Marshal(result)
		if err != nil {
			fmt.Fprintln(stderr, "discovery encoding failed")
			return 1
		}
		if _, err = stdout.Write(append(b, '\n')); err != nil {
			fmt.Fprintln(stderr, "discovery output failed")
			return 1
		}
		return 0
	default:
		usage(stderr)
		return 2
	}
}

func newSource(p config.Profile, token string) (application.RepositorySource, error) {
	return github.New(p, token)
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr, os.Getenv, newSource))
}
