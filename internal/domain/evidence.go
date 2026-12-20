package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

const (
	EvidenceSchema      = 2
	EvidenceGenerator   = "0.3.0"
	PinnedEvidenceMode  = "pinned_evidence_preview"
	MaxEvidenceBytes    = 4 * 1024 * 1024
	MaxFacts            = 12
	MaxEvidenceProjects = 20
	MaxReadmeEvidence   = 64 * 1024
	MaxManifestEvidence = 32 * 1024
)

var ErrEvidence = errors.New("invalid pinned evidence")

var readmePaths = [...]string{"README.md", "README", "README.rst"}
var manifestPaths = [...]string{"go.mod", "package.json", "composer.json", "pyproject.toml", "Cargo.toml", "pom.xml", "build.gradle", "build.gradle.kts"}

func ReadmePaths() []string   { return append([]string{}, readmePaths[:]...) }
func ManifestPaths() []string { return append([]string{}, manifestPaths[:]...) }
func PathLimit(path string) int {
	for _, p := range readmePaths {
		if p == path {
			return MaxReadmeEvidence
		}
	}
	for _, p := range manifestPaths {
		if p == path {
			return MaxManifestEvidence
		}
	}
	return 0
}
func IsReadme(path string) bool { return PathLimit(path) == MaxReadmeEvidence }
func IsSHA(s string) bool       { return hashSyntax(s, 40) }
func hashSyntax(s string, n int) bool {
	if len(s) != n || s != strings.ToLower(s) {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
func Digest(b []byte) string       { h := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(h[:]) }
func CanonicalDigest(v any) string { b, _ := json.Marshal(v); return Digest(b) }
func validDigest(s string) bool {
	return strings.HasPrefix(s, "sha256:") && hashSyntax(strings.TrimPrefix(s, "sha256:"), 64)
}

type ReleaseEvidence struct {
	ID         int64  `json:"id"`
	Tag        string `json:"tag"`
	Prerelease bool   `json:"prerelease"`
	Commit     string `json:"commit"`
}

func ValidTag(s string) bool {
	return len(s) <= 128 && validSegment(s) && !strings.Contains(s, "..") && !strings.HasSuffix(s, ".lock")
}
func (r ReleaseEvidence) Validate(revision string) bool {
	return r.ID > 0 && ValidTag(r.Tag) && r.Commit == revision && IsSHA(r.Commit) && SafeFactText(r.Tag)
}

// PinnedSource is distinct from P2's metadata-only EvidenceRef.
type PinnedSource struct {
	OwnerID       int64            `json:"owner_id"`
	RepositoryID  int64            `json:"repository_id"`
	Revision      string           `json:"revision"`
	TreeSHA       string           `json:"tree_sha"`
	Path          string           `json:"path"`
	Mode          string           `json:"mode"`
	BlobSHA       string           `json:"blob_sha"`
	Size          int              `json:"size"`
	ContentSHA256 string           `json:"content_sha256"`
	Release       *ReleaseEvidence `json:"release"`
}

func (s PinnedSource) ID() string { return CanonicalDigest(s) }
func (s PinnedSource) Validate(p Project, rev string) bool {
	if s.OwnerID != OwnerID || s.RepositoryID != p.RepositoryID || !IsSHA(rev) || s.Revision != rev || !IsSHA(s.TreeSHA) || !validDigest(s.ContentSHA256) {
		return false
	}
	if s.Release != nil {
		return s.Path == "" && s.Mode == "" && s.BlobSHA == "" && s.Size == 0 && s.Release.Validate(rev) && s.ContentSHA256 == CanonicalDigest(s.Release)
	}
	return PathLimit(s.Path) > 0 && (s.Mode == "100644" || s.Mode == "100755") && IsSHA(s.BlobSHA) && s.Size > 0 && s.Size <= PathLimit(s.Path)
}
