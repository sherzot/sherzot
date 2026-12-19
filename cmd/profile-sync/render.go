package main

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/config"
	"github.com/sherzot/sherzot/internal/infrastructure/discoveryjson"
	"github.com/sherzot/sherzot/internal/infrastructure/render"
	"github.com/sherzot/sherzot/internal/infrastructure/snapshot"
	"github.com/sherzot/sherzot/internal/infrastructure/staging"
)

func preview(ctx context.Context, cmd string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	discovery := fs.String("discovery", "", "validated discovery JSON")
	readme := fs.String("readme", "README.md", "base README")
	projects := fs.String("projects", "config/projects.json", "project configuration")
	out := fs.String("out", "", "absolute fresh staging directory")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *discovery == "" || cmd == "plan" && *out != "" || cmd != "plan" && *out == "" {
		usage(stderr)
		return 2
	}
	j, err := config.LoadProjects(*projects)
	if err != nil {
		fmt.Fprintln(stderr, "invalid preview configuration")
		return 2
	}
	b, err := staging.ReadInput(*discovery, discoveryjson.MaxInput)
	if err != nil {
		fmt.Fprintln(stderr, "invalid preview input")
		return 2
	}
	d, err := discoveryjson.Decode(b)
	if err != nil {
		fmt.Fprintln(stderr, "invalid preview discovery")
		return 2
	}
	r, err := staging.ReadInput(*readme, application.MaxReadme)
	if err != nil {
		fmt.Fprintln(stderr, "invalid preview README")
		return 2
	}
	p := application.Preview{Renderer: render.Renderer{}, Snapshots: snapshot.JSON{}}
	c, err := p.Plan(ctx, application.RenderInput{Discovery: d, Readme: r, Policy: j.Policy(), Concepts: j.Concepts})
	if err != nil {
		fmt.Fprintln(stderr, "preview validation failed; no candidate produced")
		return 1
	}
	var store application.Stage = staging.Store{}
	switch cmd {
	case "generate":
		err = store.Write(ctx, *out, c)
	case "validate":
		err = store.Validate(ctx, *out, c)
	}
	if err != nil {
		fmt.Fprintln(stderr, "preview staging failed")
		return 1
	}
	if _, err = stdout.Write(c.Manifest); err != nil {
		fmt.Fprintln(stderr, "preview output failed")
		return 1
	}
	return 0
}
