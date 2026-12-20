package domain

import (
	"regexp"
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

// CredentialShaped is a deterministic P3-only heuristic, not a secret scanner.
// Callers enforce their existing input size limits before examining text.
var credentialPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(?:gh[pousr]_[a-z0-9]{20,}|github_pat_[a-z0-9_]{20,}|sk-[a-z0-9_-]{20,}|(?:akia|asia)[a-z0-9]{16})`),
	regexp.MustCompile(`(?i)-----BEGIN (?:[a-z0-9]+ )*PRIVATE KEY-----`),
	regexp.MustCompile(`(?i)bearer[[:space:]]+[a-z0-9_./+=-]{20,}`),
	regexp.MustCompile(`(?i)eyJ[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`),
	regexp.MustCompile(`(?i)(?:password|token|secret|api[ _-]?key)[[:space:]]*["']?[[:space:]]*[:=][[:space:]]*["']?[a-z0-9_./+@%=!#$^&*-]{12,}`),
}

func CredentialShaped(s string) bool {
	for _, pattern := range credentialPatterns {
		if pattern.MatchString(s) {
			return true
		}
	}
	return false
}

func credentialFree(values ...string) bool {
	for _, v := range values {
		if CredentialShaped(v) {
			return false
		}
	}
	return true
}

// Only bounded neutral plain text is retained; punctuation that could become
// markup, URLs, commands or credential-shaped fragments is rejected.
func SafeFactText(s string) bool {
	if CredentialShaped(s) || !utf8.ValidString(s) || s == "" || utf8.RuneCountInString(s) > 120 || strings.Join(strings.Fields(s), " ") != s {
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

type referenceIndex struct {
	facts   map[string]Fact
	sources map[string]PinnedSource
}

// indexReferences validates the entire bounded set, not just selected facts.
func indexReferences(fs []Fact, ss []PinnedSource) (referenceIndex, error) {
	idx := referenceIndex{map[string]Fact{}, map[string]PinnedSource{}}
	if len(fs) > MaxFacts || len(ss) > 4 || (len(fs) == 0) != (len(ss) == 0) {
		return referenceIndex{}, ErrEvidence
	}
	if len(ss) == 0 {
		return idx, nil
	}
	first := ss[0]
	p := Project{RepositoryID: first.RepositoryID}
	if p.RepositoryID <= 0 {
		return referenceIndex{}, ErrEvidence
	}
	paths := map[string]bool{}
	readmes, manifests, releases := 0, 0, 0
	for _, source := range ss {
		id := source.ID()
		if _, exists := idx.sources[id]; exists || paths[source.Path] || source.TreeSHA != first.TreeSHA || !source.Validate(p, first.Revision) || !credentialFree(source.Path) {
			return referenceIndex{}, ErrEvidence
		}
		paths[source.Path] = true
		idx.sources[id] = source
		if source.Release != nil {
			releases++
		} else if IsReadme(source.Path) {
			readmes++
		} else {
			manifests++
		}
	}
	if readmes > 1 || manifests > 2 || releases > 1 {
		return referenceIndex{}, ErrEvidence
	}
	used := map[string]bool{}
	for _, fact := range fs {
		source, ok := idx.sources[fact.SourceID]
		if _, exists := idx.facts[fact.ID]; exists || !ok || !credentialFree(fact.Selector) || !fact.Validate(source) {
			return referenceIndex{}, ErrEvidence
		}
		idx.facts[fact.ID] = fact
		used[fact.SourceID] = true
	}
	if len(used) != len(idx.sources) {
		return referenceIndex{}, ErrEvidence
	}
	return idx, nil
}

func ValidateReferences(fs []Fact, sources []PinnedSource) error {
	_, err := indexReferences(fs, sources)
	return err
}

func (idx referenceIndex) summary(ids []string) (string, error) {
	if ids == nil || len(ids) > 3 {
		return "", ErrEvidence
	}
	seen := map[string]bool{}
	var parts []string
	for _, id := range ids {
		f, ok := idx.facts[id]
		if !ok || seen[id] {
			return "", ErrEvidence
		}
		seen[id] = true
		parts = append(parts, Sentence(f, idx.sources[f.SourceID]))
	}
	summary := strings.Join(parts, "; ")
	if utf8.RuneCountInString(summary) > MaxDisplay || CredentialShaped(summary) {
		return "", ErrEvidence
	}
	return summary, nil
}

func SummaryFor(fs []Fact, sources []PinnedSource, ids []string) (string, error) {
	idx, err := indexReferences(fs, sources)
	if err != nil {
		return "", err
	}
	return idx.summary(ids)
}
func DeterministicIDs(fs []Fact, sources []PinnedSource) []string {
	idx, err := indexReferences(fs, sources)
	if err != nil {
		return []string{}
	}
	sorted := append([]Fact{}, fs...)
	SortFacts(sorted, sources)
	ids := []string{}
	for _, f := range sorted {
		if len(ids) == 3 {
			break
		}
		try := append(append([]string{}, ids...), f.ID)
		if _, err := idx.summary(try); err == nil {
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
