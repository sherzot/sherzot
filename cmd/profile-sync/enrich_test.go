package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/config"
	"github.com/sherzot/sherzot/internal/domain"
	"github.com/sherzot/sherzot/internal/infrastructure/github"
)

type cliEvidenceSource struct{ err error }

func (s cliEvidenceSource) ListPublicRepositories(context.Context) ([]domain.Repository, error) {
	return []domain.Repository{}, s.err
}
func (s cliEvidenceSource) ReserveFinalDiscovery() {}
func (s cliEvidenceSource) CanCollect() bool       { return false }
func (s cliEvidenceSource) Collect(context.Context, domain.Repository) (application.EvidenceResult, error) {
	return application.EvidenceResult{}, errors.New("unexpected")
}
func absolute(t *testing.T, p string) string {
	t.Helper()
	v, e := filepath.Abs(p)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestEnrichCLI(t *testing.T) {
	ctx := context.Background()
	args := []string{"--config", absolute(t, "../../config/profile.json"), "--projects", absolute(t, "../../config/projects.json")}
	factory := func(config.Profile, bool) (application.SourceEvidence, error) { return cliEvidenceSource{}, nil }
	for _, tc := range []struct {
		args []string
		code int
	}{{args, 0}, {[]string{"--bad"}, 2}, {[]string{"extra"}, 2}, {[]string{"--config", "missing"}, 2}, {append(append([]string{}, args...), "--prior", "missing"), 2}, {append(append([]string{}, args...), "--prior", "../hidden"), 2}} {
		var o, e bytes.Buffer
		if code := enrich(ctx, tc.args, &o, &e, factory); code != tc.code || code != 0 && o.Len() != 0 {
			t.Fatalf("%v code %d: %s", tc.args, code, e.String())
		}
	}
	for _, f := range []evidenceFactory{func(config.Profile, bool) (application.SourceEvidence, error) { return nil, errors.New("SECRET") }, func(config.Profile, bool) (application.SourceEvidence, error) {
		return cliEvidenceSource{errors.New("SECRET")}, nil
	}} {
		var o, e bytes.Buffer
		if enrich(ctx, args, &o, &e, f) == 0 || o.Len() != 0 || bytes.Contains(e.Bytes(), []byte("SECRET")) {
			t.Fatal("unsafe failure")
		}
	}
	if enrich(ctx, args, badWriter{}, io.Discard, factory) != 1 {
		t.Fatal("writer")
	}
	var buf bytes.Buffer
	if enrich(ctx, args, &buf, io.Discard, factory) != 0 {
		t.Fatal("valid")
	}
	prior := filepath.Join(t.TempDir(), "prior.json")
	if os.WriteFile(prior, buf.Bytes(), 0600) != nil {
		t.Fatal("write")
	}
	if enrich(ctx, append(append([]string{}, args...), "--prior", prior), io.Discard, io.Discard, factory) != 0 {
		t.Fatal("prior")
	}
	if os.WriteFile(prior, []byte("{}"), 0600) != nil {
		t.Fatal("write")
	}
	if enrich(ctx, append(append([]string{}, args...), "--prior", prior), io.Discard, io.Discard, factory) != 2 {
		t.Fatal("invalid prior")
	}
	if _, err := newEvidence(config.Profile{}, false); err == nil {
		t.Fatal("config")
	}
}

type unsafeCLISource struct {
	cliEvidenceSource
	value string
}

func (s unsafeCLISource) ListPublicRepositories(context.Context) ([]domain.Repository, error) {
	return []domain.Repository{{ID: 1, OwnerID: domain.OwnerID, Owner: domain.Owner, Name: "test", FullName: domain.Owner + "/test", URL: "https://github.com/" + domain.Owner + "/test", DefaultBranch: "main", Visibility: "public", Description: s.value}}, nil
}
func TestCredentialEnrichCLI(t *testing.T) {
	ctx := context.Background()
	bad := "ghs_" + strings.Repeat("X", 36)
	args := []string{"--config", absolute(t, "../../config/profile.json"), "--projects", absolute(t, "../../config/projects.json")}
	factory := func(config.Profile, bool) (application.SourceEvidence, error) {
		return unsafeCLISource{value: bad}, nil
	}
	var o, e bytes.Buffer
	if enrich(ctx, args, &o, &e, factory) != 1 || o.Len() != 0 || bytes.Contains(e.Bytes(), []byte(bad)) || e.Len() == 0 {
		t.Fatal("unsafe output")
	}
	raw, err := os.ReadFile("../../testdata/evidence/golden/data/profile-sync/snapshot.json")
	if err != nil {
		t.Fatal(err)
	}
	prior := filepath.Join(t.TempDir(), "prior.json")
	raw = bytes.Replace(raw, []byte("repository_metadata"), []byte(bad), 1)
	if os.WriteFile(prior, raw, 0600) != nil {
		t.Fatal("fixture")
	}
	o.Reset()
	e.Reset()
	if enrich(ctx, append(args, "--prior", prior), &o, &e, factory) != 2 || o.Len() != 0 || bytes.Contains(e.Bytes(), []byte(bad)) {
		t.Fatal("unsafe prior")
	}
}

func TestPublicationEnrichCLI(t *testing.T) {
	ctx := context.Background()
	args := []string{"--config", absolute(t, "../../config/profile.json"), "--projects", absolute(t, "../../config/projects.json")}
	for _, strict := range []bool{false, true} {
		a := append([]string{}, args...)
		if strict {
			a = append(a, "--publication")
		}
		var o, e bytes.Buffer
		called := false
		factory := func(_ config.Profile, publication bool) (application.SourceEvidence, error) {
			called = true
			if publication != strict {
				t.Fatal("incorrect evidence collection mode")
			}
			return cliEvidenceSource{}, nil
		}
		if code := enrich(ctx, a, &o, &e, factory); code != 0 || !called || o.Len() == 0 {
			t.Fatal("publication mode", code)
		}
	}
	p, _, err := config.Load(args[1], args[3])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newEvidence(p, true); err != nil {
		t.Fatal("strict factory", err)
	}
	var o, e bytes.Buffer
	failure := func(_ config.Profile, publication bool) (application.SourceEvidence, error) {
		if !publication {
			t.Fatal("strict mode not selected")
		}
		return cliEvidenceSource{errors.New("SECRET")}, nil
	}
	if enrich(ctx, append(args, "--publication"), &o, &e, failure) != 1 || o.Len() != 0 || bytes.Contains(e.Bytes(), []byte("SECRET")) || !strings.Contains(e.String(), "collection_failed") {
		t.Fatal("publication failure must not output candidate or raw error")
	}
	for _, tc := range []struct {
		err  error
		code string
	}{
		{github.ErrLimit, "local_budget_exhausted"},
		{github.ErrRateLimit, "remote_rate_limit"},
		{github.ErrStatus, "upstream_unavailable"},
		{github.ErrRequest, "upstream_unavailable"},
		{github.ErrResponse, "integrity_or_visibility"},
		{github.ErrPagination, "integrity_or_visibility"},
		{github.ErrVisibility, "integrity_or_visibility"},
		{domain.ErrEvidence, "integrity_or_visibility"},
	} {
		o.Reset()
		e.Reset()
		f := func(config.Profile, bool) (application.SourceEvidence, error) {
			return cliEvidenceSource{tc.err}, nil
		}
		if enrich(ctx, append(args, "--publication"), &o, &e, f) != 1 || o.Len() != 0 || !strings.Contains(e.String(), tc.code) {
			t.Fatal("sanitized diagnostic", tc.code)
		}
	}
}

func TestPublicationReadTokenCLIPolicy(t *testing.T) {
	p, _, err := config.Load("../../config/profile.json", "../../config/projects.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROFILE_ENGINE_READ_TOKEN", "invalid")
	if _, err := newEvidence(p, false); err != nil {
		t.Fatal("ordinary P3 consumed publication token")
	}
	if _, err := newEvidence(p, true); err != github.ErrConfiguration {
		t.Fatal("invalid supplied token must fail closed")
	}
	t.Setenv("PROFILE_ENGINE_READ_TOKEN", "")
	if _, err := newEvidence(p, true); err != github.ErrConfiguration {
		t.Fatal("explicit empty token must fail closed")
	}
	t.Setenv("PROFILE_ENGINE_READ_TOKEN", "ghs_"+strings.Repeat("X", 36))
	if _, err := newEvidence(p, true); err != nil {
		t.Fatal("read-only publication client", err)
	}
}
