package github

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/domain"
	"github.com/sherzot/sherzot/internal/infrastructure/evidencejson"
	"github.com/sherzot/sherzot/internal/infrastructure/render"
)

func fixtures(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	b, err := os.ReadFile("../../../testdata/evidence/http-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(b, &m) != nil {
		t.Fatal("fixture")
	}
	return m
}
func fixtureTransport(t *testing.T, m map[string]json.RawMessage) transportFunc {
	return func(r *http.Request) (*http.Response, error) {
		v, ok := m[r.URL.Path]
		if !ok {
			return response(404, "{}", nil), nil
		}
		return response(200, string(v), nil), nil
	}
}
func repoFixture(t *testing.T, c *EvidenceClient) domain.Repository {
	t.Helper()
	rs, e := c.ListPublicRepositories(context.Background())
	if e != nil || len(rs) != 1 {
		t.Fatal(e, len(rs))
	}
	c.ReserveFinalDiscovery()
	return rs[0]
}
func TestPinnedEvidence(t *testing.T) {
	ctx := context.Background()
	m := fixtures(t)
	c := mockEvidence(t, fixtureTransport(t, m))
	r := repoFixture(t, c)
	v, err := c.Collect(ctx, r)
	if err != nil || v.Revision != strings.Repeat("a", 40) || len(v.Sources) != 4 || len(v.Facts) < 5 {
		t.Fatal(err, v)
	}
	p, err := domain.ProjectFromRepository(r, domain.Featured)
	if err != nil {
		t.Fatal(err)
	}
	p.Fingerprint = domain.Fingerprint(p)
	if _, e := domain.PinnedEntry(p, v.Revision, v.Sources, v.Facts); e != nil {
		t.Fatal(e)
	}
	planned := false
	for _, f := range v.Facts {
		if f.Value == "Future feature" {
			planned = f.Kind == domain.PlannedFact
		}
		if strings.Contains(f.Value, "hidden") || strings.Contains(f.Value, "Ignore") {
			t.Fatal("injection")
		}
	}
	if !planned {
		t.Fatal("planned child")
	}
	c.budget.remaining = 1
	v, err = c.Collect(ctx, r)
	if err != nil || v.Reason != "budget" {
		t.Fatal(v, err)
	}
}
func TestEvidenceOptionalAndDrift(t *testing.T) {
	ctx := context.Background()
	prefix := "/repos/sherzot/sample"
	tree := prefix + "/git/trees/" + strings.Repeat("b", 40)
	for _, tc := range []struct {
		path  string
		body  string
		fatal bool
	}{{prefix, "{}", true}, {prefix + "/git/ref/heads/main", "{}", false}, {prefix + "/git/commits/" + strings.Repeat("a", 40), "{}", false}, {tree, "{\"sha\":\"" + strings.Repeat("b", 40) + "\",\"truncated\":true,\"tree\":[]}", false}, {tree, "{}", false}} {
		m := fixtures(t)
		m[tc.path] = json.RawMessage(tc.body)
		c := mockEvidence(t, fixtureTransport(t, m))
		r := repoFixture(t, c)
		_, err := c.Collect(ctx, r)
		if (err != nil) != tc.fatal {
			t.Fatalf("%+v %v", tc, err)
		}
	}
	m := fixtures(t)
	hits := 0
	c := mockEvidence(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == prefix+"/git/ref/heads/main" {
			hits++
			if hits == 2 {
				return response(200, "{\"ref\":\"refs/heads/main\",\"object\":{\"type\":\"commit\",\"sha\":\""+strings.Repeat("d", 40)+"\"}}", nil), nil
			}
		}
		return fixtureTransport(t, m)(req)
	})
	r := repoFixture(t, c)
	if _, err := c.Collect(ctx, r); err == nil {
		t.Fatal("drift")
	}
	for _, path := range []string{"go.mod", "package.json", "composer.json", "pom.xml", "Cargo.toml"} {
		if validManifest(path, []byte("bad")) {
			t.Fatal(path)
		}
	}
	for path, b := range map[string]string{"go.mod": "module example.com/x\ngo 1.27.5\n", "package.json": "{\"name\":\"x\"}", "composer.json": "{\"name\":\"x\"}", "pom.xml": "<project><artifactId>x</artifactId></project>"} {
		if !validManifest(path, []byte(b)) {
			t.Fatal(path)
		}
	}
	for _, b := range []string{"module", "module example.com/x\nmodule example.com/y", "module a", "module example.com/x\nbad"} {
		if validManifest("go.mod", []byte(b)) {
			t.Fatal(b)
		}
	}
}

func TestRootBlobIntegrityAndLimits(t *testing.T) {
	ctx := context.Background()
	prefix := "/repos/sherzot/sample"
	rev := strings.Repeat("a", 40)
	tree := strings.Repeat("b", 40)
	for _, mut := range []func(*treeDTO){func(v *treeDTO) { v.Tree[0].Mode = "120000" }, func(v *treeDTO) { v.Tree[0].Mode = "160000"; v.Tree[0].Type = "commit" }, func(v *treeDTO) { v.Tree[0].Size = domain.MaxReadmeEvidence + 1 }, func(v *treeDTO) { v.Tree[0].SHA = "bad" }, func(v *treeDTO) { v.Tree[0].Path = "nested/README.md" }, func(v *treeDTO) { v.Tree[0].Type = "tree" }} {
		m := fixtures(t)
		var v treeDTO
		_ = json.Unmarshal(m[prefix+"/git/trees/"+tree], &v)
		mut(&v)
		raw, _ := json.Marshal(v)
		m[prefix+"/git/trees/"+tree] = raw
		c := mockEvidence(t, fixtureTransport(t, m))
		r := repoFixture(t, c)
		ss, _, ok, err := c.rootEvidence(ctx, r, rev, tree)
		if err != nil || !ok {
			t.Fatal("root")
		}
		for _, s := range ss {
			if s.Path == "README.md" {
				t.Fatal("unsafe root source")
			}
		}
	}
	for _, mut := range []func(*blobDTO){func(b *blobDTO) { b.SHA = strings.Repeat("d", 40) }, func(b *blobDTO) { b.Size++ }, func(b *blobDTO) { b.Encoding = "raw" }, func(b *blobDTO) { b.Content = "!!" }, func(b *blobDTO) { b.Content = strings.Repeat("A", len(b.Content)) }} {
		m := fixtures(t)
		var v treeDTO
		_ = json.Unmarshal(m[prefix+"/git/trees/"+tree], &v)
		item := v.Tree[0]
		key := prefix + "/git/blobs/" + item.SHA
		var b blobDTO
		_ = json.Unmarshal(m[key], &b)
		mut(&b)
		raw, _ := json.Marshal(b)
		m[key] = raw
		c := mockEvidence(t, fixtureTransport(t, m))
		if _, ok, _ := c.blob(ctx, "sample", item); ok {
			t.Fatal("blob corruption")
		}
	}
	m := fixtures(t)
	var v treeDTO
	_ = json.Unmarshal(m[prefix+"/git/trees/"+tree], &v)
	v.Tree = append(v.Tree, v.Tree[0])
	raw, _ := json.Marshal(v)
	m[prefix+"/git/trees/"+tree] = raw
	c := mockEvidence(t, fixtureTransport(t, m))
	r := repoFixture(t, c)
	if _, _, ok, err := c.rootEvidence(ctx, r, rev, tree); ok || err != nil {
		t.Fatal("duplicate tree")
	}
}

func TestReviewHeadingContext(t *testing.T) {
	f := strings.Repeat(string(rune(96)), 3)
	src := domain.PinnedSource{Path: "README.md", Size: 1024}
	for _, tc := range []struct {
		name, body string
		want       []string
	}{
		{"nested fence", "# Overview\n" + f + string(rune(96)) + "markdown\n" + f + "\n# Hidden\n" + f + "\n" + f + string(rune(96)) + "\n# Next", []string{"Overview", "Next"}},
		{"fence info HTML", f + "html <!--\n# Hidden\n" + f + "\n# Next", []string{"Next"}},
		{"invalid closing", f + "go\n" + f + "not-close\n# Hidden\n~~~\n# Hidden\n" + f + "\n# Next", []string{"Next"}},
		{"tilde CRLF", "~~~text\r\n    ~~~\r\n# Hidden\r\n~~~~   \r\n# Next", []string{"Next"}},
		{"html pre", "<pre>\n# Hidden\n</pre>\n# Next", []string{"Next"}},
		{"html nested", "<div align=\"center\">\n<div>\n# Hidden\n</div>\n# Hidden\n</div>\n# Hidden\n\n# Next", []string{"Next"}},
		{"html raw", "<script>\n# Hidden\n</script>\n# Next", []string{"Next"}},
		{"html unclosed", "<div/>\n# Hidden", nil},
		{"comment", "<!--\n# Hidden\n-->\n# Next", []string{"Next"}},
		{"mixed comment", "<!-- --> <pre>\n# Hidden", nil},
		{"ambiguous HTML", "<div\n# Hidden", nil},
		{"indent and quote", "    # Hidden\n> # Hidden\n# Hidden\n\n# Next", []string{"Next"}},
		{"list nested", "- Example\n    " + f + "\n# Hidden", nil},
		{"roadmap", "# Roadmap\n" + f + "\n# Hidden\n" + f + "\n## Future work\n# Overview", []string{"Roadmap", "Future work", "Overview"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := extract(src, []byte(tc.body))
			if len(got) != len(tc.want) {
				t.Fatalf("fact count %d expected %d", len(got), len(tc.want))
			}
			for i, v := range tc.want {
				if got[i].Value != v {
					t.Fatal("wrong heading")
				}
			}
			if tc.name == "roadmap" && (got[1].Kind != domain.PlannedFact || got[2].Kind != domain.DocumentedFact) {
				t.Fatal("planned context lost")
			}
		})
	}
}

func replaceBlobFixture(t *testing.T, m map[string]json.RawMessage, path, body string) {
	t.Helper()
	prefix := "/repos/sherzot/sample"
	key := prefix + "/git/trees/" + strings.Repeat("b", 40)
	var tree treeDTO
	if json.Unmarshal(m[key], &tree) != nil {
		t.Fatal("fixture tree")
	}
	found := false
	for i := range tree.Tree {
		if tree.Tree[i].Path != path {
			continue
		}
		raw := []byte(body)
		h := sha1.New()
		fmt.Fprintf(h, "blob %d%c", len(raw), 0)
		h.Write(raw)
		sha := fmt.Sprintf("%x", h.Sum(nil))
		tree.Tree[i].SHA = sha
		tree.Tree[i].Size = len(raw)
		data, _ := json.Marshal(blobDTO{SHA: sha, Size: len(raw), Encoding: "base64", Content: base64.StdEncoding.EncodeToString(raw)})
		m[prefix+"/git/blobs/"+sha] = data
		found = true
	}
	if !found {
		t.Fatal("fixture path missing")
	}
	m[key], _ = json.Marshal(tree)
}

func TestCollectCredentialAndContext(t *testing.T) {
	ctx := context.Background()
	bad := "ghs_" + strings.Repeat("X", 36)
	for _, path := range []string{"README.md", "go.mod"} {
		m := fixtures(t)
		replaceBlobFixture(t, m, path, "# Overview\n<!-- "+bad+" -->\n")
		c := mockEvidence(t, fixtureTransport(t, m))
		r := repoFixture(t, c)
		result, err := c.Collect(ctx, r)
		if err != domain.ErrEvidence || result.Facts != nil || result.Sources != nil {
			t.Fatal("unsafe verified blob not fatal")
		}
	}
	m := fixtures(t)
	f := strings.Repeat(string(rune(96)), 3)
	replaceBlobFixture(t, m, "README.md", "# Overview\n"+f+string(rune(96))+"\n"+f+"\n# Hidden\n"+f+string(rune(96))+"\n")
	c := mockEvidence(t, fixtureTransport(t, m))
	r := repoFixture(t, c)
	v, err := c.Collect(ctx, r)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, fact := range v.Facts {
		if fact.Value == "Hidden" {
			t.Fatal("code fact")
		}
		if fact.Value == "Overview" {
			found = true
		}
	}
	if !found {
		t.Fatal("valid fact lost")
	}
	before := c.budget.attempts
	r.DefaultBranch = bad
	if _, err := c.Collect(ctx, r); err != domain.ErrEvidence || c.budget.attempts != before {
		t.Fatal("unsafe branch request")
	}
}

// Exercise the whole independent collection -> canonical preflight path,
// rather than comparing only selected claims or ignoring snapshot bytes.
func publicationSnapshot(t *testing.T, c *EvidenceClient) (domain.EnrichedSnapshot, error) {
	t.Helper()
	c.enablePublication()
	return (application.Enrich{Source: c, Policy: domain.Policy{}, Concepts: []domain.Concept{}, Timeout: time.Second}).Run(context.Background(), nil)
}

func publicationDigest(t *testing.T, s domain.EnrichedSnapshot) [32]byte {
	t.Helper()
	readme, err := os.ReadFile("../../../testdata/evidence/README.source.md")
	if err != nil {
		t.Fatal(err)
	}
	p := application.PublicationPreflight{
		Preview: application.EnrichedPreview{Renderer: render.Renderer{}, Codec: evidencejson.JSON{}},
		ValidateStage: func(_ context.Context, c application.Candidate) error {
			if len(c.Artifacts) != 3 {
				return application.ErrArtifact
			}
			return nil
		},
	}
	report, err := p.Plan(context.Background(), strings.Repeat("a", 40), strings.Repeat("b", 40), application.PublicationBaseline{Readme: readme}, s)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(report)
}

func TestPublicationIndependentDigest(t *testing.T) {
	m := fixtures(t)
	var digest [32]byte
	for _, quota := range []int{54, 30, 15} {
		t.Run(strconv.Itoa(quota), func(t *testing.T) {
			c := mockEvidence(t, func(req *http.Request) (*http.Response, error) {
				resp, err := fixtureTransport(t, m)(req)
				if req.URL.Path == "/users/sherzot/repos" {
					resp.Header.Set("X-RateLimit-Remaining", strconv.Itoa(quota))
				}
				return resp, err
			})
			s, err := publicationSnapshot(t, c)
			if quota == 15 {
				if err != ErrRateLimit || s.Entries != nil {
					t.Fatal("low quota must not produce a metadata-only candidate", err)
				}
				return
			}
			if err != nil || len(s.Entries) != 1 || s.Entries[0].EvidenceState != "pinned" {
				t.Fatal("valid evidence", err)
			}
			d := publicationDigest(t, s)
			t.Logf("quota=%d digest=%x", quota, d)
			if quota == 54 {
				digest = d
			} else if digest != d {
				t.Fatal("independent valid candidates diverge")
			}
		})
	}
	// Source drift still changes the full report digest.
	var rows []map[string]any
	if json.Unmarshal(m["/users/sherzot/repos"], &rows) != nil {
		t.Fatal("fixture")
	}
	rows[0]["description"] = "New public metadata"
	m["/users/sherzot/repos"], _ = json.Marshal(rows)
	m["/repos/sherzot/sample"], _ = json.Marshal(rows[0])
	s, err := publicationSnapshot(t, mockEvidence(t, fixtureTransport(t, m)))
	if err != nil || publicationDigest(t, s) == digest {
		t.Fatal("real drift must remain visible", err)
	}
}

func TestPublicationOptionalFailuresBlockCandidate(t *testing.T) {
	prefix := "/repos/sherzot/sample"
	commit := prefix + "/git/commits/" + strings.Repeat("a", 40)
	tree := prefix + "/git/trees/" + strings.Repeat("b", 40)
	m := fixtures(t)
	var td treeDTO
	if json.Unmarshal(m[tree], &td) != nil {
		t.Fatal("fixture")
	}
	blob := prefix + "/git/blobs/" + td.Tree[0].SHA
	for _, tc := range []struct {
		name, path, body string
		status           int
		header           http.Header
		transportErr     bool
	}{
		{"discovery no retry", "/users/sherzot/repos", "{}", 503, nil, false},
		{"metadata", prefix, "{}", 503, nil, false},
		{"pin", prefix + "/git/ref/heads/main", "{}", 503, nil, false},
		{"commit", commit, "{}", 503, nil, false},
		{"tree", tree, "{}", 503, nil, false},
		{"blob", blob, "{}", 503, nil, false},
		{"releases", prefix + "/releases", "{}", 503, nil, false},
		{"tag", prefix + "/git/ref/tags/v1.0", "{}", 503, nil, false},
		{"rate limit", commit, "{}", 429, nil, false},
		{"secondary rate limit", commit, "{}", 403, nil, false},
		{"immutable 404", blob, "{}", 404, nil, false},
		{"malformed commit", commit, "{}", 200, nil, false},
		{"malformed tree", tree, "{}", 200, nil, false},
		{"malformed blob", blob, "{}", 200, nil, false},
		{"malformed releases", prefix + "/releases", "null", 200, nil, false},
		{"malformed tag", prefix + "/git/ref/tags/v1.0", "{}", 200, nil, false},
		{"malformed JSON", commit, "{", 200, nil, false},
		{"network", blob, "", 0, nil, true},
		{"invalid quota", commit, string(m[commit]), 200, http.Header{"X-Ratelimit-Remaining": {"bad"}}, false},
		{"quota drops mid-collection", commit, string(m[commit]), 200, http.Header{"X-Ratelimit-Remaining": {"3"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hits := 0
			c := mockEvidence(t, func(req *http.Request) (*http.Response, error) {
				if req.URL.Path == tc.path {
					hits++
					if tc.transportErr {
						return nil, errors.New("untrusted transport detail")
					}
					return response(tc.status, tc.body, tc.header), nil
				}
				return fixtureTransport(t, m)(req)
			})
			s, err := publicationSnapshot(t, c)
			if err == nil || s.Entries != nil || hits != 1 || strings.Contains(err.Error(), "untrusted transport detail") {
				t.Fatal("uncertain input yielded a candidate or retry", err, hits)
			}
		})
	}
}

func TestPublicationStableFallbackAndRefDrift(t *testing.T) {
	prefix := "/repos/sherzot/sample"
	head := prefix + "/git/ref/heads/main"
	tag := prefix + "/git/ref/tags/v1.0"
	tree := prefix + "/git/trees/" + strings.Repeat("b", 40)
	commit := prefix + "/git/commits/" + strings.Repeat("a", 40)
	for _, status := range []int{404, 409} {
		m := fixtures(t)
		hits := 0
		c := mockEvidence(t, func(req *http.Request) (*http.Response, error) {
			if req.URL.Path == head {
				hits++
				return response(status, "{}", nil), nil
			}
			return fixtureTransport(t, m)(req)
		})
		s, err := publicationSnapshot(t, c)
		if err != nil || len(s.Entries) != 1 || s.Entries[0].ReasonCode != "revision_unavailable" || hits != 2 {
			t.Fatal("stable empty ref fallback", err, hits)
		}
	}
	m := fixtures(t)
	hits := 0
	c := mockEvidence(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == head {
			hits++
			if hits == 1 {
				return response(404, "{}", nil), nil
			}
		}
		return fixtureTransport(t, m)(req)
	})
	if s, err := publicationSnapshot(t, c); err == nil || s.Entries != nil {
		t.Fatal("ref became available during collection")
	}
	for _, tc := range []struct{ path, body, reason string }{
		{tree, "{\"sha\":\"" + strings.Repeat("b", 40) + "\",\"truncated\":true,\"tree\":[]}", "no_safe_evidence"},
		{tree, strings.Repeat(" ", treeResponse+1), "no_safe_evidence"},
		{commit, strings.Repeat(" ", evidenceResponse+1), "no_safe_evidence"},
		{prefix + "/releases", strings.Repeat(" ", evidenceResponse+1), "verified"},
	} {
		c := mockEvidence(t, func(req *http.Request) (*http.Response, error) {
			if req.URL.Path == tc.path {
				return response(200, tc.body, nil), nil
			}
			return fixtureTransport(t, m)(req)
		})
		s, err := publicationSnapshot(t, c)
		if err != nil || len(s.Entries) != 1 || s.Entries[0].ReasonCode != tc.reason {
			t.Fatal("stable resource fallback", err)
		}
	}
	c = mockEvidence(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == tag {
			return response(404, "{}", nil), nil
		}
		return fixtureTransport(t, m)(req)
	})
	s, err := publicationSnapshot(t, c)
	if err != nil || len(s.Entries) != 1 || s.Entries[0].EvidenceState != "pinned" {
		t.Fatal("absent release tag must retain safe pinned facts", err)
	}
	for _, f := range s.Entries[0].Facts {
		if f.Kind == domain.ReleaseFact {
			t.Fatal("absent tag became release evidence")
		}
	}
	// Actual local budget exhaustion, unlike remote quota, allows the same
	// deterministic metadata fallback on both independent runners.
	c = mockEvidence(t, fixtureTransport(t, m))
	c.enablePublication()
	r := repoFixture(t, c)
	c.budget.attempts = requestBudget - c.budget.reserve - perRepoBudget + 1
	if c.CanCollect() {
		t.Fatal("local cap bypass")
	}
	if v, err := c.Collect(context.Background(), r); err != nil || v.Reason != "budget" {
		t.Fatal("deterministic local budget", err)
	}
	// A corrupt tree cannot be silently classified as unsupported content.
	var td treeDTO
	if json.Unmarshal(m[tree], &td) != nil {
		t.Fatal("fixture")
	}
	td.Tree = append(td.Tree, td.Tree[0])
	m[tree], _ = json.Marshal(td)
	c = mockEvidence(t, fixtureTransport(t, m))
	if s, err := publicationSnapshot(t, c); err == nil || s.Entries != nil {
		t.Fatal("duplicate tree path")
	}
}

func TestPublicationVerifiedUnsupportedBlob(t *testing.T) {
	m := fixtures(t)
	replaceBlobFixture(t, m, "README.md", "# Overview\x00")
	s, err := publicationSnapshot(t, mockEvidence(t, fixtureTransport(t, m)))
	if err != nil || len(s.Entries) != 1 {
		t.Fatal("verified unsupported source should not block other facts", err)
	}
	for _, source := range s.Entries[0].Sources {
		if source.Path == "README.md" {
			t.Fatal("unsupported source became evidence")
		}
	}
	// A genuine revision change stays detectable; never ignore the report diff.
	m = fixtures(t)
	ref := "/repos/sherzot/sample/git/ref/heads/main"
	hits := 0
	c := mockEvidence(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == ref {
			hits++
			if hits == 2 {
				return response(200, strings.ReplaceAll(string(m[ref]), strings.Repeat("a", 40), strings.Repeat("d", 40)), nil), nil
			}
		}
		return fixtureTransport(t, m)(req)
	})
	if s, err := publicationSnapshot(t, c); err == nil || s.Entries != nil {
		t.Fatal("pin drift")
	}
	// Preserve credential fail-closed in publication mode.
	m = fixtures(t)
	replaceBlobFixture(t, m, "README.md", "# Overview\n<!-- ghs_"+strings.Repeat("X", 36)+" -->")
	if s, err := publicationSnapshot(t, mockEvidence(t, fixtureTransport(t, m))); err != domain.ErrEvidence || s.Entries != nil {
		t.Fatal("credential-shaped source accepted")
	}
}

func TestAuthenticatedPublicationIndependentDigest(t *testing.T) {
	m := fixtures(t)
	token := "ghs_" + strings.Repeat("X", 36)
	anon, err := publicationSnapshot(t, mockEvidence(t, fixtureTransport(t, m)))
	if err != nil {
		t.Fatal(err)
	}
	expected := publicationDigest(t, anon)
	for _, quota := range []int{1000, 60, 10} {
		t.Run(strconv.Itoa(quota), func(t *testing.T) {
			c, err := NewPublicationReadEvidenceClient(profile(), token)
			if err != nil {
				t.Fatal(err)
			}
			c.budget.base = transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.Header.Get("Authorization") != "Bearer "+token {
					t.Fatal("missing read authentication")
				}
				resp, err := fixtureTransport(t, m)(req)
				resp.Header.Set("X-RateLimit-Remaining", strconv.Itoa(quota))
				return resp, err
			})
			s, err := publicationSnapshot(t, c)
			if quota == 10 {
				if err != ErrRateLimit || s.Entries != nil {
					t.Fatal("lower remote quota must block", err)
				}
				return
			}
			if err != nil || publicationDigest(t, s) != expected || c.budget.attempts > requestBudget {
				t.Fatal("authenticated candidate changed", err)
			}
			// An authenticated transport error may not cause anonymous retry.
			c.budget.base = transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.Header.Get("Authorization") != "Bearer "+token {
					t.Fatal("anonymous retry")
				}
				return response(401, token, nil), nil
			})
			if s, err := publicationSnapshot(t, c); err != ErrStatus || s.Entries != nil {
				t.Fatal("auth failure did not stop", err)
			}
		})
	}
}
