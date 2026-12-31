package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/infrastructure/publication"
)

type fakePublisher func(context.Context, string, string, application.Candidate) (publication.PublishResult, error)

func (f fakePublisher) Publish(c context.Context, b, tr string, a application.Candidate) (publication.PublishResult, error) {
	return f(c, b, tr, a)
}
func TestPublishCLIBoundary(t *testing.T) {
	ctx := context.Background()
	f := fixturePF(t, false, false)
	var report bytes.Buffer
	dispatchPF(ctx, t, f.args, 0, &report)
	args := append(append([]string{}, f.args...), "--report-sha256", fmt.Sprintf("%x", sha256.Sum256(report.Bytes())))
	for _, mode := range []string{"success", "awaiting_owner_review", "duplicate", "unknown", "missing", "bad_base", "bad_path", "bad_hash", "factory_error", "publish_error", "write_error", "short_write", "invalid_stage", "redaction"} {
		t.Run(mode, func(t *testing.T) {
			a := append([]string{}, args...)
			var out, diagnostic bytes.Buffer
			var writer io.Writer = &out
			reads, calls := 0, 0
			switch mode {
			case "duplicate":
				a[10] = "--repo"
			case "unknown":
				a[10] = "--unexpected"
			case "missing":
				a = a[:10]
			case "bad_base":
				a[3] = "bad"
			case "bad_path":
				a[1] = "relative"
			case "bad_hash":
				a[11] = strings.Repeat("0", 64)
			case "write_error":
				writer = badWriter{}
			case "short_write":
				writer = shortPFWriter{}
			case "invalid_stage":
				a[9] = a[1]
			case "redaction":
				r := fixturePF(t, true, true)
				a = append(r.args, "--report-sha256", strings.Repeat("0", 64))
			}
			rc := publishWith(ctx, a, writer, &diagnostic, func(k string) string { reads++; return "ghs_testonlycredential" }, func(token string) (publicationClient, error) {
				if mode == "factory_error" {
					return nil, errors.New(token)
				}
				return fakePublisher(func(_ context.Context, b, tr string, a application.Candidate) (publication.PublishResult, error) {
					calls++
					if b != args[3] || tr != args[5] || len(a.Artifacts) != 3 {
						t.Fatal("wrong candidate")
					}
					if mode == "publish_error" {
						return publication.PublishResult{}, errors.New(token)
					}
					status := "created_pr"
					if mode == "awaiting_owner_review" {
						status = mode
					}
					return publication.PublishResult{Status: status, PR: 22}, nil
				}), nil
			})
			if mode == "success" || mode == "awaiting_owner_review" {
				want := "created_pr"
				if mode == "awaiting_owner_review" {
					want = mode
				}
				if rc != 0 || reads != 1 || calls != 1 || out.String() != fmt.Sprintf("{\"status\":\"%s\",\"pr\":22}\n", want) || diagnostic.Len() != 0 {
					t.Fatal(rc, reads, calls, out.String())
				}
			} else if rc != 1 || strings.Contains(diagnostic.String(), "credential") {
				t.Fatal(rc, diagnostic.String())
			}
			if mode == "publish_error" || mode == "factory_error" {
				if out.Len() != 0 || diagnostic.String() != "{\"status\":\"blocked\",\"reason\":\"publication_blocked\"}\n" {
					t.Fatal("unsafe or ambiguous error diagnostic", out.String(), diagnostic.String())
				}
			}
			switch mode {
			case "duplicate", "unknown", "missing", "bad_base", "bad_path", "bad_hash", "invalid_stage", "redaction":
				if reads != 0 || calls != 0 {
					t.Fatal("publication credentials accessed before validation")
				}
			}
		})
	}
	if rc := run(ctx, append([]string{"publish"}, args...), io.Discard, io.Discard, func(string) string { return "" }, nil); rc != 1 {
		t.Fatal(rc)
	}
}
