package publication

import (
	"bytes"
	"context"
	"crypto/sha1" // Git object identity, not a cryptographic trust decision.
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sherzot/sherzot/internal/application"
)

const repository = "/repos/sherzot/sherzot"
const automationPrefix = "automation/profile-sync/"
const profileRepoID = 1483667098

var ErrPublish = errors.New("publication blocked; inspect governance and candidate")

type Publisher struct {
	token string
	http  *http.Client
}

func NewPublisher(token string) (*Publisher, error) {
	if !strings.HasPrefix(token, "ghs_") || len(token) < 16 || len(token) > 1024 || strings.ContainsAny(token, " \t\r\n\x00") {
		return nil, ErrPublish
	}
	return &Publisher{token, &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// API calls are fixed to github.com. No redirects, retries of writes, remote
// error bodies, credential logging, or URL values from source repositories.
func (p *Publisher) request(ctx context.Context, method, path string, body any, out any, want int) error {
	var b []byte
	var err error
	if body != nil {
		b, err = json.Marshal(body)
		if err != nil {
			return ErrPublish
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.github.com"+path, bytes.NewReader(b))
	if err != nil {
		return ErrPublish
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("User-Agent", "sherzot-profile-publisher")
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.http.Do(req)
	if err != nil {
		return ErrPublish
	}
	defer resp.Body.Close()
	if resp.StatusCode != want || strings.Contains(resp.Header.Get("Link"), `rel="next"`) {
		return ErrPublish
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024+1))
	if err != nil || len(raw) > 16*1024*1024 || json.Unmarshal(raw, out) != nil {
		return ErrPublish
	}
	return nil
}

type object struct {
	SHA string `json:"sha"`
}
type commitObject struct {
	SHA     string   `json:"sha"`
	Tree    object   `json:"tree"`
	Parents []object `json:"parents"`
}
type refObject struct {
	Object object `json:"object"`
}
type repoIdentity struct {
	ID       int    `json:"id"`
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
}
type rule struct {
	Type       string `json:"type"`
	Parameters struct {
		Approvals    *int     `json:"required_approving_review_count"`
		DismissStale bool     `json:"dismiss_stale_reviews_on_push"`
		LastPush     *bool    `json:"require_last_push_approval"`
		MergeMethods []string `json:"allowed_merge_methods"`
		Strict       bool     `json:"strict_required_status_checks_policy"`
		Checks       []struct {
			Context       string `json:"context"`
			IntegrationID int    `json:"integration_id"`
		} `json:"required_status_checks"`
	} `json:"parameters"`
}

func requiredMainRules(rules []rule) bool {
	var pr, ci, ff, del, update bool
	for _, r := range rules {
		switch r.Type {
		case "pull_request":
			// Solo-owner policy still requires a PR, squash-only merging and
			// explicit settings. Omitted zero-valued JSON fields are not proof.
			pr = pr || (r.Parameters.Approvals != nil && *r.Parameters.Approvals == 0 &&
				r.Parameters.DismissStale && r.Parameters.LastPush != nil && !*r.Parameters.LastPush &&
				len(r.Parameters.MergeMethods) == 1 && r.Parameters.MergeMethods[0] == "squash")
		case "required_status_checks":
			for _, c := range r.Parameters.Checks {
				if c.Context == "validate" && c.IntegrationID == 15368 && r.Parameters.Strict {
					ci = true
				}
			}
		case "non_fast_forward":
			ff = true
		case "deletion":
			del = true
		case "update":
			update = true
		}
	}
	return pr && ci && ff && del && update
}
func (p *Publisher) governance(ctx context.Context) error {
	var installed struct {
		Total        int            `json:"total_count"`
		Repositories []repoIdentity `json:"repositories"`
	}
	if p.request(ctx, "GET", "/installation/repositories?per_page=100", nil, &installed, 200) != nil || installed.Total != 1 || len(installed.Repositories) != 1 || installed.Repositories[0] != (repoIdentity{profileRepoID, "sherzot/sherzot", false}) {
		return ErrPublish
	}
	var rules []rule
	if p.request(ctx, "GET", repository+"/rules/branches/main?per_page=100", nil, &rules, 200) != nil || !requiredMainRules(rules) {
		return ErrPublish
	}
	// Actual ruleset bypass actors and wildcard coverage require owner-side
	// authenticated configuration evidence before enabling this workflow.
	// Check effective protection for representative existing non-publisher refs.
	for _, branch := range []string{"metrics", "output", "feat/profile-engine-protection-probe"} {
		rules = nil
		if p.request(ctx, "GET", repository+"/rules/branches/"+url.PathEscape(branch)+"?per_page=100", nil, &rules, 200) != nil {
			return ErrPublish
		}
		var update, create, del, ff bool
		for _, r := range rules {
			switch r.Type {
			case "update":
				update = true
			case "creation":
				create = true
			case "deletion":
				del = true
			case "non_fast_forward":
				ff = true
			}
		}
		if !update || !create || !del || !ff {
			return ErrPublish
		}
	}
	return nil
}
func (p *Publisher) main(ctx context.Context, base, tree string) error {
	var ref refObject
	var c commitObject
	if p.request(ctx, "GET", repository+"/git/ref/heads/main", nil, &ref, 200) != nil || ref.Object.SHA != base ||
		p.request(ctx, "GET", repository+"/git/commits/"+base, nil, &c, 200) != nil || c.SHA != base || c.Tree.SHA != tree {
		return ErrPublish
	}
	return nil
}

type treeEntry struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
}
type treeResponse struct {
	SHA       string      `json:"sha"`
	Truncated bool        `json:"truncated"`
	Tree      []treeEntry `json:"tree"`
}

func (p *Publisher) tree(ctx context.Context, sha string) (map[string]treeEntry, error) {
	var t treeResponse
	if p.request(ctx, "GET", repository+"/git/trees/"+sha+"?recursive=1", nil, &t, 200) != nil || t.SHA != sha || t.Truncated || len(t.Tree) > 10000 {
		return nil, ErrPublish
	}
	m := make(map[string]treeEntry)
	for _, e := range t.Tree {
		if e.Type == "tree" {
			continue
		}
		if e.Path == "" || !application.ValidGitIdentity(e.SHA) || m[e.Path].Path != "" {
			return nil, ErrPublish
		}
		m[e.Path] = e
	}
	return m, nil
}
func blobSHA(b []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}
func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func identicalTree(a, b map[string]treeEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

type pull struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	Head   struct {
		Ref  string       `json:"ref"`
		SHA  string       `json:"sha"`
		Repo repoIdentity `json:"repo"`
	} `json:"head"`
	Base struct {
		Ref  string       `json:"ref"`
		SHA  string       `json:"sha"`
		Repo repoIdentity `json:"repo"`
	} `json:"base"`
}
type PublishResult struct {
	Status string `json:"status"`
	Branch string `json:"branch,omitempty"`
	PR     int    `json:"pr,omitempty"`
}

func (p *Publisher) openPull(ctx context.Context, branch, base string, want map[string]treeEntry) (int, error) {
	var prs []pull
	if p.request(ctx, "GET", repository+"/pulls?state=open&base=main&per_page=100", nil, &prs, 200) != nil {
		return 0, ErrPublish
	}
	n := 0
	for _, r := range prs {
		if !strings.HasPrefix(r.Head.Ref, automationPrefix) {
			continue
		}
		if n != 0 || r.Number <= 0 || r.State != "open" || r.Head.Ref != branch || r.Head.Repo.ID != profileRepoID || r.Base.Repo.ID != profileRepoID || r.Base.Ref != "main" || r.Base.SHA != base || !application.ValidGitIdentity(r.Head.SHA) {
			return 0, ErrPublish
		}
		var c commitObject
		if p.request(ctx, "GET", repository+"/git/commits/"+r.Head.SHA, nil, &c, 200) != nil || c.SHA != r.Head.SHA || len(c.Parents) != 1 || c.Parents[0].SHA != base || !application.ValidGitIdentity(c.Tree.SHA) {
			return 0, ErrPublish
		}
		actual, err := p.tree(ctx, c.Tree.SHA)
		if err != nil || !identicalTree(actual, want) {
			return 0, ErrPublish
		}
		var ref refObject
		if p.request(ctx, "GET", repository+"/git/ref/heads/"+branch, nil, &ref, 200) != nil || ref.Object.SHA != r.Head.SHA {
			return 0, ErrPublish
		}
		n = r.Number
	}
	return n, nil
}

// Publish accepts independently reconstructed canonical bytes, never mutable
// stage paths. It only creates a three-path candidate and a review PR on a
// deterministic, never-reset branch. An existing stale PR fails closed.
func (p *Publisher) Publish(ctx context.Context, base, tree string, c application.Candidate) (PublishResult, error) {
	fail := func() (PublishResult, error) { return PublishResult{}, ErrPublish }
	if !application.ValidGitIdentity(base) || !application.ValidGitIdentity(tree) {
		return fail()
	}
	canonical, err := application.NewCandidate(c.Artifacts)
	if err != nil || !bytes.Equal(c.Manifest, canonical.Manifest) {
		return fail()
	}
	if p.governance(ctx) != nil || p.main(ctx, base, tree) != nil {
		return fail()
	}
	before, err := p.tree(ctx, tree)
	if err != nil {
		return fail()
	}
	want := make(map[string]treeEntry, len(before)+3)
	for k, v := range before {
		want[k] = v
	}
	var changes []treeEntry
	for _, a := range canonical.Artifacts {
		e := treeEntry{a.Path, "100644", "blob", blobSHA(a.Content)}
		if old, ok := before[a.Path]; ok && (old.Mode != "100644" || old.Type != "blob") {
			return fail()
		}
		if want[a.Path] != e {
			changes = append(changes, e)
			want[a.Path] = e
		}
	}
	branch := automationPrefix + base + "-" + sum(canonical.Manifest)
	n, err := p.openPull(ctx, branch, base, want)
	if err != nil {
		return fail()
	}
	if n != 0 {
		return PublishResult{"existing_pr", branch, n}, nil
	}
	if len(changes) == 0 {
		return PublishResult{Status: "no_change"}, nil
	}
	// Check the restricted candidate branch rules before transferring bytes.
	// Only the profile App may bypass its separate creation/update rule;
	// authenticated owner proof of that bypass list is a prerequisite.
	var rules []rule
	if p.request(ctx, "GET", repository+"/rules/branches/"+url.PathEscape(branch)+"?per_page=100", nil, &rules, 200) != nil {
		return fail()
	}
	var del, ff, create, update bool
	for _, r := range rules {
		switch r.Type {
		case "deletion":
			del = true
		case "non_fast_forward":
			ff = true
		case "creation":
			create = true
		case "update":
			update = true
		}
	}
	if !del || !ff || !create || !update || p.main(ctx, base, tree) != nil {
		return fail()
	}
	for _, e := range changes {
		var content []byte
		for _, a := range canonical.Artifacts {
			if a.Path == e.Path {
				content = a.Content
			}
		}
		var o object
		if p.request(ctx, "POST", repository+"/git/blobs", map[string]string{"encoding": "base64", "content": base64.StdEncoding.EncodeToString(content)}, &o, 201) != nil || o.SHA != e.SHA {
			return fail()
		}
	}
	var t object
	if p.request(ctx, "POST", repository+"/git/trees", map[string]any{"base_tree": tree, "tree": changes}, &t, 201) != nil || !application.ValidGitIdentity(t.SHA) {
		return fail()
	}
	actual, err := p.tree(ctx, t.SHA)
	if err != nil || !identicalTree(actual, want) {
		return fail()
	}
	var cmt commitObject
	if p.request(ctx, "POST", repository+"/git/commits", map[string]any{"message": "docs(profile): refresh verified public projects", "tree": t.SHA, "parents": []string{base}}, &cmt, 201) != nil || !application.ValidGitIdentity(cmt.SHA) || cmt.Tree.SHA != t.SHA || len(cmt.Parents) != 1 || cmt.Parents[0].SHA != base {
		return fail()
	}
	if p.main(ctx, base, tree) != nil {
		return fail()
	}
	var ref refObject
	if p.request(ctx, "POST", repository+"/git/refs", map[string]string{"ref": "refs/heads/" + branch, "sha": cmt.SHA}, &ref, 201) != nil || ref.Object.SHA != cmt.SHA {
		return fail()
	}
	if p.main(ctx, base, tree) != nil {
		return fail()
	}
	var pr pull
	if p.request(ctx, "POST", repository+"/pulls", map[string]string{"title": "Refresh verified public project profile", "head": branch, "base": "main", "body": "Deterministic public evidence candidate. Owner review, exact-HEAD CI and fresh public source verification are mandatory before squash merge. No automatic merge."}, &pr, 201) != nil || pr.Number <= 0 || pr.State != "open" || pr.Head.SHA != cmt.SHA || pr.Head.Ref != branch || pr.Head.Repo.ID != profileRepoID || pr.Base.Repo.ID != profileRepoID || pr.Base.Ref != "main" || pr.Base.SHA != base {
		return fail()
	}
	return PublishResult{"created_pr", branch, pr.Number}, nil
}
