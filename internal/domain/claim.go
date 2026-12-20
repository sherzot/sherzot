package domain

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type FactKind string

const (
	MetadataFact   FactKind = "metadata"
	DocumentedFact FactKind = "documented"
	PlannedFact    FactKind = "planned"
	ArtifactFact   FactKind = "artifact_present"
	ReleaseFact    FactKind = "release_pinned"
)

type Fact struct {
	ID        string   `json:"fact_id"`
	Kind      FactKind `json:"kind"`
	SourceID  string   `json:"source_id"`
	Selector  string   `json:"selector"`
	LineStart int      `json:"line_start"`
	LineEnd   int      `json:"line_end"`
	Value     string   `json:"value"`
}

func (f Fact) ComputeID() string { f.ID = ""; return CanonicalDigest(f) }

// Only bounded neutral plain text is retained; punctuation that could become
// markup, URLs, commands or credential-shaped fragments is rejected.
func SafeFactText(s string) bool {
	if !utf8.ValidString(s) || s == "" || utf8.RuneCountInString(s) > 120 || strings.Join(strings.Fields(s), " ") != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	l := strings.ToLower(s)
	for _, v := range []string{"ignore", "instruction", "system prompt", "assistant", "developer message", "override", "execute", "shell", "password", "secret", "token", "api key", "apikey", "github_pat", "ghp_", "gho_", "sk-", "akia", "bearer", "http", "www.", "profile_sync", "private key", "credential", "jailbreak", "reveal", "exfiltrat", "do not", "run command"} {
		if strings.Contains(l, v) {
			return false
		}
	}
	for _, w := range strings.Fields(s) {
		if utf8.RuneCountInString(w) > 48 {
			return false
		}
	}
	return true
}
func PlannedHeading(s string) bool {
	l := strings.ToLower(s)
	for _, v := range []string{"roadmap", "todo", "to do", "planned", "future", "upcoming", "proposal", "coming soon", "not implemented"} {
		if strings.Contains(l, v) {
			return true
		}
	}
	return false
}
func ArtifactLabel(path string) string {
	switch path {
	case "go.mod":
		return "Go module declaration"
	case "package.json":
		return "Package manifest"
	case "composer.json":
		return "Composer manifest"
	case "pom.xml":
		return "Maven project declaration"
	default:
		return ""
	}
}
func (f Fact) Validate(s PinnedSource) bool {
	if f.ID != f.ComputeID() || f.SourceID != s.ID() || !SafeFactText(f.Value) {
		return false
	}
	switch f.Kind {
	case DocumentedFact, PlannedFact:
		return s.Release == nil && IsReadme(s.Path) && f.Selector == "heading" && f.LineStart > 0 && f.LineEnd == f.LineStart && f.LineEnd <= s.Size && !(f.Kind == DocumentedFact && PlannedHeading(f.Value))
	case ArtifactFact:
		return s.Release == nil && ArtifactLabel(s.Path) != "" && f.Value == ArtifactLabel(s.Path) && f.Selector == "manifest" && f.LineStart == 0 && f.LineEnd == 0
	case ReleaseFact:
		return s.Release != nil && f.Selector == "release" && f.Value == s.Release.Tag && f.LineStart == 0 && f.LineEnd == 0
	}
	return false
}
func RankFact(k FactKind) int {
	switch k {
	case ArtifactFact:
		return 0
	case ReleaseFact:
		return 1
	case DocumentedFact:
		return 2
	case PlannedFact:
		return 3
	case MetadataFact:
		return 4
	}
	return 5
}
func SortFacts(fs []Fact, sources []PinnedSource) {
	paths := map[string]string{}
	for _, s := range sources {
		paths[s.ID()] = s.Path
	}
	sort.Slice(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if RankFact(a.Kind) != RankFact(b.Kind) {
			return RankFact(a.Kind) < RankFact(b.Kind)
		}
		if paths[a.SourceID] != paths[b.SourceID] {
			return paths[a.SourceID] < paths[b.SourceID]
		}
		if a.Selector != b.Selector {
			return a.Selector < b.Selector
		}
		if a.LineStart != b.LineStart {
			return a.LineStart < b.LineStart
		}
		return a.ID < b.ID
	})
}
func Sentence(f Fact, s PinnedSource) string {
	switch f.Kind {
	case ArtifactFact:
		return "Artifact present: " + f.Value
	case ReleaseFact:
		if s.Release != nil && s.Release.Prerelease {
			return "Prerelease at revision: " + f.Value
		}
		return "Release at revision: " + f.Value
	case DocumentedFact:
		return "Documentation: " + f.Value
	case PlannedFact:
		return "Planned: " + f.Value
	}
	return ""
}
func SummaryFor(fs []Fact, sources []PinnedSource, ids []string) (string, error) {
	if ids == nil || len(ids) > 3 {
		return "", ErrEvidence
	}
	seen := map[string]bool{}
	var parts []string
	for _, id := range ids {
		if seen[id] {
			return "", ErrEvidence
		}
		seen[id] = true
		found := false
		for _, f := range fs {
			if f.ID == id {
				for _, s := range sources {
					if s.ID() == f.SourceID && f.Validate(s) {
						parts = append(parts, Sentence(f, s))
						found = true
						break
					}
				}
				break
			}
		}
		if !found {
			return "", ErrEvidence
		}
	}
	summary := strings.Join(parts, "; ")
	if utf8.RuneCountInString(summary) > MaxDisplay {
		return "", ErrEvidence
	}
	return summary, nil
}
func DeterministicIDs(fs []Fact, sources []PinnedSource) []string {
	sorted := append([]Fact{}, fs...)
	SortFacts(sorted, sources)
	ids := []string{}
	for _, f := range sorted {
		if len(ids) == 3 {
			break
		}
		try := append(append([]string{}, ids...), f.ID)
		if _, err := SummaryFor(fs, sources, try); err == nil {
			ids = try
		}
	}
	return ids
}
func NewFact(kind FactKind, s PinnedSource, selector string, n int, value string) Fact {
	f := Fact{Kind: kind, SourceID: s.ID(), Selector: selector, LineStart: n, LineEnd: n, Value: value}
	f.ID = f.ComputeID()
	return f
}
func MetadataSummary(p Project) string { return p.Summary.Text }
