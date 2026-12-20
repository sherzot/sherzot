package domain

import (
	"reflect"
	"sort"
)

type EnrichedEntry struct {
	RepositoryID    int64          `json:"repository_id"`
	SourceRevision  *string        `json:"source_revision"`
	EvidenceState   string         `json:"evidence_state"`
	ReasonCode      string         `json:"reason_code"`
	Sources         []PinnedSource `json:"sources"`
	Facts           []Fact         `json:"facts"`
	SelectedFactIDs []string       `json:"selected_fact_ids"`
	SummaryText     string         `json:"summary_text"`
	Fingerprint     string         `json:"fingerprint"`
	CacheKey        string         `json:"cache_key"`
}
type EnrichedSnapshot struct {
	SchemaVersion    int             `json:"schema_version"`
	GeneratorVersion string          `json:"generator_version"`
	EvidenceMode     string          `json:"evidence_mode"`
	Inventory        Snapshot        `json:"inventory"`
	Entries          []EnrichedEntry `json:"entries"`
}

func (e EnrichedEntry) key(p Project) string {
	return CanonicalDigest(struct {
		Schema                                                               int
		Generator, Extractor, Selection, Credential, Provider, Model, Prompt string
		OwnerID, RepoID                                                      int64
		Metadata                                                             string
		Revision                                                             *string
		Sources                                                              []PinnedSource
		Facts                                                                []Fact
		Reason                                                               string
	}{EvidenceSchema, EvidenceGenerator, "root-allowlist-v2", "rank-v2", "credential-fail-closed-v1", "deterministic", "none", "none", OwnerID, p.RepositoryID, p.Fingerprint, e.SourceRevision, e.Sources, e.Facts, e.ReasonCode})
}
func (e EnrichedEntry) fingerprint() string { e.Fingerprint = ""; return CanonicalDigest(e) }
func (e *EnrichedEntry) Seal(p Project)     { e.CacheKey = e.key(p); e.Fingerprint = e.fingerprint() }
func fallbackReason(s string) bool {
	switch s {
	case "ineligible", "budget", "no_safe_evidence", "revision_unavailable":
		return true
	}
	return false
}

// CredentialSafeRepository checks every public metadata string before P3
// constructs a request or projects metadata into the v2 inventory.
func CredentialSafeRepository(r Repository) bool {
	return credentialFree(r.Owner, r.Name, r.FullName, r.Description, r.URL, r.DefaultBranch, r.Language, r.Visibility) && credentialFree(r.Topics...)
}
func credentialSafeProject(p Project) bool {
	return credentialFree(p.FullName, p.URL, string(p.Category), p.Visibility, p.DefaultBranch, p.Language, p.Summary.Kind, p.Summary.Text) && credentialFree(p.Topics...)
}
func CredentialSafeInventory(s Snapshot) bool {
	for _, p := range s.Projects {
		if !credentialSafeProject(p) {
			return false
		}
	}
	for _, c := range s.Concepts {
		if !credentialFree(c.Key, c.Title, c.Description, c.Kind) {
			return false
		}
	}
	return true
}

func MetadataEntry(p Project, reason string) EnrichedEntry {
	e := EnrichedEntry{RepositoryID: p.RepositoryID, EvidenceState: "metadata_only", ReasonCode: reason, Sources: []PinnedSource{}, Facts: []Fact{}, SelectedFactIDs: []string{}, SummaryText: MetadataSummary(p)}
	e.Seal(p)
	return e
}
func PinnedEntry(p Project, revision string, ss []PinnedSource, fs []Fact) (EnrichedEntry, error) {
	if !credentialSafeProject(p) || ValidateReferences(fs, ss) != nil {
		return EnrichedEntry{}, ErrEvidence
	}
	if len(fs) == 0 {
		return MetadataEntry(p, "no_safe_evidence"), nil
	}
	e := EnrichedEntry{RepositoryID: p.RepositoryID, SourceRevision: &revision, EvidenceState: "pinned", ReasonCode: "verified", Sources: append([]PinnedSource{}, ss...), Facts: append([]Fact{}, fs...)}
	sort.Slice(e.Sources, func(i, j int) bool { return e.Sources[i].ID() < e.Sources[j].ID() })
	SortFacts(e.Facts, e.Sources)
	e.SelectedFactIDs = DeterministicIDs(e.Facts, e.Sources)
	var err error
	e.SummaryText, err = SummaryFor(e.Facts, e.Sources, e.SelectedFactIDs)
	if err != nil {
		return EnrichedEntry{}, err
	}
	e.Seal(p)
	if !e.Valid(p) {
		return EnrichedEntry{}, ErrEvidence
	}
	return e, nil
}
func Eligible(p Project) bool { return p.Category == Featured || p.Category == Standard }
func (e EnrichedEntry) Valid(p Project) bool {
	if !credentialSafeProject(p) || !credentialFree(e.SummaryText, e.EvidenceState, e.ReasonCode) || e.RepositoryID != p.RepositoryID || e.Sources == nil || e.Facts == nil || e.SelectedFactIDs == nil || e.CacheKey != e.key(p) || e.Fingerprint != e.fingerprint() {
		return false
	}
	if e.EvidenceState == "metadata_only" {
		return e.SourceRevision == nil && len(e.Sources) == 0 && len(e.Facts) == 0 && len(e.SelectedFactIDs) == 0 && e.SummaryText == MetadataSummary(p) && fallbackReason(e.ReasonCode) && (Eligible(p) == (e.ReasonCode != "ineligible"))
	}
	if e.EvidenceState != "pinned" || !Eligible(p) || e.ReasonCode != "verified" || e.SourceRevision == nil || len(e.Sources) == 0 || len(e.Sources) > 4 || len(e.Facts) == 0 || len(e.Facts) > MaxFacts || len(e.SelectedFactIDs) == 0 {
		return false
	}
	sources := map[string]PinnedSource{}
	paths := map[string]bool{}
	readmes, manifests, releases := 0, 0, 0
	tree := e.Sources[0].TreeSHA
	for i, s := range e.Sources {
		id := s.ID()
		if !s.Validate(p, *e.SourceRevision) || s.TreeSHA != tree || i > 0 && e.Sources[i-1].ID() >= id || paths[s.Path] {
			return false
		}
		paths[s.Path] = true
		sources[id] = s
		if s.Release != nil {
			releases++
		} else if IsReadme(s.Path) {
			readmes++
		} else {
			manifests++
		}
	}
	if readmes > 1 || manifests > 2 || releases > 1 {
		return false
	}
	ids := map[string]bool{}
	used := map[string]bool{}
	sortcopy := append([]Fact{}, e.Facts...)
	SortFacts(sortcopy, e.Sources)
	if !reflect.DeepEqual(sortcopy, e.Facts) {
		return false
	}
	for _, f := range e.Facts {
		s, ok := sources[f.SourceID]
		if !ok || ids[f.ID] || !f.Validate(s) {
			return false
		}
		ids[f.ID] = true
		used[f.SourceID] = true
	}
	if len(used) != len(sources) || !reflect.DeepEqual(e.SelectedFactIDs, DeterministicIDs(e.Facts, e.Sources)) {
		return false
	}
	summary, err := SummaryFor(e.Facts, e.Sources, e.SelectedFactIDs)
	return err == nil && summary == e.SummaryText
}
func NewEnrichedSnapshot(s Snapshot, entries []EnrichedEntry) (EnrichedSnapshot, error) {
	e := EnrichedSnapshot{EvidenceSchema, EvidenceGenerator, PinnedEvidenceMode, s, append([]EnrichedEntry{}, entries...)}
	return e, e.Validate()
}
func (e EnrichedSnapshot) Validate() error {
	if e.SchemaVersion != EvidenceSchema || e.GeneratorVersion != EvidenceGenerator || e.EvidenceMode != PinnedEvidenceMode || e.Inventory.Validate() != nil || !CredentialSafeInventory(e.Inventory) || e.Entries == nil || len(e.Entries) != len(e.Inventory.Projects) {
		return ErrEvidence
	}
	count := 0
	for i, p := range e.Inventory.Projects {
		if !e.Entries[i].Valid(p) {
			return ErrEvidence
		}
		if e.Entries[i].SourceRevision != nil {
			count++
		}
	}
	if count > MaxEvidenceProjects {
		return ErrEvidence
	}
	return nil
}
