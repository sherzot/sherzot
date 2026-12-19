package render

import (
	"bytes"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/sherzot/sherzot/internal/application"
)

const Start = "<!-- PROFILE_SYNC:PROJECTS:START -->\n"
const End = "<!-- PROFILE_SYNC:PROJECTS:END -->\n"

var ErrReadme = errors.New("invalid README markers")

// ReplaceRegion keeps the original bytes through START and from END onward.
// Accept only exact LF-delimited marker lines in the approved Featured section.
func ReplaceRegion(base, body []byte) ([]byte, error) {
	if len(base) > application.MaxReadme || !utf8.Valid(base) || !utf8.Valid(body) || len(body) == 0 || body[len(body)-1] != '\n' || bytes.HasPrefix(body, []byte("## ")) ||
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
	// Require anchors outside the managed region and prohibit other H2 sections
	// inside it, including an attempted marker pair spanning protected content.
	if bytes.Count(prefix, []byte("\n## Featured work\n")) != 1 ||
		bytes.LastIndex(prefix, []byte("\n## ")) != bytes.Index(prefix, []byte("\n## Featured work\n")) ||
		!bytes.HasSuffix(prefix, []byte("\n"+Start)) ||
		!bytes.HasPrefix(suffix, []byte(End+"\n## Technology\n")) ||
		bytes.HasPrefix(base[i+len(Start):j], []byte("## ")) || bytes.Contains(base[i+len(Start):j], []byte("\n## ")) ||
		bytes.Contains(body, []byte("\n## ")) {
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
