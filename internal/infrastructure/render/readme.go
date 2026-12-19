package render

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sherzot/sherzot/internal/application"
)

const Start = "<!-- PROFILE_SYNC:PROJECTS:START -->\n"
const End = "<!-- PROFILE_SYNC:PROJECTS:END -->\n"

// These are the SHA-256 digests of the approved P2 README bytes through
// START and from END onward, respectively. Pin the protected Markdown
// context, not the changing project inventory. An owner edit outside the
// managed region requires a new boundary review; do not silently re-anchor.
const (
	protectedPrefix = "c03e26a70aeb0628795877332b7c1ca7401c82b59953f956905e5c0c23bf621d"
	protectedSuffix = "f6055d89ff60cab3567409f20e75b23e060b8cc836559b832170539bb35d2f33"
)

var ErrReadme = errors.New("invalid README markers")

func matchesBoundary(b []byte, want string) bool {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]) == want
}

// safeRegion accepts the conservative Markdown subset used by the approved
// original and generated project sections; it is not a general Markdown
// parser. No fenced/indented code, blockquotes, raw HTML blocks, unfinished
// comments, or other headings may enclose a marker. The two complete static
// HTML lines are emitted by the approved template, never by metadata.
// A blank line before END prevents paragraph/list continuation at the boundary.
func safeRegion(region []byte) bool {
	if len(region) == 0 || bytes.Equal(region, []byte("\n")) {
		return true
	}
	if !bytes.HasSuffix(region, []byte("\n\n")) {
		return false
	}
	for _, line := range strings.Split(string(region), "\n") {
		switch line {
		case "", "<!-- Candidate preview: GitHub repository metadata only; not independently verified capability claims. -->",
			"<sub>Sophia is a knowledge retrieval architecture concept, not a deployed product.</sub>":
			continue
		}
		first, _ := utf8.DecodeRuneInString(line)
		if unicode.IsSpace(first) || strings.ContainsAny(line, "`~<>") ||
			strings.IndexFunc(line, unicode.IsControl) >= 0 ||
			strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "### ") ||
			strings.HasPrefix(line, "- #") || strings.HasPrefix(line, "+ #") || strings.HasPrefix(line, "* #") ||
			strings.Trim(line, "=- ") == "" {
			return false
		}
	}
	return true
}

// ReplaceRegion keeps the original bytes through START and from END onward.
// Accept only exact LF-delimited markers in the pinned Featured context and
// a safe managed body, including when the input is a previous candidate.
func ReplaceRegion(base, body []byte) ([]byte, error) {
	if len(base) > application.MaxReadme || len(body) > application.MaxReadme || !utf8.Valid(base) || !utf8.Valid(body) || len(body) == 0 ||
		strings.Count(strings.ToUpper(string(base)), "PROFILE_SYNC:PROJECTS:") != 2 ||
		strings.Contains(strings.ToUpper(string(body)), "PROFILE_SYNC:PROJECTS:") {
		return nil, ErrReadme
	}
	i, j := bytes.Index(base, []byte(Start)), bytes.Index(base, []byte(End))
	if i < 1 || j < i+len(Start) || base[i-1] != '\n' || base[j-1] != '\n' ||
		bytes.Count(base, []byte(Start)) != 1 || bytes.Count(base, []byte(End)) != 1 {
		return nil, ErrReadme
	}
	prefix, suffix := base[:i+len(Start)], base[j:]
	// Exact protected bytes establish the top-level Featured/Technology
	// boundary, not just a textual heading match inside an arbitrary block.
	if !matchesBoundary(prefix, protectedPrefix) || !matchesBoundary(suffix, protectedSuffix) ||
		!safeRegion(base[i+len(Start):j]) || !safeRegion(body) {
		return nil, ErrReadme
	}
	if len(prefix)+len(body)+len(suffix) > application.MaxReadme {
		return nil, ErrReadme
	}
	out := make([]byte, 0, len(prefix)+len(body)+len(suffix))
	out = append(out, prefix...)
	out = append(out, body...)
	out = append(out, suffix...)
	return out, nil
}
