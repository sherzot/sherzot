package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sherzot/sherzot/internal/config"
	"github.com/sherzot/sherzot/internal/domain"
)

// Stable identity of the repository issuing the workflow token.
const publicationProfileRepoID = 1483667098

const requestBudget = 55
const perRepoBudget = 13
const evidenceResponse = 256 * 1024
const treeResponse = 1024 * 1024

// Only an explicitly absent ref or a bounded optional response is an
// availability-independent reason to omit evidence in publication mode.
var errEvidenceAbsent = errors.New("evidence ref absent")
var errEvidenceTooLarge = errors.New("optional evidence exceeds limit")

type budgetTransport struct {
	base      http.RoundTripper
	client    *Client
	attempts  int
	remaining int
	reserve   int
	ids       map[int64]bool
	next      int
	last      int
	// The optional read credential is injected only after validating a
	// request against the fixed API and freshly verified public inventory.
	readToken   string
	publicRepos map[string]int64
	verified    map[string]bool
	strict      bool
}

func (b *budgetTransport) capacity() int { return min(requestBudget-b.attempts, b.remaining) }

// listPage validates every advertised relation before P1 sees the page.
func (b *budgetTransport) listPage(u *url.URL, h http.Header, rows int) error {
	current, _ := strconv.Atoi(u.Query().Get("page"))
	if current != b.next || current > b.client.profile.MaxPages || current > 1 && rows == 0 {
		return ErrPagination
	}
	links := map[string]int{}
	header := strings.Join(h.Values("Link"), ",")
	if strings.TrimSpace(header) != "" {
		for _, part := range strings.Split(header, ",") {
			part = strings.TrimSpace(part)
			i := strings.Index(part, ">")
			if !strings.HasPrefix(part, "<") || i < 2 {
				return ErrPagination
			}
			params := strings.TrimSpace(part[i+1:])
			if !strings.HasPrefix(params, ";") {
				return ErrPagination
			}
			rel := strings.TrimSpace(strings.TrimPrefix(params, ";"))
			if rel != `rel="next"` && rel != `rel="prev"` && rel != `rel="first"` && rel != `rel="last"` {
				return ErrPagination
			}
			if _, ok := links[rel]; ok {
				return ErrPagination
			}
			target, err := url.Parse(part[1:i])
			if err != nil || b.client.validatePage(target) != nil {
				return ErrPagination
			}
			page, _ := strconv.Atoi(target.Query().Get("page"))
			links[rel] = page
		}
	}
	next := links[`rel="next"`]
	if prev := links[`rel="prev"`]; prev != 0 && prev != current-1 {
		return ErrPagination
	}
	if first := links[`rel="first"`]; first != 0 && first != 1 {
		return ErrPagination
	}
	if last := links[`rel="last"`]; last != 0 {
		if last < current || last > b.client.profile.MaxPages || b.last != 0 && last != b.last {
			return ErrPagination
		}
		b.last = last
	}
	if next != 0 && (next != current+1 || next > b.client.profile.MaxPages || rows != b.client.profile.PageSize || b.last != 0 && next > b.last) {
		return ErrPagination
	}
	if b.last != 0 && current > b.last || b.last > current && next == 0 {
		return ErrPagination
	}
	b.next = next
	return nil
}
func (b *budgetTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, ErrRequest
	}
	u := req.URL
	list := b.client.validatePage(u) == nil
	for key := range req.Header {
		if strings.EqualFold(key, "Authorization") || strings.EqualFold(key, "Cookie") || strings.EqualFold(key, "Proxy-Authorization") {
			return nil, ErrRequest
		}
	}
	if domain.CredentialShaped(u.Path) || req.Context().Err() != nil || req.Body != nil || req.Method != "GET" || u.Scheme != "https" || u.Host != host || u.User != nil || u.Opaque != "" || u.Fragment != "" || req.Host != "" && req.Host != host || !list && !evidenceURL(u, b.client.profile.Owner) {
		return nil, ErrRequest
	}
	if b.readToken != "" && !list {
		parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
		name := parts[2] // evidenceURL was validated above.
		// The Actions token can have private read access to its issuing repo.
		// Never fetch its repository content, even if config is misconfigured.
		if strings.EqualFold(name, b.client.profile.Owner) || b.publicRepos[name] == publicationProfileRepoID || b.publicRepos[name] <= 0 ||
			(len(parts) > 3 && !b.verified[name]) {
			return nil, ErrVisibility
		}
	}
	reserve := 0
	if !list {
		reserve = b.reserve
	}
	if requestBudget-b.attempts <= reserve {
		return nil, ErrLimit
	}
	if b.remaining <= reserve {
		if b.strict {
			return nil, ErrRateLimit
		}
		return nil, ErrLimit
	}
	b.attempts++
	b.remaining--
	if b.readToken != "" {
		req = req.Clone(req.Context())
		if req.Header == nil {
			req.Header = make(http.Header)
		}
		req.Header.Set("Authorization", "Bearer "+b.readToken)
	}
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
		if err := b.listPage(u, resp.Header, len(rows)); err != nil {
			return nil, err
		}
		for _, d := range rows {
			if b.readToken != "" {
				// This endpoint promises public repositories. An authenticated
				// response containing any private/uncertain row is unexpected.
				if public, err := d.public(); err != nil || !public {
					return nil, ErrVisibility
				}
			}
			if b.ids[d.ID] {
				return nil, ErrResponse
			}
			b.ids[d.ID] = true
		}
		// P1 reads Header.Get; give it the exact validated combined header.
		if links := resp.Header.Values("Link"); len(links) > 1 {
			resp.Header.Set("Link", strings.Join(links, ","))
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
	client      *Client
	budget      *budgetTransport
	publication bool
}

func NewEvidenceClient(p config.Profile) (*EvidenceClient, error) {
	return newEvidence(p, false)
}

// NewPublicationEvidenceClient preserves the anonymous source boundary but
// never treats external quota or a transient request failure as source data.
func NewPublicationEvidenceClient(p config.Profile) (*EvidenceClient, error) {
	return newEvidence(p, true)
}

// NewPublicationReadEvidenceClient accepts only an explicit Actions
// installation credential from the trusted workflow. Permissions are set by
// workflow YAML; this transport itself never supports write operations.
func NewPublicationReadEvidenceClient(p config.Profile, token string) (*EvidenceClient, error) {
	if len(token) < 24 || len(token) > 4096 || !strings.HasPrefix(token, "ghs_") {
		return nil, ErrConfiguration
	}
	for _, ch := range token {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' ||
			ch >= '0' && ch <= '9' || strings.ContainsRune("_.-", ch)) {
			return nil, ErrConfiguration
		}
	}
	e, err := NewPublicationEvidenceClient(p)
	if err != nil {
		return nil, err
	}
	e.budget.readToken = token
	return e, nil
}

func newEvidence(p config.Profile, publication bool) (*EvidenceClient, error) {
	c, err := New(p, "")
	if err != nil {
		return nil, err
	}
	// Explicit transport with no proxy, cookie jar, redirect, or credentials.
	t := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 64 * 1024}
	e := newEvidenceClient(c, t)
	if publication {
		e.enablePublication()
	}
	return e, nil
}

// A successful strict discovery uses exactly one request per page. A failed
// page cannot consume extra retry slots and alter later evidence selection.
func (e *EvidenceClient) enablePublication() {
	e.publication = true
	e.budget.strict = true
	e.client.profile.MaxAttempts = 1
}
func newEvidenceClient(c *Client, t http.RoundTripper) *EvidenceClient {
	b := &budgetTransport{base: t, client: c, remaining: requestBudget, ids: map[int64]bool{}}
	c.http.Transport = b
	return &EvidenceClient{client: c, budget: b}
}
func (e *EvidenceClient) ListPublicRepositories(ctx context.Context) ([]domain.Repository, error) {
	e.budget.ids = map[int64]bool{}
	e.budget.publicRepos = nil
	e.budget.verified = nil
	e.budget.next = 1
	e.budget.last = 0
	rs, err := e.client.ListPublicRepositories(ctx)
	if err != nil {
		return nil, err
	}
	if e.budget.next != 0 {
		return nil, ErrPagination
	}
	publicRepos := map[string]int64{}
	publicNames := map[string]bool{}
	for _, r := range rs {
		if !domain.CredentialSafeRepository(r) {
			return nil, domain.ErrEvidence
		}
		if e.budget.readToken != "" {
			name := strings.ToLower(r.Name)
			if publicNames[name] {
				return nil, ErrVisibility
			}
			publicNames[name] = true
			publicRepos[r.Name] = r.ID
		}
	}
	if e.budget.readToken != "" {
		e.budget.publicRepos = publicRepos
		e.budget.verified = map[string]bool{}
	}
	return rs, nil
}
func (e *EvidenceClient) ReserveFinalDiscovery() { e.budget.reserve = 3 * e.budget.attempts }
func (e *EvidenceClient) CanCollect() bool {
	if e.publication {
		// Selection depends only on the deterministic local request ceiling.
		// The actual transport still enforces the lower remote rate quota.
		return requestBudget-e.budget.attempts-e.budget.reserve >= perRepoBudget
	}
	return e.budget.capacity()-e.budget.reserve >= perRepoBudget
}
func (e *EvidenceClient) getEvidence(ctx context.Context, name, suffix string, limit int, out any) (http.Header, error) {
	if !segment(name) || domain.CredentialShaped(name) || domain.CredentialShaped(suffix) {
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
		if e.publication {
			for _, safe := range []error{ErrLimit, ErrRateLimit, ErrVisibility, ErrResponse, ErrPagination} {
				if errors.Is(err, safe) {
					return nil, safe
				}
			}
		}
		return nil, ErrRequest
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		if e.publication && (resp.StatusCode == http.StatusTooManyRequests ||
			resp.StatusCode == http.StatusForbidden && (resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "")) {
			return nil, ErrRateLimit
		}
		if e.publication && (strings.HasPrefix(suffix, "/git/ref/heads/") &&
			(resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusConflict) ||
			strings.HasPrefix(suffix, "/git/ref/tags/") && resp.StatusCode == http.StatusNotFound) {
			return nil, errEvidenceAbsent
		}
		return nil, ErrStatus
	}
	limit = min(limit, int(e.client.profile.MaxResponseBytes))
	b, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	if err != nil {
		return nil, ErrResponse
	}
	if len(b) > limit {
		if e.publication {
			return nil, errEvidenceTooLarge
		}
		return nil, ErrResponse
	}
	if !utf8.Valid(b) {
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
