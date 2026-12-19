package domain

import (
	"errors"
	"net/url"
	"sort"
	"strings"
)

// Repository contains public metadata only; descriptions are untrusted text.
type Repository struct {
	ID            int64    `json:"id"`
	OwnerID       int64    `json:"owner_id"`
	Owner         string   `json:"owner"`
	Name          string   `json:"name"`
	FullName      string   `json:"full_name"`
	Description   string   `json:"description"`
	URL           string   `json:"url"`
	DefaultBranch string   `json:"default_branch"`
	Language      string   `json:"language"`
	Topics        []string `json:"topics"`
	Visibility    string   `json:"visibility"`
	Archived      bool     `json:"archived"`
	Fork          bool     `json:"fork"`
	Disabled      bool     `json:"disabled"`
}

var ErrInvalidRepository = errors.New("invalid repository metadata")

func validSegment(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

// Normalize returns canonical public metadata or rejects malformed input.
func (r Repository) Normalize() (Repository, error) {
	if r.ID <= 0 || r.OwnerID <= 0 || r.Visibility != "public" || !validSegment(r.Owner) || !validSegment(r.Name) ||
		!strings.EqualFold(r.FullName, r.Owner+"/"+r.Name) || strings.TrimSpace(r.DefaultBranch) == "" {
		return Repository{}, ErrInvalidRepository
	}
	u, err := url.Parse(r.URL)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || !strings.EqualFold(u.Path, "/"+r.FullName) {
		return Repository{}, ErrInvalidRepository
	}
	r.Owner = strings.ToLower(r.Owner)
	r.FullName = r.Owner + "/" + r.Name
	r.URL = "https://github.com/" + r.FullName
	topics := make(map[string]bool)
	for _, t := range r.Topics {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" {
			topics[t] = true
		}
	}
	r.Topics = make([]string, 0, len(topics))
	for t := range topics {
		r.Topics = append(r.Topics, t)
	}
	sort.Strings(r.Topics)
	return r, nil
}
