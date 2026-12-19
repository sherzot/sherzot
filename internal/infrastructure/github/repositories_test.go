package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func fixture(t *testing.T, page int) string {
	t.Helper()
	b, err := os.ReadFile(fmt.Sprintf("../../../testdata/github/repositories-page-%d.json", page))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
func row(id int, name string) string {
	return fmt.Sprintf(`{"id":%d,"owner":{"id":102805587,"login":"sherzot"},"name":%q,"full_name":%q,"html_url":%q,"default_branch":"main","visibility":"public","private":false}`, id, name, "sherzot/"+name, "https://github.com/sherzot/"+name)
}
func TestFixturePagination(t *testing.T) {
	// httptest loopback transport is injected only in tests; URL validation
	// still operates on the production API URL before dispatch.
	var calls atomic.Int32
	c, err := New(profile(), "")
	if err != nil {
		t.Fatal(err)
	}
	page1, page2 := fixture(t, 1), fixture(t, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.Header.Get("Authorization") != "" {
			t.Error("unsafe method or credential")
		}
		switch r.URL.Query().Get("page") {
		case "1":
			w.Header().Set("Link", nextLink(c, 2))
			fmt.Fprint(w, page1)
		case "2":
			fmt.Fprint(w, page2)
		default:
			t.Error("unexpected page")
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	c.http.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
		rewrite, err := http.NewRequestWithContext(req.Context(), req.Method, server.URL+req.URL.RequestURI(), nil)
		if err != nil {
			return nil, err
		}
		rewrite.Header = req.Header.Clone()
		return http.DefaultTransport.RoundTrip(rewrite)
	})
	rs, err := c.ListPublicRepositories(context.Background())
	if err != nil || calls.Load() != 2 || len(rs) != 4 {
		t.Fatalf("fixture got count=%d calls=%d err=%v", len(rs), calls.Load(), err)
	}
	b, _ := json.Marshal(rs)
	if strings.Contains(string(b), "PRIVATE_FIXTURE") || strings.Contains(string(b), "INTERNAL_FIXTURE") {
		t.Fatal("private leak")
	}
}
func Test205Repositories(t *testing.T) {
	var c *Client
	calls := 0
	c = testClient(t, profile(), func(r *http.Request) (*http.Response, error) {
		calls++
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		rows := []string{}
		for id := (page-1)*100 + 1; id <= page*100 && id <= 205; id++ {
			rows = append(rows, row(id, fmt.Sprintf("repo-%03d", id)))
		}
		h := http.Header{}
		if page < 3 {
			h.Set("Link", nextLink(c, page+1))
		}
		return response(200, "["+strings.Join(rows, ",")+"]", h), nil
	})
	rs, err := c.ListPublicRepositories(context.Background())
	if err != nil || len(rs) != 205 || calls != 3 || rs[204].ID != 205 {
		t.Fatalf("205: %d %d %v", len(rs), calls, err)
	}
}
func TestRepositorySafety(t *testing.T) {
	a := row(1, "nexora")
	private := strings.Replace(strings.Replace(a, `"public"`, `"private"`, 1), `"private":false`, `"private":true`, 1)
	internal := strings.Replace(private, `"visibility":"private"`, `"visibility":"internal"`, 1)
	transferred := strings.Replace(a, "102805587", "123", 1)
	for _, tc := range []struct {
		name, body string
		want       int
		fail       bool
	}{
		{"empty", "[]", 0, false}, {"single", "[" + a + "]", 1, false}, {"identical", "[" + a + "," + a + "]", 1, false},
		{"conflict", "[" + a + "," + row(1, "renamed") + "]", 0, true}, {"private", "[" + private + "," + internal + "]", 0, false},
		{"contradiction", "[" + a + "," + strings.Replace(row(2, "other"), `"private":false`, `"private":true`, 1) + "]", 0, true},
		{"missing visibility", "[" + a + "," + strings.Replace(row(2, "other"), `"visibility":"public",`, "", 1) + "]", 0, true},
		{"missing private", "[" + strings.Replace(a, `,"private":false`, "", 1) + "]", 0, true},
		{"unknown visibility", "[" + strings.Replace(a, `"public"`, `"unknown"`, 1) + "]", 0, true},
		{"invalid id", "[" + row(0, "zero") + "]", 0, true}, {"transfer", "[" + transferred + "]", 0, false},
		{"owner missing", "[" + strings.Replace(a, "102805587", "0", 1) + "]", 0, true},
		{"bad url", "[" + strings.Replace(a, "https://github.com", "http://github.com", 1) + "]", 0, true},
		{"public then private", "[" + a + "," + private + "]", 0, true}, {"private then public", "[" + private + "," + a + "]", 0, true},
		{"malformed", "[", 0, true}, {"null", "null", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testClient(t, profile(), func(*http.Request) (*http.Response, error) { return response(200, tc.body, nil), nil })
			got, err := c.ListPublicRepositories(context.Background())
			if (err != nil) != tc.fail || len(got) != tc.want || tc.fail && got != nil {
				t.Fatalf("got=%v err=%v", got, err)
			}
		})
	}
}
func TestPaginationFailureNoPartial(t *testing.T) {
	for _, kind := range []string{"foreign", "cycle", "page ceiling", "repository ceiling", "page size", "second error"} {
		t.Run(kind, func(t *testing.T) {
			p := profile()
			switch kind {
			case "page ceiling":
				p.MaxPages = 1
			case "repository ceiling":
				p.MaxRepositories = 1
			case "page size":
				p.PageSize = 1
			}
			calls := 0
			var c *Client
			c = testClient(t, p, func(*http.Request) (*http.Response, error) {
				calls++
				if calls == 2 {
					return response(404, "", nil), nil
				}
				h := http.Header{}
				body := "[" + row(1, "a") + "]"
				switch kind {
				case "foreign":
					h.Set("Link", strings.Replace(nextLink(c, 2), host, "evil.invalid", 1))
				case "cycle":
					h.Set("Link", nextLink(c, 1))
				case "page ceiling", "second error":
					h.Set("Link", nextLink(c, 2))
				case "repository ceiling", "page size":
					body = "[" + row(1, "a") + "," + row(2, "b") + "]"
				}
				return response(200, body, h), nil
			})
			got, err := c.ListPublicRepositories(context.Background())
			if got != nil || err == nil {
				t.Fatal("partial output")
			}
			want := 1
			if kind == "second error" {
				want = 2
			}
			if calls != want {
				t.Fatalf("requests=%d want=%d", calls, want)
			}
		})
	}
}

func TestAmbiguousJSONRejected(t *testing.T) {
	a := row(1, "nexora")
	for _, raw := range []string{
		"[" + strings.Replace(a, `"visibility":"public"`, `"visibility":"private","visibility":"public"`, 1) + "]",
		"[" + strings.Replace(a, `"private":false`, `"private":true,"Private":false`, 1) + "]",
		"[" + strings.Replace(a, `"visibility"`, `"Visibility"`, 1) + "]",
		"[" + strings.Replace(a, `"id":102805587`, `"id":1,"id":102805587`, 1) + "]",
		"[" + strings.Replace(a, `"private":false`, `"private":null`, 1) + "]",
		"[" + strings.Replace(a, "nexora", "\xff", 1) + "]",
		"[" + a + "] true", "[{", "[{\"id\":", "[1,", "[{}", "[" + strings.Repeat("[", 65) + strings.Repeat("]", 65) + "]",
	} {
		c := testClient(t, profile(), func(*http.Request) (*http.Response, error) { return response(200, raw, nil), nil })
		got, err := c.ListPublicRepositories(context.Background())
		if got != nil || err == nil {
			t.Fatalf("ambiguous JSON accepted: %.100s", raw)
		}
	}
}
