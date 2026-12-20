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
	pb = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	pt = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	pn = "cccccccccccccccccccccccccccccccccccccccc"
	pc = "dddddddddddddddddddddddddddddddddddddddd"
	po = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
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
		case path == "/pulls" && r.Method == "GET":
			x := makePR()
			switch mode {
			case "existing":
				return response(200, []pull{x})
			case "stale":
				x.Head.Ref = automationPrefix + "old"
				return response(200, []pull{x})
			case "duplicate":
				return response(200, []pull{x, x})
			}
			return response(200, []pull{})
		case path == "/git/commits/"+pc:
			return response(200, commitObject{pc, object{pn}, []object{{pb}}})
		case strings.HasPrefix(path, "/git/ref/heads/"+automationPrefix):
			return response(200, refObject{object{pc}})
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
			if mode == "bad_tree" {
				entries = f.old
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
	for _, mode := range []string{"bad_install", "bad_main_rule", "bad_solo_owner_rule", "bad_ref_rule", "drift", "truncated", "bad_mode", "stale", "bad_bot_rule", "bad_bot_del", "bad_blob", "bad_tree", "bad_commit", "bad_branch", "bad_pr", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			p, f := pubFake(t, mode, 0)
			if _, err := p.Publish(ctx, pb, pt, f.c); !errors.Is(err, ErrPublish) {
				t.Fatal("expected blocked", err)
			}
			if mode == "bad_solo_owner_rule" && f.writes != 0 {
				t.Fatal("invalid governance allowed a write")
			}
		})
	}
	for _, mode := range []string{"existing", "no_change"} {
		t.Run(mode, func(t *testing.T) {
			p, f := pubFake(t, mode, 0)
			r, err := p.Publish(ctx, pb, pt, f.c)
			want := mode
			if mode == "existing" {
				want = "existing_pr"
			}
			if err != nil || r.Status != want || f.writes != 0 {
				t.Fatal(r, err, f.writes)
			}
		})
	}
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
