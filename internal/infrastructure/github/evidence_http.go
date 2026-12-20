package github

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sherzot/sherzot/internal/config"
	"github.com/sherzot/sherzot/internal/domain"
)

const requestBudget = 55
const perRepoBudget = 13
const evidenceResponse = 256 * 1024
const treeResponse = 1024 * 1024

type budgetTransport struct {
	base      http.RoundTripper
	client    *Client
	attempts  int
	remaining int
	reserve   int
	ids       map[int64]bool
}

func (b *budgetTransport) capacity() int { return min(requestBudget-b.attempts, b.remaining) }
func (b *budgetTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, ErrRequest
	}
	u := req.URL
	list := b.client.validatePage(u) == nil
	if req.Context().Err() != nil || req.Body != nil || req.Method != "GET" || u.Scheme != "https" || u.Host != host || u.User != nil || u.Opaque != "" || u.Fragment != "" || req.Host != "" && req.Host != host || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || !list && !evidenceURL(u, b.client.profile.Owner) {
		return nil, ErrRequest
	}
	if b.capacity() <= 0 || !list && b.capacity() <= b.reserve {
		return nil, ErrLimit
	}
	b.attempts++
	b.remaining--
	resp, err := b.base.RoundTrip(req)
	if err != nil {
		return nil, ErrRequest
	}
	if v := resp.Header.Get("X-RateLimit-Remaining"); v != "" {
		n, e := strconv.Atoi(v)
		if e != nil || n < 0 {
			resp.Body.Close()
			return nil, ErrResponse
		}
		b.remaining = min(b.remaining, n)
	}
	if list && resp.StatusCode == 200 {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, b.client.profile.MaxResponseBytes+1))
		resp.Body.Close()
		if err != nil || int64(len(raw)) > b.client.profile.MaxResponseBytes {
			return nil, ErrResponse
		}
		rows, err := decodePage(raw)
		if err != nil {
			return nil, err
		}
		for _, d := range rows {
			if b.ids[d.ID] {
				return nil, ErrResponse
			}
			b.ids[d.ID] = true
		}
		resp.Body = io.NopCloser(bytes.NewReader(raw))
	}
	return resp, nil
}
func segment(s string) bool {
	if s == "" || s == "." || s == ".." || strings.Contains(s, "..") || len(s) > 160 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.", r)) {
			return false
		}
	}
	return true
}
func branchOK(s string) bool {
	if len(s) > 512 {
		return false
	}
	for _, p := range strings.Split(s, "/") {
		if !segment(p) || strings.HasPrefix(p, ".") || strings.HasSuffix(p, ".lock") || strings.HasSuffix(p, ".") {
			return false
		}
	}
	return true
}
func evidenceURL(u *url.URL, owner string) bool {
	if u.RawPath != "" || u.ForceQuery || u.RawFragment != "" {
		return false
	}
	p := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(p) < 3 || p[0] != "repos" || p[1] != owner || !segment(p[2]) {
		return false
	}
	if len(p) == 3 {
		return u.RawQuery == ""
	}
	if len(p) == 4 && p[3] == "releases" {
		return u.RawQuery == "per_page=10"
	}
	if u.RawQuery != "" || len(p) < 6 || p[3] != "git" {
		return false
	}
	switch p[4] {
	case "commits", "trees", "blobs", "tags":
		return len(p) == 6 && domain.IsSHA(p[5])
	case "ref":
		if len(p) < 7 {
			return false
		}
		if p[5] == "heads" {
			return branchOK(strings.Join(p[6:], "/"))
		}
		return p[5] == "tags" && len(p) == 7 && domain.ValidTag(p[6])
	}
	return false
}

type EvidenceClient struct {
	client *Client
	budget *budgetTransport
}

func NewEvidenceClient(p config.Profile) (*EvidenceClient, error) {
	c, err := New(p, "")
	if err != nil {
		return nil, err
	}
	// Explicit transport with no proxy, cookie jar, redirect, or credentials.
	t := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 64 * 1024}
	return newEvidenceClient(c, t), nil
}
func newEvidenceClient(c *Client, t http.RoundTripper) *EvidenceClient {
	b := &budgetTransport{base: t, client: c, remaining: requestBudget, ids: map[int64]bool{}}
	c.http.Transport = b
	return &EvidenceClient{c, b}
}
func (e *EvidenceClient) ListPublicRepositories(ctx context.Context) ([]domain.Repository, error) {
	e.budget.ids = map[int64]bool{}
	return e.client.ListPublicRepositories(ctx)
}
func (e *EvidenceClient) ReserveFinalDiscovery() { e.budget.reserve = 3 * e.budget.attempts }
func (e *EvidenceClient) CanCollect() bool {
	return e.budget.capacity()-e.budget.reserve >= perRepoBudget
}
func (e *EvidenceClient) getEvidence(ctx context.Context, name, suffix string, limit int, out any) (http.Header, error) {
	if !segment(name) {
		return nil, ErrRequest
	}
	base := "/repos/" + e.client.profile.Owner + "/" + name
	u, err := url.Parse("https://" + host + base + suffix)
	if err != nil || !evidenceURL(u, e.client.profile.Owner) {
		return nil, ErrRequest
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, ErrRequest
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", e.client.profile.APIVersion)
	req.Header.Set("User-Agent", "sherzot-profile-sync/3")
	resp, err := e.client.http.Do(req)
	if err != nil {
		return nil, ErrRequest
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, ErrStatus
	}
	limit = min(limit, int(e.client.profile.MaxResponseBytes))
	b, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if err != nil || len(b) > limit || !utf8.Valid(b) {
		return nil, ErrResponse
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if uniqueValue(d, 0) != nil {
		return nil, ErrResponse
	}
	if _, err = d.Token(); err != io.EOF {
		return nil, ErrResponse
	}
	if json.Unmarshal(b, out) != nil {
		return nil, ErrResponse
	}
	return resp.Header, nil
}
