package github

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func nextLink(c *Client, n int) string { return "<" + c.pageURL(n).String() + `>; rel="next"` }
func TestPaginationSafety(t *testing.T) {
	c := testClient(t, profile(), func(*http.Request) (*http.Response, error) { t.Fatal("unexpected call"); return nil, nil })
	good := c.pageURL(2).String()
	for _, raw := range []string{
		strings.Replace(good, "https:", "http:", 1), strings.Replace(good, host, "evil.example", 1),
		strings.Replace(good, host, "user@"+host, 1), strings.Replace(good, host, host+":443", 1),
		strings.Replace(good, "/users/", "/orgs/", 1), good + "#fragment", good + "&extra=1", good + "&page=2",
		strings.Replace(good, "page=2", "page=0", 1), strings.Replace(good, "page=2", "page=02", 1),
		strings.Replace(good, "per_page=100", "per_page=99", 1), strings.Replace(good, "direction=asc", "direction=desc", 1),
	} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if c.validatePage(u) == nil {
			t.Fatalf("accepted %s", raw)
		}
		if _, err := c.nextPage("<"+raw+`>; rel="next"`, 1); err == nil {
			t.Fatalf("unsafe next %s", raw)
		}
	}
	for _, h := range []string{"bad", "<x>", "<x>; nope", nextLink(c, 1), nextLink(c, 3), nextLink(c, 2) + "," + nextLink(c, 2), "<%>; rel=\"next\""} {
		if _, err := c.nextPage(h, 1); err == nil {
			t.Fatalf("accepted %s", h)
		}
	}
	got, err := c.nextPage(nextLink(c, 2)+", <"+c.pageURL(7).String()+`>; rel="last"`, 1)
	if err != nil || got.String() != good {
		t.Fatal(got, err)
	}
	if got, err = c.nextPage("", 1); got != nil || err != nil {
		t.Fatal("empty next")
	}
}
