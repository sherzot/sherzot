package render

import (
	"bytes"
	"context"
	"strings"
	"text/template"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/domain"
)

type enrichedProject struct {
	domain.Project
	Entry domain.EnrichedEntry
}
type enrichedGroup struct {
	Category domain.Category
	Projects []enrichedProject
}
type enrichedData struct {
	Groups   []enrichedGroup
	Concepts []domain.Concept
}

func (Renderer) RenderEnriched(ctx context.Context, base []byte, s domain.EnrichedSnapshot) ([]application.Artifact, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if domain.CredentialShaped(string(base)) {
		return nil, domain.ErrEvidence
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	data := enrichedData{Concepts: s.Inventory.Concepts}
	svg := svgData{Height: 110, Cards: []card{}}
	for _, c := range domain.Categories() {
		g := enrichedGroup{Category: c, Projects: []enrichedProject{}}
		for i, p := range s.Inventory.Projects {
			if p.Category != c {
				continue
			}
			e := s.Entries[i]
			g.Projects = append(g.Projects, enrichedProject{p, e})
			if c != domain.Featured {
				continue
			}
			y := svg.Height - 30
			card := card{Y: y, TitleY: y + 47, Title: short(strings.TrimPrefix(p.FullName, domain.Owner+"/"), 48)}
			summary := e.SummaryText
			if e.EvidenceState == "metadata_only" {
				if summary == "" {
					summary = "No repository description"
				} else {
					summary = "GitHub description: " + domain.Display(summary)
				}
			}
			// Keep the same bounded card geometry; never truncate a selected claim
			// by treating an oversized combined label as a new fact.
			rs := []rune(domain.Display(summary))
			for j := 0; len(rs) > 0; j++ {
				n := min(45, len(rs))
				card.Lines = append(card.Lines, line{y + 76 + j*23, string(rs[:n])})
				rs = rs[n:]
			}
			svg.Cards = append(svg.Cards, card)
			svg.Height += 230
		}
		data.Groups = append(data.Groups, g)
	}
	t, err := template.New("enriched").Funcs(template.FuncMap{"md": md, "xml": escapedXML}).ParseFS(templates, "templates/enriched-*.tmpl")
	if err != nil {
		return nil, application.ErrArtifact
	}
	var body, graphic bytes.Buffer
	if t.ExecuteTemplate(&body, "enriched-projects.md.tmpl", data) != nil {
		return nil, application.ErrArtifact
	}
	r, err := ReplaceRegion(base, body.Bytes())
	if err != nil {
		return nil, err
	}
	if t.ExecuteTemplate(&graphic, "enriched-featured.svg.tmpl", svg) != nil {
		return nil, application.ErrArtifact
	}
	if domain.CredentialShaped(string(r)) || domain.CredentialShaped(graphic.String()) {
		return nil, domain.ErrEvidence
	}
	if err := ValidateSVG(graphic.Bytes()); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []application.Artifact{{Path: application.ReadmePath, Content: r}, {Path: application.SVGPath, Content: graphic.Bytes()}}, nil
}
