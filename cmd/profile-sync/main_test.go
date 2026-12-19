package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/config"
	"github.com/sherzot/sherzot/internal/domain"
)

type stubSource struct{ err error }

func (s stubSource) ListPublicRepositories(context.Context) ([]domain.Repository, error) {
	return nil, s.err
}

type badWriter struct{}

func (badWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestCLI(t *testing.T) {
	args := []string{"discover", "--config", "../../config/profile.json", "--projects", "../../config/projects.json"}
	factory := func(_ config.Profile, token string) (application.RepositorySource, error) {
		if token != "TOP-SECRET" {
			t.Fatal("wrong token")
		}
		return stubSource{}, nil
	}
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{nil, 0, "Usage:"}, {[]string{"--help"}, 0, "Usage:"}, {[]string{"version"}, 0, version},
		{[]string{"version", "bad"}, 2, ""}, {[]string{"invalid"}, 2, ""}, {[]string{"discover", "--bad"}, 2, ""},
		{[]string{"discover", "extra"}, 2, ""}, {[]string{"discover", "--config", "missing"}, 2, ""}, {args, 0, `"schema_version":1`},
	} {
		var o, e bytes.Buffer
		code := run(context.Background(), tc.args, &o, &e, func(string) string { return "TOP-SECRET" }, factory)
		if code != tc.code || !strings.Contains(o.String(), tc.want) || strings.Contains(o.String()+e.String(), "TOP-SECRET") || code != 0 && o.Len() != 0 {
			t.Fatalf("%v: %d %q %q", tc.args, code, o.String(), e.String())
		}
	}
	for _, tc := range []struct {
		f    sourceFactory
		code int
	}{
		{func(config.Profile, string) (application.RepositorySource, error) {
			return nil, errors.New("TOP-SECRET")
		}, 2},
		{func(config.Profile, string) (application.RepositorySource, error) {
			return stubSource{errors.New("TOP-SECRET")}, nil
		}, 1},
	} {
		var o, e bytes.Buffer
		if code := run(context.Background(), args, &o, &e, func(string) string { return "TOP-SECRET" }, tc.f); code != tc.code || o.Len() != 0 || strings.Contains(e.String(), "TOP-SECRET") {
			t.Fatal("unsafe CLI failure")
		}
	}
	if run(context.Background(), args, badWriter{}, io.Discard, func(string) string { return "TOP-SECRET" }, factory) != 1 {
		t.Fatal("write error")
	}
	p, _, err := config.Load("../../config/profile.json", "../../config/projects.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newSource(p, ""); err != nil {
		t.Fatal(err)
	}
}

func TestP2HelpAndVersion(t *testing.T) {
	var o, e bytes.Buffer
	if code := run(context.Background(), []string{"version"}, &o, &e, func(string) string { return "" }, nil); code != 0 || o.String() != "0.2.0\n" {
		t.Fatal("version")
	}
	o.Reset()
	if code := run(context.Background(), []string{"--help"}, &o, &e, func(string) string { return "" }, nil); code != 0 || !strings.Contains(o.String(), "plan | generate | validate") {
		t.Fatal("help")
	}
}
