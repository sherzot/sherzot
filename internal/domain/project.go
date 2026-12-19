package domain

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxDescription  = 4096
	MaxDisplay      = 240
	MaxRepositories = 10000
	MaxFeatured     = 20
)

var ErrProject = errors.New("invalid project metadata")

type Concept struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
}

// UnmarshalJSON enforces exact concept fields. The enclosing config decoder
// also rejects duplicate object keys before typed decoding.
func (c *Concept) UnmarshalJSON(b []byte) error {
	var fields map[string]json.RawMessage
	if json.Unmarshal(b, &fields) != nil || len(fields) != 4 {
		return ErrProject
	}
	for _, k := range []string{"key", "title", "description", "kind"} {
		if v, ok := fields[k]; !ok || string(v) == "null" {
			return ErrProject
		}
	}
	type plain Concept
	var p plain
	if json.Unmarshal(b, &p) != nil {
		return ErrProject
	}
	*c = Concept(p)
	return c.Validate()
}

// Text normalizes untrusted metadata, strips whitespace layout, and rejects
// malformed UTF-8, controls, bidi/format controls, and marker smuggling.
func Text(s string, max int) (string, error) {
	if !utf8.ValidString(s) || len(s) > max || strings.Contains(strings.ToUpper(s), "PROFILE_SYNC:PROJECTS:") {
		return "", ErrProject
	}
	for _, r := range s {
		if unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Cc, r) && !unicode.IsSpace(r) ||
			r == 0xfffd || r == 0xfffe || r == 0xffff {
			return "", ErrProject
		}
	}
	return strings.Join(strings.Fields(s), " "), nil
}

func Display(s string) string {
	r := []rune(s)
	if len(r) > MaxDisplay {
		return string(r[:MaxDisplay-1]) + "…"
	}
	return s
}

func (c Concept) Validate() error {
	if !validSegment(c.Key) || len(c.Key) > 80 || strings.ToLower(c.Key) != c.Key ||
		(c.Kind != "owner_managed" && c.Kind != "architecture_concept") {
		return ErrProject
	}
	if t, err := Text(c.Title, 160); err != nil || t == "" || t != c.Title {
		return ErrProject
	}
	if t, err := Text(c.Description, MaxDescription); err != nil || t == "" || t != c.Description {
		return ErrProject
	}
	return nil
}

func ValidateConcepts(cs []Concept) error {
	if cs == nil || len(cs) > MaxFeatured {
		return ErrProject
	}
	seen := map[string]bool{}
	for _, c := range cs {
		if c.Validate() != nil || seen[c.Key] {
			return ErrProject
		}
		seen[c.Key] = true
	}
	return nil
}

type Summary struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}
type EvidenceRef struct {
	RepositoryID int64  `json:"repository_id"`
	Kind         string `json:"kind"`
	Field        string `json:"field"`
}
type Project struct {
	RepositoryID   int64         `json:"repository_id"`
	FullName       string        `json:"full_name"`
	URL            string        `json:"url"`
	Category       Category      `json:"category"`
	Visibility     string        `json:"visibility"`
	DefaultBranch  string        `json:"default_branch"`
	Language       string        `json:"language"`
	Topics         []string      `json:"topics"`
	SourceRevision *string       `json:"source_revision"`
	Summary        Summary       `json:"summary"`
	EvidenceRefs   []EvidenceRef `json:"evidence_refs"`
	Fingerprint    string        `json:"fingerprint"`
}

func ProjectFromRepository(r Repository, c Category) (Project, error) {
	r, err := r.Normalize()
	if err != nil || len(r.FullName) > 160 || len(r.Topics) > 100 {
		return Project{}, ErrProject
	}
	desc, err := Text(r.Description, MaxDescription)
	if err != nil {
		return Project{}, err
	}
	lang, err := Text(r.Language, 160)
	if err != nil {
		return Project{}, err
	}
	branch, err := Text(r.DefaultBranch, 512)
	if err != nil || branch == "" || branch != r.DefaultBranch {
		return Project{}, ErrProject
	}
	topics := make([]string, 0, len(r.Topics))
	for _, t := range r.Topics {
		v, err := Text(t, 160)
		if err != nil || v != t {
			return Project{}, ErrProject
		}
		topics = append(topics, v)
	}
	return Project{RepositoryID: r.ID, FullName: r.FullName, URL: r.URL, Category: c, Visibility: r.Visibility,
		DefaultBranch: branch, Language: lang, Topics: topics, Summary: Summary{Kind: "repository_metadata", Text: desc},
		EvidenceRefs: []EvidenceRef{{RepositoryID: r.ID, Kind: "repository_metadata", Field: "description"}}}, nil
}
