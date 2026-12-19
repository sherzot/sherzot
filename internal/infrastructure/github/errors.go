package github

import "errors"

var (
	ErrConfiguration = errors.New("invalid github configuration")
	ErrRequest       = errors.New("github request failed")
	ErrStatus        = errors.New("github response status rejected")
	ErrRateLimit     = errors.New("github rate limit")
	ErrResponse      = errors.New("invalid github response")
	ErrPagination    = errors.New("invalid github pagination")
	ErrLimit         = errors.New("github discovery limit exceeded")
	ErrVisibility    = errors.New("uncertain repository visibility")
)
