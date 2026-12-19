package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"strings"
)

const (
	SchemaVersion          = 1
	GeneratorVersion       = "0.2.0"
	EvidenceMode           = "repository_metadata_preview"
	Owner                  = "sherzot"
	OwnerID          int64 = 102805587
)

var ErrSnapshot = errors.New("invalid preview snapshot")

type Snapshot struct {
	SchemaVersion    int       `json:"schema_version"`
	GeneratorVersion string    `json:"generator_version"`
	Owner            string    `json:"owner"`
	OwnerID          int64     `json:"owner_id"`
	EvidenceMode     string    `json:"evidence_mode"`
	Projects         []Project `json:"projects"`
	Concepts         []Concept `json:"concepts"`
}

func rank(c Category) int {
	for i, v := range Categories() {
		if c == v {
			return i
		}
	}
	return -1
}
func less(a, b Project) bool {
	if rank(a.Category) != rank(b.Category) {
		return rank(a.Category) < rank(b.Category)
	}
	x, y := strings.ToLower(a.FullName), strings.ToLower(b.FullName)
	if x == y {
		return a.RepositoryID < b.RepositoryID
	}
	return x < y
}

// Fingerprint covers the canonical metadata projection and generator/schema
// contract, not an invented source revision or a volatile execution timestamp.
func Fingerprint(p Project) string {
	p.Fingerprint = ""
	b, _ := json.Marshal(struct {
		Schema    int
		Generator string
		OwnerID   int64
		Project   Project
	}{SchemaVersion, GeneratorVersion, OwnerID, p})
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func NewSnapshot(ps []Project, cs []Concept) (Snapshot, error) {
	s := Snapshot{SchemaVersion: SchemaVersion, GeneratorVersion: GeneratorVersion, Owner: Owner, OwnerID: OwnerID, EvidenceMode: EvidenceMode,
		Projects: append([]Project{}, ps...), Concepts: append([]Concept{}, cs...)}
	for i := range s.Projects {
		s.Projects[i].Fingerprint = Fingerprint(s.Projects[i])
	}
	sort.Slice(s.Projects, func(i, j int) bool { return less(s.Projects[i], s.Projects[j]) })
	sort.Slice(s.Concepts, func(i, j int) bool { return s.Concepts[i].Key < s.Concepts[j].Key })
	if err := s.Validate(); err != nil {
		return Snapshot{}, err
	}
	return s, nil
}

func (s Snapshot) Validate() error {
	if s.SchemaVersion != SchemaVersion || s.GeneratorVersion != GeneratorVersion || s.Owner != Owner || s.OwnerID != OwnerID || s.EvidenceMode != EvidenceMode ||
		s.Projects == nil || len(s.Projects) > MaxRepositories || ValidateConcepts(s.Concepts) != nil {
		return ErrSnapshot
	}
	for i, c := range s.Concepts {
		if i > 0 && s.Concepts[i-1].Key >= c.Key {
			return ErrSnapshot
		}
	}
	seen := map[int64]bool{}
	names := map[string]bool{}
	featured := 0
	for i, p := range s.Projects {
		parts := strings.Split(p.FullName, "/")
		if len(parts) != 2 || parts[0] != Owner || seen[p.RepositoryID] || names[strings.ToLower(p.FullName)] || rank(p.Category) < 0 ||
			p.SourceRevision != nil || p.Fingerprint != Fingerprint(p) || p.Topics == nil || i > 0 && !less(s.Projects[i-1], p) {
			return ErrSnapshot
		}
		seen[p.RepositoryID] = true
		names[strings.ToLower(p.FullName)] = true
		r := Repository{ID: p.RepositoryID, OwnerID: OwnerID, Owner: parts[0], Name: parts[1], FullName: p.FullName, URL: p.URL,
			Visibility: p.Visibility, DefaultBranch: p.DefaultBranch, Language: p.Language, Topics: p.Topics, Description: p.Summary.Text}
		canonical, err := ProjectFromRepository(r, p.Category)
		if err != nil {
			return ErrSnapshot
		}
		canonical.Fingerprint = p.Fingerprint
		if !reflect.DeepEqual(p, canonical) {
			return ErrSnapshot
		}
		if p.Category == Featured {
			featured++
			if featured > MaxFeatured {
				return ErrSnapshot
			}
		}
	}
	return nil
}
