package github

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestReleasePin(t *testing.T) {
	ctx := context.Background()
	prefix := "/repos/sherzot/sample"
	rev := strings.Repeat("a", 40)
	tree := strings.Repeat("b", 40)
	for _, tc := range []struct {
		body string
		ok   bool
	}{{"[]", false}, {"[{\"id\":1,\"draft\":true,\"prerelease\":false,\"published_at\":\"x\",\"tag_name\":\"v1.0\"}]", false}, {"[{\"id\":1,\"draft\":false,\"prerelease\":true,\"published_at\":\"2026-01-01T00:00:00Z\",\"tag_name\":\"v1.0\"}]", true}, {"[{\"id\":1,\"draft\":false,\"prerelease\":false,\"published_at\":null,\"tag_name\":\"v1.0\"}]", false}, {"[{\"id\":1,\"draft\":false,\"prerelease\":false,\"published_at\":\"x\",\"tag_name\":\"../bad\"}]", false}} {
		m := fixtures(t)
		m[prefix+"/releases"] = json.RawMessage(tc.body)
		c := mockEvidence(t, fixtureTransport(t, m))
		r := repoFixture(t, c)
		s, _, ok := c.release(ctx, r, rev, tree)
		if ok != tc.ok || ok && !s.Release.Prerelease {
			t.Fatal(tc)
		}
	}
	for _, depth := range []int{1, 2, 3} {
		m := fixtures(t)
		tag1 := strings.Repeat("c", 40)
		tag2 := strings.Repeat("d", 40)
		tag3 := strings.Repeat("e", 40)
		m[prefix+"/git/ref/tags/v1.0"] = json.RawMessage("{\"ref\":\"refs/tags/v1.0\",\"object\":{\"type\":\"tag\",\"sha\":\"" + tag1 + "\"}}")
		hashes := []string{tag1, tag2, tag3}
		for i := 0; i < depth; i++ {
			typ, sha := "commit", rev
			if i < depth-1 {
				typ, sha = "tag", hashes[i+1]
			}
			m[prefix+"/git/tags/"+hashes[i]] = json.RawMessage("{\"sha\":\"" + hashes[i] + "\",\"object\":{\"type\":\"" + typ + "\",\"sha\":\"" + sha + "\"}}")
		}
		c := mockEvidence(t, fixtureTransport(t, m))
		r := repoFixture(t, c)
		_, _, ok := c.release(ctx, r, rev, tree)
		if ok != (depth <= 2) {
			t.Fatal(depth)
		}
	}
}

func TestReleaseMovedAndMalformed(t *testing.T) {
	ctx := context.Background()
	prefix := "/repos/sherzot/sample"
	rev := strings.Repeat("a", 40)
	tree := strings.Repeat("b", 40)
	m := fixtures(t)
	m[prefix+"/git/ref/tags/v1.0"] = json.RawMessage("{\"ref\":\"refs/tags/v1.0\",\"object\":{\"type\":\"commit\",\"sha\":\"" + strings.Repeat("d", 40) + "\"}}")
	c := mockEvidence(t, fixtureTransport(t, m))
	r := repoFixture(t, c)
	if _, _, ok := c.release(ctx, r, rev, tree); ok {
		t.Fatal("moved tag")
	}
}
