package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sherzot/sherzot/internal/config"
)

const host = "api.github.com"

type Client struct {
	profile config.Profile
	http    *http.Client
	token   string
	now     func() time.Time
	wait    func(context.Context, time.Duration) error
}

// New creates the read-only client. No caller-controlled base URL is accepted.
func New(p config.Profile, token string) (*Client, error) {
	if err := p.Validate(); err != nil {
		return nil, ErrConfiguration
	}
	if strings.ContainsAny(token, "\r\n\x00") || strings.TrimSpace(token) != token {
		return nil, ErrConfiguration
	}
	return &Client{profile: p, token: token, http: &http.Client{
		Timeout:       time.Duration(p.RequestTimeout) * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, now: time.Now, wait: sleep}, nil
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// retryDelay interprets Retry-After (seconds or HTTP date) and primary-limit reset.
// A delay exceeding the bounded 15-second backoff aborts rather than ignoring the server.
func retryDelay(h http.Header, now time.Time, attempt int) (time.Duration, bool) {
	delay := time.Duration(1<<attempt) * time.Second
	if raw := h.Get("Retry-After"); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
			if n < 0 || n > 15 {
				return 0, false
			}
			delay = time.Duration(n) * time.Second
		} else if t, err := http.ParseTime(raw); err == nil {
			delay = t.Sub(now)
		} else {
			return 0, false
		}
	} else if h.Get("X-RateLimit-Remaining") == "0" {
		n, err := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64)
		if err != nil {
			return 0, false
		}
		delay = time.Unix(n, 0).Sub(now)
	}
	if delay < 0 {
		delay = 0
	}
	return delay, delay <= 15*time.Second
}

func (c *Client) get(ctx context.Context, u *url.URL) ([]byte, http.Header, error) {
	if err := c.validatePage(u); err != nil {
		return nil, nil, err
	}
	for attempt := 0; attempt < c.profile.MaxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, nil, ErrRequest
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", c.profile.APIVersion)
		req.Header.Set("User-Agent", "sherzot-profile-sync/1")
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			// Preserve only known strict evidence transport sentinels.
			if b, ok := c.http.Transport.(*budgetTransport); ok && b.strict {
				for _, safe := range []error{ErrLimit, ErrRateLimit, ErrVisibility, ErrResponse, ErrPagination} {
					if errors.Is(err, safe) {
						return nil, nil, safe
					}
				}
			}
			// Do not retain raw transport errors, URLs, bodies or credential material.
			return nil, nil, ErrRequest
		}
		if resp.StatusCode == http.StatusOK {
			b, err := io.ReadAll(io.LimitReader(resp.Body, c.profile.MaxResponseBytes+1))
			resp.Body.Close()
			if err != nil || int64(len(b)) > c.profile.MaxResponseBytes {
				return nil, nil, ErrResponse
			}
			return b, resp.Header, nil
		}
		resp.Body.Close()
		rate := resp.StatusCode == 429 || (resp.StatusCode == 403 && (resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != ""))
		server := resp.StatusCode >= 500 && resp.StatusCode <= 599
		if !rate && !server {
			return nil, nil, ErrStatus
		}
		failure := ErrStatus
		if rate {
			failure = ErrRateLimit
		}
		if attempt+1 == c.profile.MaxAttempts {
			return nil, nil, failure
		}
		d, ok := retryDelay(resp.Header, c.now(), attempt)
		if !ok {
			return nil, nil, failure
		}
		if deadline, ok := ctx.Deadline(); ok && d >= time.Until(deadline) {
			return nil, nil, failure
		}
		if err := c.wait(ctx, d); err != nil {
			return nil, nil, err
		}
	}
	return nil, nil, ErrRequest
}
