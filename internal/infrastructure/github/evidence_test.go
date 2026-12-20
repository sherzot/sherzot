package github

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/sherzot/sherzot/internal/domain"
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
		if _, ok := c.blob(ctx, "sample", item); ok {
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
