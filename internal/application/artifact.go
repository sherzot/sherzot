package application

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
)

const (
	ReadmePath   = "README.md"
	SVGPath      = "assets/profile-sync/featured.svg"
	SnapshotPath = "data/profile-sync/snapshot.json"
	ManifestPath = "manifest.json"
	MaxReadme    = 512 * 1024
	MaxSVG       = 512 * 1024
	MaxSnapshot  = 16 * 1024 * 1024
	MaxManifest  = 16 * 1024
)

var ErrArtifact = errors.New("invalid candidate artifacts")

type Artifact struct {
	Path    string
	Content []byte
}
type Entry struct {
	Path   string `json:"path"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}
type Manifest struct {
	SchemaVersion int     `json:"schema_version"`
	PreviewOnly   bool    `json:"preview_only"`
	Files         []Entry `json:"files"`
}
type Candidate struct {
	Artifacts []Artifact
	Manifest  []byte
}

func ArtifactLimit(path string) int {
	switch path {
	case ReadmePath:
		return MaxReadme
	case SVGPath:
		return MaxSVG
	case SnapshotPath:
		return MaxSnapshot
	case ManifestPath:
		return MaxManifest
	}
	return 0
}
func NewCandidate(as []Artifact) (Candidate, error) {
	if len(as) != 3 {
		return Candidate{}, ErrArtifact
	}
	cp := append([]Artifact{}, as...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].Path < cp[j].Path })
	entries := make([]Entry, 0, 3)
	for i, a := range cp {
		if a.Path == ManifestPath || ArtifactLimit(a.Path) == 0 || len(a.Content) == 0 || len(a.Content) > ArtifactLimit(a.Path) ||
			i > 0 && cp[i-1].Path == a.Path {
			return Candidate{}, ErrArtifact
		}
		cp[i].Content = append([]byte(nil), a.Content...)
		h := sha256.Sum256(a.Content)
		entries = append(entries, Entry{a.Path, len(a.Content), hex.EncodeToString(h[:])})
	}
	b, err := json.Marshal(Manifest{1, true, entries})
	if err != nil {
		return Candidate{}, ErrArtifact
	}
	return Candidate{cp, append(b, '\n')}, nil
}
