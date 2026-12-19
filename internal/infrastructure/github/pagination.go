package github

import (
	"net/url"
	"strconv"
	"strings"
)

func (c *Client) pageURL(page int) *url.URL {
	q := url.Values{"type": {"owner"}, "sort": {"full_name"}, "direction": {"asc"}, "per_page": {strconv.Itoa(c.profile.PageSize)}, "page": {strconv.Itoa(page)}}
	return &url.URL{Scheme: "https", Host: host, Path: "/users/" + c.profile.Owner + "/repos", RawQuery: q.Encode()}
}

// validatePage restricts every request, including server-supplied pagination links.
func (c *Client) validatePage(u *url.URL) error {
	if u == nil || u.Scheme != "https" || u.Host != host || u.User != nil || u.Opaque != "" ||
		u.Fragment != "" || u.RawFragment != "" || u.RawPath != "" || u.ForceQuery ||
		u.Path != "/users/"+c.profile.Owner+"/repos" {
		return ErrPagination
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q) != 5 {
		return ErrPagination
	}
	for _, v := range q {
		if len(v) != 1 {
			return ErrPagination
		}
	}
	if q.Get("type") != "owner" || q.Get("sort") != "full_name" || q.Get("direction") != "asc" || q.Get("per_page") != strconv.Itoa(c.profile.PageSize) {
		return ErrPagination
	}
	page, err := strconv.Atoi(q.Get("page"))
	if err != nil || page < 1 || strconv.Itoa(page) != q.Get("page") {
		return ErrPagination
	}
	return nil
}

// nextPage accepts only an unambiguous next link with the exact next page number.
func (c *Client) nextPage(header string, current int) (*url.URL, error) {
	if strings.TrimSpace(header) == "" {
		return nil, nil
	}
	var next *url.URL
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		i := strings.Index(part, ">")
		if !strings.HasPrefix(part, "<") || i < 2 {
			return nil, ErrPagination
		}
		params := strings.TrimSpace(part[i+1:])
		if !strings.HasPrefix(params, ";") {
			return nil, ErrPagination
		}
		rel := strings.TrimSpace(strings.TrimPrefix(params, ";"))
		if rel != `rel="next"` && rel != `rel="prev"` && rel != `rel="first"` && rel != `rel="last"` {
			return nil, ErrPagination
		}
		if rel != `rel="next"` {
			continue
		}
		if next != nil {
			return nil, ErrPagination
		}
		u, err := url.Parse(part[1:i])
		if err != nil || c.validatePage(u) != nil || u.Query().Get("page") != strconv.Itoa(current+1) {
			return nil, ErrPagination
		}
		next = u
	}
	return next, nil
}
