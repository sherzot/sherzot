package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/sherzot/sherzot/internal/config"
)

func mockEvidence(t *testing.T, f transportFunc) *EvidenceClient {
	t.Helper()
	c, err := New(profile(), "")
	if err != nil {
		t.Fatal(err)
	}
	return newEvidenceClient(c, f)
}
func TestEvidenceHTTP(t *testing.T) {
	c, err := NewEvidenceClient(profile())
	if err != nil {
		t.Fatal(err)
	}
	if c.client.token != "" || c.client.http.Transport == nil || c.client.http.Jar != nil {
		t.Fatal("client")
	}
	if _, err = NewEvidenceClient(config.Profile{}); err == nil {
		t.Fatal("config")
	}
	for _, path := range []string{"/repos/sherzot/a", "/repos/sherzot/a/git/ref/heads/feature/x", "/repos/sherzot/a/git/ref/tags/v1", "/repos/sherzot/a/releases?per_page=10", "/repos/sherzot/a/git/commits/" + strings.Repeat("a", 40)} {
		u, _ := url.Parse("https://api.github.com" + path)
		if !evidenceURL(u, "sherzot") {
			t.Fatal(path)
		}
	}
	for _, path := range []string{"/repos/else/a", "/repos/sherzot/..", "/repos/sherzot/a/git/ref/heads/../main", "/repos/sherzot/a/git/ref/heads/x.lock", "/repos/sherzot/a/git/trees/no", "/repos/sherzot/a/releases?per_page=100", "/repos/sherzot/a/git/unknown/" + strings.Repeat("a", 40), "/repos/sherzot/a/git/ref/tags/a/b", "/repos/sherzot/a/git/ref", "/repos/sherzot/a?x=1", "/repos/sherzot/a/git/ref/heads/.abc", "/repos/sherzot/a/git/ref/heads/x.", "/repos/sherzot/a/git/ref/heads/a%2Fb"} {
		u, _ := url.Parse("https://api.github.com" + path)
		if evidenceURL(u, "sherzot") {
			t.Fatal(path)
		}
	}
	calls := 0
	c = mockEvidence(t, func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "GET" || req.URL.Host != host || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.Header.Get("X-GitHub-Api-Version") != config.APIVersion {
			t.Fatal("unsafe")
		}
		return response(200, "[]", nil), nil
	})
	if _, err = c.ListPublicRepositories(context.Background()); err != nil {
		t.Fatal(err)
	}
	c.ReserveFinalDiscovery()
	if c.budget.reserve != 3 || !c.CanCollect() {
		t.Fatal("reserve")
	}
	req, _ := http.NewRequest("POST", "https://api.github.com/repos/sherzot/a", nil)
	if _, err = c.budget.RoundTrip(req); err == nil {
		t.Fatal("POST")
	}
	req, _ = http.NewRequest("GET", "https://evil.example/repos/sherzot/a", nil)
	if _, err = c.budget.RoundTrip(req); err == nil {
		t.Fatal("host")
	}
	req, _ = http.NewRequest("GET", "https://api.github.com/repos/sherzot/a", nil)
	req.Header.Set("Authorization", "SECRET")
	if _, err = c.budget.RoundTrip(req); err == nil {
		t.Fatal("credential")
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	c.budget.remaining = 3
	if c.CanCollect() {
		t.Fatal("budget")
	}
	var dst any
	if _, err = c.getEvidence(context.Background(), "a", "", 100, &dst); err == nil {
		t.Fatal("reserve")
	}
	for _, tc := range []struct {
		body   string
		status int
		h      http.Header
		fail   bool
	}{{"{}", 200, nil, false}, {"{}", 302, http.Header{"Location": {"https://evil.example"}}, true}, {"{", 200, nil, true}, {"{} {}", 200, nil, true}, {"{\"id\":1,\"ID\":2}", 200, nil, true}, {"[]", 200, http.Header{"X-Ratelimit-Remaining": {"0"}}, false}, {"[]", 200, http.Header{"X-Ratelimit-Remaining": {"bad"}}, true}, {"null", 404, nil, true}, {strings.Repeat(" ", 101), 200, nil, true}} {
		c = mockEvidence(t, func(*http.Request) (*http.Response, error) { return response(tc.status, tc.body, tc.h), nil })
		_, err = c.getEvidence(context.Background(), "a", "", 100, &dst)
		if (err != nil) != tc.fail {
			t.Fatalf("%+v: %v", tc, err)
		}
	}
	c = mockEvidence(t, func(*http.Request) (*http.Response, error) { return nil, errors.New("SECRET") })
	if _, err = c.getEvidence(context.Background(), "a", "", 100, &dst); err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatal("transport error")
	}
}
func TestEvidenceBudgetAndPagination(t *testing.T) {
	c := mockEvidence(t, func(*http.Request) (*http.Response, error) { return response(200, "[]", nil), nil })
	ctx := context.Background()
	var v any
	for i := 0; i < requestBudget; i++ {
		if _, err := c.getEvidence(ctx, "a", "", 100, &v); err != nil {
			t.Fatal(i, err)
		}
	}
	if c.budget.attempts != 55 {
		t.Fatal(c.budget.attempts)
	}
	if _, err := c.getEvidence(ctx, "a", "", 100, &v); err == nil {
		t.Fatal("budget bypass")
	}
	// Identical duplicate IDs are stricter in P3 than P1.
	c = mockEvidence(t, func(*http.Request) (*http.Response, error) { return response(200, "[{\"id\":1},{\"id\":1}]", nil), nil })
	if _, err := c.ListPublicRepositories(ctx); err == nil {
		t.Fatal("duplicate")
	}
	c = mockEvidence(t, func(*http.Request) (*http.Response, error) { return response(200, "bad", nil), nil })
	if _, err := c.ListPublicRepositories(ctx); err == nil {
		t.Fatal("bad page")
	}
}

func TestEvidenceMultiPage(t *testing.T) {
	ctx := context.Background()
	p := profile()
	p.PageSize = 1
	c, err := New(p, "")
	if err != nil {
		t.Fatal(err)
	}
	m := fixtures(t)
	var rows []map[string]any
	if json.Unmarshal(m["/users/sherzot/repos"], &rows) != nil {
		t.Fatal("fixture")
	}
	second := map[string]any{}
	for k, v := range rows[0] {
		second[k] = v
	}
	second["id"] = float64(124)
	second["name"] = "next"
	second["full_name"] = "sherzot/next"
	second["html_url"] = "https://github.com/sherzot/next"
	e := newEvidenceClient(c, transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Query().Get("page") == "1" {
			b, _ := json.Marshal(rows)
			return response(200, string(b), http.Header{"Link": {"<" + c.pageURL(2).String() + ">; rel=\"next\""}}), nil
		}
		b, _ := json.Marshal([]map[string]any{second})
		return response(200, string(b), nil), nil
	}))
	got, err := e.ListPublicRepositories(ctx)
	if err != nil || len(got) != 2 || e.budget.attempts != 2 {
		t.Fatal(err, len(got))
	}
	e.ReserveFinalDiscovery()
	if e.budget.reserve != 6 {
		t.Fatal("reserve")
	}
}

func TestStrictP3Pagination(t *testing.T) {
	p := profile()
	p.PageSize = 1
	for _, tc := range []struct {
		name  string
		links [][]string
		rows  []int
		ok    bool
	}{
		{"contradictory last", [][]string{{"last:2"}}, []int{1}, false},
		{"last lost", [][]string{{"next:2", "last:3"}, {}}, []int{1, 1}, false},
		{"next beyond last", [][]string{{"next:2", "last:1"}}, []int{1}, false},
		{"last conflict", [][]string{{"next:2", "last:3"}, {"next:3", "last:4"}}, []int{1, 1}, false},
		{"duplicate", [][]string{{"last:2", "last:2", "next:2"}}, []int{1}, false},
		{"bad host", [][]string{{"evil:2"}}, []int{1}, false},
		{"bad query", [][]string{{"query:2"}}, []int{1}, false},
		{"malformed", [][]string{{"malformed:2"}}, []int{1}, false},
		{"prev wrong", [][]string{{"prev:1"}}, []int{1}, false},
		{"first wrong", [][]string{{"first:2"}}, []int{1}, false},
		{"jump", [][]string{{"next:3"}}, []int{1}, false},
		{"empty nonterminal", [][]string{{"next:2"}}, []int{0}, false},
		{"empty advertised page", [][]string{{"next:2", "last:2"}, {}}, []int{1, 0}, false},
		{"valid three", [][]string{{"next:2", "last:3"}, {"prev:1", "next:3"}, {"prev:2", "first:1"}}, []int{1, 1, 1}, true},
		{"valid full terminal", [][]string{{}}, []int{1}, true},
		{"valid empty first", [][]string{{}}, []int{0}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := New(p, "")
			if err != nil {
				t.Fatal(err)
			}
			m := fixtures(t)
			var rows []map[string]any
			if json.Unmarshal(m["/users/sherzot/repos"], &rows) != nil {
				t.Fatal("fixture")
			}
			e := newEvidenceClient(c, transportFunc(func(req *http.Request) (*http.Response, error) {
				page := 0
				fmt.Sscan(req.URL.Query().Get("page"), &page)
				if page < 1 || page > len(tc.links) {
					t.Fatal("unexpected request")
				}
				var links []string
				for _, spec := range tc.links[page-1] {
					rel, num, _ := strings.Cut(spec, ":")
					n := 0
					fmt.Sscan(num, &n)
					u := c.pageURL(n)
					if rel == "evil" {
						u.Host = "evil.example"
						rel = "next"
					}
					if rel == "query" {
						u.RawQuery += "&extra=1"
						rel = "next"
					}
					if rel == "malformed" {
						links = append(links, "invalid")
						continue
					}
					links = append(links, fmt.Sprintf("<%s>; rel=%q", u, rel))
				}
				row := map[string]any{}
				for k, v := range rows[0] {
					row[k] = v
				}
				name := fmt.Sprintf("project-%d", page)
				row["id"] = 123 + page
				row["name"] = name
				row["full_name"] = "sherzot/" + name
				row["html_url"] = "https://github.com/sherzot/" + name
				body := []map[string]any{}
				if tc.rows[page-1] == 1 {
					body = append(body, row)
				}
				raw, _ := json.Marshal(body)
				h := http.Header{}
				if len(links) > 0 {
					h["Link"] = links
				}
				return response(200, string(raw), h), nil
			}))
			for i := 0; i < 2; i++ {
				got, err := e.ListPublicRepositories(context.Background())
				if (err == nil) != tc.ok || !tc.ok && got != nil {
					t.Fatal("pagination verdict")
				}
				if tc.ok {
					n := 0
					for _, v := range tc.rows {
						n += v
					}
					if len(got) != n {
						t.Fatal("inventory count")
					}
				}
			}
		})
	}
}

func TestP3UnsafeMetadataBoundary(t *testing.T) {
	m := fixtures(t)
	var rows []map[string]any
	if json.Unmarshal(m["/users/sherzot/repos"], &rows) != nil {
		t.Fatal("fixture")
	}
	bad := "ghr_" + strings.Repeat("X", 36)
	rows[0]["description"] = bad
	raw, _ := json.Marshal(rows)
	m["/users/sherzot/repos"] = raw
	c := mockEvidence(t, fixtureTransport(t, m))
	if got, err := c.ListPublicRepositories(context.Background()); err == nil || got != nil || strings.Contains(err.Error(), bad) {
		t.Fatal("unsafe metadata")
	}
	if _, err := c.getEvidence(context.Background(), bad, "", 100, new(any)); err == nil {
		t.Fatal("unsafe name")
	}
	req, _ := http.NewRequest("GET", "https://api.github.com/repos/sherzot/"+bad, nil)
	if _, err := c.budget.RoundTrip(req); err == nil {
		t.Fatal("unsafe request")
	}
}

func TestPublicationEvidenceClientPolicy(t *testing.T) {
	c, err := NewPublicationEvidenceClient(profile())
	if err != nil || !c.publication || c.client.profile.MaxAttempts != 1 || c.client.token != "" || c.client.http.Jar != nil {
		t.Fatal("publication client policy", err)
	}
	if _, err := NewPublicationEvidenceClient(config.Profile{}); err == nil {
		t.Fatal("invalid publication config")
	}
	c = mockEvidence(t, func(req *http.Request) (*http.Response, error) {
		t.Fatal("transport must not be reached")
		return nil, nil
	})
	c.enablePublication()
	c.budget.remaining = 1
	c.budget.reserve = 3
	if !c.CanCollect() {
		t.Fatal("remote quota must not affect selection")
	}
	if _, err := c.getEvidence(context.Background(), "a", "", 100, new(any)); err == nil {
		t.Fatal("remote quota must still be enforced by transport")
	}
}
