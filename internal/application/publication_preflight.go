package application

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"github.com/sherzot/sherzot/internal/domain"
)

const InitialReadmeSHA256 = "f050b7cfb5783d9c0e475d92f6287d26d01991c7026281fcca7d7311ed5cb971"
const MaxPreflightReport = 4096

var ErrPreflight = errors.New("invalid publication preflight")
var ErrRedactionRequired = errors.New("REDACTION_REVIEW_REQUIRED")

// PublicationBaseline is the existing, locally read candidate projection.
// A nil SVG and snapshot represent first publication only.
type PublicationBaseline struct {
	Readme, SVG, Snapshot []byte
}

type PublicationChange struct {
	Path         string  `json:"path"`
	Operation    string  `json:"operation"`
	BeforeSHA256 *string `json:"before_sha256"`
	AfterSHA256  string  `json:"after_sha256"`
}

type PreflightReport struct {
	SchemaVersion           int                 `json:"schema_version"`
	PreviewOnly             bool                `json:"preview_only"`
	BaselineCommit          string              `json:"baseline_commit"`
	BaselineTree            string              `json:"baseline_tree"`
	CandidateManifestSHA256 string              `json:"candidate_manifest_sha256"`
	Status                  string              `json:"status"`
	Files                   []PublicationChange `json:"files"`
}

// ValidGitIdentity accepts exact nonzero SHA-1 labels, not proof of a Git ref.
func ValidGitIdentity(s string) bool {
	return domain.IsSHA(s) && s != strings.Repeat("0", 40)
}

func digest(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func (b PublicationBaseline) prior(path string) []byte {
	switch path {
	case ReadmePath:
		return b.Readme
	case SVGPath:
		return b.SVG
	default:
		return b.Snapshot
	}
}

// PublicationPreflight has no repository write capability. ValidateStage
// verifies a complete private P3 stage against the independently derived
// candidate. The caller is responsible for trusted Git identity and rereads.
type PublicationPreflight struct {
	Preview       EnrichedPreview
	ValidateStage func(context.Context, Candidate) error
}

func (p PublicationPreflight) Plan(ctx context.Context, base, tree string, old PublicationBaseline, current domain.EnrichedSnapshot) ([]byte, error) {
	if ctx.Err() != nil || !ValidGitIdentity(base) || !ValidGitIdentity(tree) ||
		p.Preview.Codec == nil || p.Preview.Renderer == nil || p.ValidateStage == nil ||
		len(old.Readme) == 0 || len(old.Readme) > MaxReadme ||
		len(old.SVG) > MaxSVG || len(old.Snapshot) > domain.MaxEvidenceBytes ||
		(old.SVG == nil) != (old.Snapshot == nil) {
		return nil, ErrPreflight
	}
	var previous domain.EnrichedSnapshot
	if old.Snapshot == nil {
		if digest(old.Readme) != InitialReadmeSHA256 {
			return nil, ErrPreflight
		}
	} else {
		var err error
		previous, err = p.Preview.Codec.Load(ctx, old.Snapshot)
		if err != nil {
			return nil, ErrPreflight
		}
		prior, err := p.Preview.Plan(ctx, old.Readme, previous)
		if err != nil {
			return nil, ErrPreflight
		}
		for _, a := range prior.Artifacts {
			if !bytes.Equal(old.prior(a.Path), a.Content) {
				return nil, ErrPreflight
			}
		}
	}
	candidate, err := p.Preview.Plan(ctx, old.Readme, current)
	if err != nil || ctx.Err() != nil {
		return nil, ErrPreflight
	}
	if old.Snapshot != nil {
		ids := make(map[int64]bool, len(current.Inventory.Projects))
		for _, project := range current.Inventory.Projects {
			ids[project.RepositoryID] = true
		}
		for _, project := range previous.Inventory.Projects {
			if !ids[project.RepositoryID] {
				return nil, ErrRedactionRequired
			}
		}
	}
	if p.ValidateStage(ctx, candidate) != nil || ctx.Err() != nil {
		return nil, ErrPreflight
	}
	report := PreflightReport{1, true, base, tree, digest(candidate.Manifest), "no_change", make([]PublicationChange, 0, 3)}
	for _, a := range candidate.Artifacts {
		before := old.prior(a.Path)
		c := PublicationChange{Path: a.Path, Operation: "add", AfterSHA256: digest(a.Content)}
		if before != nil {
			h := digest(before)
			c.BeforeSHA256 = &h
			c.Operation = "modify"
			if bytes.Equal(before, a.Content) {
				c.Operation = "unchanged"
			}
		}
		if c.Operation != "unchanged" {
			report.Status = "changes_proposed"
		}
		report.Files = append(report.Files, c)
	}
	b, err := json.Marshal(report)
	if err != nil || len(b)+1 > MaxPreflightReport || ctx.Err() != nil {
		return nil, ErrPreflight
	}
	return append(b, '\n'), nil
}
