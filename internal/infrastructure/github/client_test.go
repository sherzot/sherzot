package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sherzot/sherzot/internal/config"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func profile() config.Profile {
	return config.Profile{SchemaVersion: 1, Owner: "sherzot", OwnerID: 102805587, APIVersion: config.APIVersion, PageSize: 100, MaxPages: 100, RequestTimeout: 15, DiscoveryTimeout: 120, MaxAttempts: 3, MaxResponseBytes: 8388608, MaxRepositories: 10000}
}
func response(status int, body string, h http.Header) *http.Response {
	if h == nil {
		h = make(http.Header)
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: h}
}
func testClient(t *testing.T, p config.Profile, f transportFunc) *Client {
	t.Helper()
	c, err := New(p, "TOP-SECRET")
	if err != nil {
		t.Fatal(err)
	}
	c.http.Transport = f
	c.wait = func(context.Context, time.Duration) error { return nil }
	return c
}

func TestHeadersAndNoWrites(t *testing.T) {
	calls := 0
	c := testClient(t, profile(), func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.Host != host || r.URL.Scheme != "https" || r.Body != nil || r.Header.Get("Authorization") != "Bearer TOP-SECRET" || r.Header.Get("X-GitHub-Api-Version") != config.APIVersion || r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("User-Agent") != "sherzot-profile-sync/1" {
			t.Fatalf("unexpected request")
		}
		return response(200, "[]", nil), nil
	})
	b, _, err := c.get(context.Background(), c.pageURL(1))
	if err != nil || string(b) != "[]" || calls != 1 {
		t.Fatal(err)
	}
	if _, _, err := c.get(context.Background(), nil); err == nil || calls != 1 {
		t.Fatal("invalid URL dispatched")
	}
	for _, token := range []string{"bad\n", " bad", "bad\x00"} {
		if _, err := New(profile(), token); err == nil {
			t.Fatal("accepted unsafe token")
		}
	}
	if _, err := New(config.Profile{}, ""); err == nil {
		t.Fatal("invalid config")
	}
}
func TestRetryAndRedirect(t *testing.T) {
	for _, tc := range []struct {
		status  int
		headers http.Header
		calls   int
		want    error
	}{
		{401, nil, 1, ErrStatus}, {404, nil, 1, ErrStatus}, {403, nil, 1, ErrStatus},
		{302, http.Header{"Location": {"https://evil.example/secret"}}, 1, ErrStatus},
		{429, http.Header{"Retry-After": {"1"}}, 3, ErrRateLimit},
		{403, http.Header{"X-Ratelimit-Remaining": {"0"}, "X-Ratelimit-Reset": {"9999999999"}}, 1, ErrRateLimit},
		{503, nil, 3, ErrStatus}, {429, http.Header{"Retry-After": {"999"}}, 1, ErrRateLimit},
		{429, http.Header{"Retry-After": {"nonsense"}}, 1, ErrRateLimit},
	} {
		t.Run(fmt.Sprint(tc.status, tc.calls), func(t *testing.T) {
			calls := 0
			c := testClient(t, profile(), func(*http.Request) (*http.Response, error) {
				calls++
				return response(tc.status, "TOP-SECRET", tc.headers), nil
			})
			_, _, err := c.get(context.Background(), c.pageURL(1))
			if !errors.Is(err, tc.want) || calls != tc.calls || strings.Contains(err.Error(), "TOP-SECRET") {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
	calls := 0
	c := testClient(t, profile(), func(*http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return response(503, "", nil), nil
		}
		return response(200, "[]", nil), nil
	})
	if _, _, err := c.get(context.Background(), c.pageURL(1)); err != nil || calls != 2 {
		t.Fatal("retry recovery")
	}
}
func TestCancellationAndRedaction(t *testing.T) {
	c := testClient(t, profile(), func(*http.Request) (*http.Response, error) { return nil, errors.New("TOP-SECRET") })
	_, _, err := c.get(context.Background(), c.pageURL(1))
	if !errors.Is(err, ErrRequest) || strings.Contains(err.Error(), "TOP-SECRET") {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err = c.get(ctx, c.pageURL(1)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	c = testClient(t, profile(), func(r *http.Request) (*http.Response, error) { cancel(); return nil, r.Context().Err() })
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	if _, _, err = c.get(ctx, c.pageURL(1)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	c = testClient(t, profile(), func(*http.Request) (*http.Response, error) { return response(503, "", nil), nil })
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	c.wait = func(ctx context.Context, d time.Duration) error { cancel(); return sleep(ctx, d) }
	if _, _, err = c.get(ctx, c.pageURL(1)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	if _, _, err = c.get(ctx, c.pageURL(1)); !errors.Is(err, ErrStatus) {
		t.Fatal(err)
	}
	if err := sleep(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
}

func TestRetryDelay(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	for _, tc := range []struct {
		h    http.Header
		want time.Duration
		ok   bool
	}{
		{nil, time.Second, true},
		{http.Header{"Retry-After": {"0"}}, 0, true},
		{http.Header{"Retry-After": {"-1"}}, 0, false},
		{http.Header{"Retry-After": {now.Add(3 * time.Second).Format(http.TimeFormat)}}, 3 * time.Second, true},
		{http.Header{"Retry-After": {now.Add(-time.Second).Format(http.TimeFormat)}}, 0, true},
		{http.Header{"X-Ratelimit-Remaining": {"0"}, "X-Ratelimit-Reset": {"1005"}}, 5 * time.Second, true},
		{http.Header{"X-Ratelimit-Remaining": {"0"}}, 0, false},
	} {
		got, ok := retryDelay(tc.h, now, 0)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("%v: %v %v", tc.h, got, ok)
		}
	}
}

type failReader struct{}

func (failReader) Read([]byte) (int, error) { return 0, errors.New("TOP-SECRET") }
func TestResponseLimit(t *testing.T) {
	p := profile()
	p.MaxResponseBytes = 2
	for _, resp := range []*http.Response{response(200, "123", nil), {StatusCode: 200, Body: io.NopCloser(failReader{}), Header: http.Header{}}} {
		c := testClient(t, p, func(*http.Request) (*http.Response, error) { return resp, nil })
		if _, _, err := c.get(context.Background(), c.pageURL(1)); !errors.Is(err, ErrResponse) {
			t.Fatal(err)
		}
	}
}
