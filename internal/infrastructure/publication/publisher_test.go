package publication

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/sherzot/sherzot/internal/application"
)

type pubTransport func(*http.Request) (*http.Response, error)

func (f pubTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const (
	pb     = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	pt     = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	pn     = "cccccccccccccccccccccccccccccccccccccccc"
	pc     = "dddddddddddddddddddddddddddddddddddddddd"
	po     = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	ph     = "ffffffffffffffffffffffffffffffffffffffff"
	phTree = "1212121212121212121212121212121212121212"
)

func pubCandidate(t *testing.T) application.Candidate {
	t.Helper()
	c, err := application.NewCandidate([]application.Artifact{{Path: application.ReadmePath, Content: []byte("readme")}, {Path: application.SVGPath, Content: []byte("svg")}, {Path: application.SnapshotPath, Content: []byte("json")}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type pubFixture struct {
	calls, writes, fail int
	mode                string
	c                   application.Candidate
	old, want           []treeEntry
	archived            []treeEntry
	staleCandidate      application.Candidate
	staleTree           []treeEntry
	staleBranch         string
	branch              string
}

func pubFake(t *testing.T, mode string, fail int) (*Publisher, *pubFixture) {
	t.Helper()
	c := pubCandidate(t)
	f := &pubFixture{mode: mode, fail: fail, c: c, branch: automationPrefix + pb + "-" + sum(c.Manifest)}
	f.old = []treeEntry{{"legacy.svg", "100644", "blob", po}}
	f.want = append([]treeEntry{}, f.old...)
	for _, a := range c.Artifacts {
		f.want = append(f.want, treeEntry{a.Path, "100644", "blob", blobSHA(a.Content)})
	}
	staleArtifacts := append([]application.Artifact{}, c.Artifacts...)
	staleArtifacts[0].Content = []byte("previous candidate")
	var err error
	f.staleCandidate, err = application.NewCandidate(staleArtifacts)
	if err != nil {
		t.Fatal(err)
	}
	prior := pb
	if strings.HasPrefix(mode, "archived_") {
		prior = ph
	}
	f.staleBranch = automationPrefix + prior + "-" + sum(f.staleCandidate.Manifest)
	f.archived = append([]treeEntry{}, f.old...)
	f.staleTree = append([]treeEntry{}, f.old...)
	for _, a := range f.staleCandidate.Artifacts {
		f.staleTree = append(f.staleTree, treeEntry{a.Path, "100644", "blob", blobSHA(a.Content)})
	}
	// Simulate main advancing with a code-only change after the old PR.
	if prior != pb {
		newLeaf := treeEntry{"publisher.go", "100644", "blob", ph}
		f.old = append(f.old, newLeaf)
		f.want = append(f.want, newLeaf)
	}
	if mode == "no_change" {
		f.old = append([]treeEntry{}, f.want...)
	}
	if mode == "bad_mode" {
		f.old = append(f.old, treeEntry{application.ReadmePath, "120000", "blob", po})
	}
	p, err := NewPublisher("ghs_testonly123456789")
	if err != nil {
		t.Fatal(err)
	}
	p.http.Transport = pubTransport(func(r *http.Request) (*http.Response, error) {
		f.calls++
		if r.Method != "GET" {
			f.writes++
		}
		if r.URL.Host != "api.github.com" || r.URL.Scheme != "https" || r.Header.Get("Authorization") != "Bearer ghs_testonly123456789" {
			t.Fatal("request boundary")
		}
		response := func(status int, v any) (*http.Response, error) {
			b, _ := json.Marshal(v)
			return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(b)))}, nil
		}
		if f.calls == f.fail {
			return response(500, map[string]string{"secret": "raw-error"})
		}
		path := strings.TrimPrefix(r.URL.Path, repository)
		repo := repoIdentity{profileRepoID, "sherzot/sherzot", false}
		makePR := func() pull {
			var x pull
			x.User = pullAuthor{publisherBotID, publisherBotLogin, "Bot"}
			x.Number = 22
			x.State = "open"
			x.Head.Ref = f.branch
			x.Head.SHA = pc
			x.Head.Repo = repo
			x.Base.Ref = "main"
			x.Base.SHA = pb
			x.Base.Repo = repo
			return x
		}
		switch {
		case path == "/installation/repositories":
			if mode == "bad_install" {
				repo.Private = true
			}
			return response(200, map[string]any{"total_count": 1, "repositories": []repoIdentity{repo}})
		case strings.HasPrefix(path, "/rules/branches/"):
			types := []rule{{Type: "deletion"}, {Type: "non_fast_forward"}}
			switch {
			case path == "/rules/branches/main":
				var pr, ci rule
				_ = json.Unmarshal([]byte(`{"type":"pull_request","parameters":{"required_approving_review_count":0,"dismiss_stale_reviews_on_push":true,"require_last_push_approval":false,"allowed_merge_methods":["squash"]}}`), &pr)
				_ = json.Unmarshal([]byte(`{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"validate","integration_id":15368}]}}`), &ci)
				if mode == "bad_solo_owner_rule" {
					pr.Parameters.LastPush = nil
				}
				if mode != "bad_main_rule" {
					types = append(types, pr, ci, rule{Type: "update"})
				}
			case strings.Contains(path, automationPrefix):
				if mode != "bad_bot_rule" {
					types = append(types, rule{Type: "creation"}, rule{Type: "update"})
				}
				if mode == "bad_bot_del" {
					types = nil
				}
			default:
				if mode != "bad_ref_rule" {
					types = append(types, rule{Type: "creation"}, rule{Type: "update"})
				}
			}
			return response(200, types)
		case path == "/git/ref/heads/main":
			if mode == "drift" {
				return response(200, refObject{object{po}})
			}
			return response(200, refObject{object{pb}})
		case path == "/git/commits/"+pb:
			return response(200, commitObject{SHA: pb, Tree: object{pt}})
		case path == "/git/trees/"+pt:
			return response(200, treeResponse{SHA: pt, Tree: f.old, Truncated: mode == "truncated"})
		case path == "/compare/"+ph+"..."+pb:
			status := "ahead"
			if mode == "archived_diverged" || mode == "archived_original_base_diverged" {
				status = "diverged"
			}
			return response(200, map[string]any{"status": status, "ahead_by": 1, "behind_by": 0, "base_commit": object{ph}, "merge_base_commit": object{ph}})
		case path == "/git/commits/"+ph:
			return response(200, commitObject{SHA: ph, Tree: object{phTree}})
		case path == "/git/trees/"+phTree:
			return response(200, treeResponse{SHA: phTree, Tree: f.archived})
		case path == "/pulls" && r.Method == "GET":
			x := makePR()
			switch mode {
			case "existing", "existing_bad_tree", "existing_wrong_base":
				if mode == "existing_wrong_base" {
					x.Base.SHA = ph
				}
				return response(200, []pull{x})
			case "malformed":
				x.Head.Ref = automationPrefix + "old"
				return response(200, []pull{x})
			case "duplicate":
				return response(200, []pull{x, x})
			case "foreign":
				x.Head.Repo.ID = 42
				return response(200, []pull{x})
			case "wrong_author":
				x.User.ID = 42
				return response(200, []pull{x})
			case "bot_wrong_namespace":
				x.Head.Ref = "manual-branch"
				return response(200, []pull{x})
			case "manual_pr":
				x.Head.Ref = "manual-branch"
				x.User = pullAuthor{42, "owner", "User"}
				return response(200, []pull{x})
			}
			if strings.HasPrefix(mode, "stale_") || strings.HasPrefix(mode, "archived_") {
				x.Head.Ref = f.staleBranch
				// GitHub may report the PR creation-time base instead of the live tip.
				if strings.HasPrefix(mode, "archived_original_base") {
					x.Base.SHA = ph
				}
				switch mode {
				case "archived_unrelated_base":
					x.Base.SHA = po
				case "archived_missing_base":
					x.Base.SHA = ""
				}
				if mode == "stale_bad_digest" {
					x.Head.Ref = automationPrefix + pb + "-" + strings.Repeat("1", 64)
				}
				return response(200, []pull{x})
			}
			return response(200, []pull{})
		case path == "/git/commits/"+pc:
			parent := pb
			if strings.HasPrefix(mode, "archived_") {
				parent = ph
			}
			if mode == "stale_bad_parent" || mode == "archived_original_base_wrong_parent" {
				parent = po
			}
			return response(200, commitObject{pc, object{pn}, []object{{parent}}})
		case strings.HasPrefix(path, "/git/ref/heads/"+automationPrefix):
			sha := pc
			if mode == "stale_ref_drift" || mode == "archived_original_base_ref_drift" {
				sha = po
			}
			return response(200, refObject{object{sha}})
		case strings.HasPrefix(path, "/git/blobs/") && r.Method == "GET":
			for _, a := range f.staleCandidate.Artifacts {
				sha := blobSHA(a.Content)
				if path == "/git/blobs/"+sha {
					content := base64.StdEncoding.EncodeToString(a.Content)
					if mode == "stale_bad_blob" || mode == "archived_original_base_bad_blob" {
						content = base64.StdEncoding.EncodeToString([]byte("tampered"))
					}
					return response(200, map[string]any{"sha": sha, "encoding": "base64", "size": len(a.Content), "content": content})
				}
			}
			return response(404, map[string]string{})
		case path == "/git/blobs" && r.Method == "POST":

			var x map[string]string
			_ = json.NewDecoder(r.Body).Decode(&x)
			raw, err := base64.StdEncoding.DecodeString(x["content"])
			if err != nil || x["encoding"] != "base64" {
				t.Fatal("bad blob")
			}
			sha := blobSHA(raw)
			if mode == "bad_blob" {
				sha = po
			}
			return response(201, object{sha})
		case path == "/git/trees" && r.Method == "POST":
			var x struct {
				Base string      `json:"base_tree"`
				Tree []treeEntry `json:"tree"`
			}
			_ = json.NewDecoder(r.Body).Decode(&x)
			if x.Base != pt || len(x.Tree) != 3 {
				t.Fatal("incorrect tree write")
			}
			return response(201, object{pn})
		case path == "/git/trees/"+pn:
			entries := f.want
			if mode == "bad_tree" || mode == "existing_bad_tree" {
				entries = f.old
			}
			if strings.HasPrefix(mode, "stale_") || strings.HasPrefix(mode, "archived_") {
				entries = append([]treeEntry{}, f.staleTree...)
				switch mode {
				case "stale_extra_path":
					entries = append(entries, treeEntry{"unexpected", "100644", "blob", po})
				case "stale_bad_mode":
					entries[1].Mode = "120000"
				case "stale_missing_path":
					entries = entries[:len(entries)-1]
				}
			}
			return response(200, treeResponse{SHA: pn, Tree: entries})
		case path == "/git/commits" && r.Method == "POST":
			parents := []object{{pb}}
			if mode == "bad_commit" {
				parents = append(parents, object{po})
			}
			return response(201, commitObject{pc, object{pn}, parents})
		case path == "/git/refs" && r.Method == "POST":
			var x map[string]string
			_ = json.NewDecoder(r.Body).Decode(&x)
			if len(x) != 2 || x["ref"] != "refs/heads/"+f.branch || x["sha"] != pc {
				t.Fatal("unexpected ref write")
			}
			sha := pc
			if mode == "bad_branch" {
				sha = po
			}
			return response(201, refObject{object{sha}})
		case path == "/pulls" && r.Method == "POST":
			var x map[string]string
			_ = json.NewDecoder(r.Body).Decode(&x)
			if x["head"] != f.branch || x["base"] != "main" {
				t.Fatal("wrong PR target")
			}
			pr := makePR()
			if mode == "bad_pr" {
				pr.Head.SHA = po
			}
			if mode == "bad_pr_base" {
				pr.Base.SHA = ph
			}
			return response(201, pr)
		}
		t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		return nil, errors.New("unexpected")
	})
	return p, f
}
func TestPublisher(t *testing.T) {
	ctx := context.Background()
	p, f := pubFake(t, "", 0)
	result, err := p.Publish(ctx, pb, pt, f.c)
	if err != nil || result.Status != "created_pr" || result.PR != 22 || f.writes != 7 {
		t.Fatalf("%+v %v writes %d", result, err, f.writes)
	}
	count := f.calls
	for i := 1; i <= count; i++ {
		t.Run(fmt.Sprintf("request_failure_%d", i), func(t *testing.T) {
			p, f := pubFake(t, "", i)
			if _, err := p.Publish(ctx, pb, pt, f.c); !errors.Is(err, ErrPublish) || f.calls != i {
				t.Fatalf("did not stop %d: %v", f.calls, err)
			}
		})
	}
	for _, mode := range []string{"bad_install", "bad_main_rule", "bad_solo_owner_rule", "bad_ref_rule", "drift", "truncated", "bad_mode", "malformed", "bad_bot_rule", "bad_bot_del", "bad_blob", "bad_tree", "bad_commit", "bad_branch", "bad_pr", "bad_pr_base", "duplicate", "foreign", "wrong_author", "bot_wrong_namespace", "existing_bad_tree", "existing_wrong_base", "stale_bad_digest", "stale_bad_parent", "stale_ref_drift", "stale_bad_blob", "stale_extra_path", "stale_bad_mode", "stale_missing_path", "archived_diverged", "archived_unrelated_base", "archived_missing_base", "archived_original_base_diverged", "archived_original_base_wrong_parent", "archived_original_base_ref_drift", "archived_original_base_bad_blob"} {
		t.Run(mode, func(t *testing.T) {
			p, f := pubFake(t, mode, 0)
			if _, err := p.Publish(ctx, pb, pt, f.c); !errors.Is(err, ErrPublish) {
				t.Fatal("expected blocked", err)
			}
			if (mode == "bad_solo_owner_rule" || mode == "duplicate" || mode == "foreign" || mode == "wrong_author" ||
				mode == "bot_wrong_namespace" || mode == "malformed" || mode == "existing_bad_tree" || mode == "existing_wrong_base" ||
				strings.HasPrefix(mode, "stale_") || strings.HasPrefix(mode, "archived_")) && f.writes != 0 {
				t.Fatal("invalid governance or PR allowed a write")
			}
		})
	}
	for _, mode := range []string{"existing", "no_change", "stale_valid", "archived_valid", "archived_original_base"} {
		t.Run(mode, func(t *testing.T) {
			p, f := pubFake(t, mode, 0)
			r, err := p.Publish(ctx, pb, pt, f.c)
			want := mode
			if mode == "existing" {
				want = "existing_pr"
			} else if mode != "no_change" {
				want = "awaiting_owner_review"
				if r.Branch != f.staleBranch || r.PR != 22 {
					t.Fatal("wrong review metadata", r)
				}
			}
			if err != nil || r.Status != want || f.writes != 0 {
				t.Fatal(r, err, f.writes)
			}
		})
	}
	t.Run("stale_read_failures", func(t *testing.T) {
		for _, mode := range []string{"stale_valid", "archived_valid", "archived_original_base"} {
			p, f := pubFake(t, mode, 0)
			if r, err := p.Publish(ctx, pb, pt, f.c); err != nil || r.Status != "awaiting_owner_review" {
				t.Fatal(r, err)
			}
			for i := 1; i <= f.calls; i++ {
				p, fixture := pubFake(t, mode, i)
				if _, err := p.Publish(ctx, pb, pt, fixture.c); !errors.Is(err, ErrPublish) || fixture.calls != i || fixture.writes != 0 {
					t.Fatal("did not fail closed", mode, i, err)
				}
			}
		}
	})
	t.Run("manual_pr_does_not_block", func(t *testing.T) {
		p, f := pubFake(t, "manual_pr", 0)
		if r, err := p.Publish(ctx, pb, pt, f.c); err != nil || r.Status != "created_pr" || f.writes != 7 {
			t.Fatal(r, err, f.writes)
		}
	})
	t.Run("invalid_candidate", func(t *testing.T) {
		p, f := pubFake(t, "", 0)
		f.c.Manifest = []byte("bad")
		if _, err := p.Publish(ctx, pb, pt, f.c); err == nil || f.calls != 0 {
			t.Fatal(err)
		}
	})
	t.Run("invalid_identity", func(t *testing.T) {
		p, f := pubFake(t, "", 0)
		if _, err := p.Publish(ctx, "bad", pt, f.c); err == nil || f.calls != 0 {
			t.Fatal(err)
		}
	})
}
func TestRequiredMainRulesSoloOwner(t *testing.T) {
	const solo = `{"type":"pull_request","parameters":{"required_approving_review_count":0,"dismiss_stale_reviews_on_push":true,"require_last_push_approval":false,"allowed_merge_methods":["squash"]}}`
	const ci = `{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":true,"required_status_checks":[{"context":"validate","integration_id":15368}]}}`
	for _, tc := range []struct {
		name string
		pr   string
		ci   string
		omit string
		want bool
	}{
		{"solo", solo, ci, "", true},
		{"old_review_count", strings.Replace(solo, "count\":0", "count\":1", 1), ci, "", false},
		{"missing_review_count", strings.Replace(solo, `"required_approving_review_count":0,`, "", 1), ci, "", false},
		{"last_push_required", strings.Replace(solo, "approval\":false", "approval\":true", 1), ci, "", false},
		{"missing_last_push", strings.Replace(solo, `"require_last_push_approval":false,`, "", 1), ci, "", false},
		{"stale_dismissal_off", strings.Replace(solo, "push\":true", "push\":false", 1), ci, "", false},
		{"missing_merge_methods", strings.Replace(solo, `,"allowed_merge_methods":["squash"]`, "", 1), ci, "", false},
		{"non_squash", strings.Replace(solo, `["squash"]`, `["merge"]`, 1), ci, "", false},
		{"multiple_methods", strings.Replace(solo, `["squash"]`, `["squash","rebase"]`, 1), ci, "", false},
		{"missing_pr", solo, ci, "pull_request", false},
		{"non_strict_ci", solo, strings.Replace(ci, "policy\":true", "policy\":false", 1), "", false},
		{"wrong_ci_source", solo, strings.Replace(ci, "15368", "15369", 1), "", false},
		{"missing_ci", solo, ci, "required_status_checks", false},
		{"missing_update", solo, ci, "update", false},
		{"missing_delete", solo, ci, "deletion", false},
		{"missing_force", solo, ci, "non_fast_forward", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var pr, check rule
			if err := json.Unmarshal([]byte(tc.pr), &pr); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tc.ci), &check); err != nil {
				t.Fatal(err)
			}
			var rules []rule
			for _, r := range []rule{pr, check, {Type: "update"}, {Type: "deletion"}, {Type: "non_fast_forward"}} {
				if r.Type != tc.omit {
					rules = append(rules, r)
				}
			}
			if got := requiredMainRules(rules); got != tc.want {
				t.Fatalf("requiredMainRules = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPublisherHTTPBoundary(t *testing.T) {
	for _, s := range []string{"", "ghp_123456789012345", "ghs_short", "ghs_illegal\n123456789"} {
		if _, err := NewPublisher(s); err == nil {
			t.Fatal("credential accepted")
		}
	}
	for _, mode := range []string{"link", "malformed", "redirect", "transport", "oversize"} {
		t.Run(mode, func(t *testing.T) {
			p, _ := NewPublisher("ghs_testonly123456789")
			p.http.Transport = pubTransport(func(r *http.Request) (*http.Response, error) {
				if mode == "transport" {
					return nil, errors.New("sensitive")
				}
				h := make(http.Header)
				data := "{}"
				status := 200
				switch mode {
				case "link":
					h.Set("Link", `<https://api.github.com/foo>; rel="next"`)
				case "malformed":
					data = "invalid"
				case "redirect":
					status = 302
					h.Set("Location", "https://example.org")
				case "oversize":
					data = strings.Repeat("a", 16*1024*1024+1)
				}
				return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(data))}, nil
			})
			var out object
			if !errors.Is(p.request(context.Background(), "GET", repository, nil, &out, 200), ErrPublish) {
				t.Fatal("not blocked")
			}
		})
	}
}
