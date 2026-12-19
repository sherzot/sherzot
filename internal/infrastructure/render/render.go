package render

import (
	"bytes"
	"context"
	"embed"
	"encoding/xml"
	"fmt"
	"strings"
	"text/template"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/domain"
)

//go:embed templates/*.tmpl
var templates embed.FS

type Renderer struct{}
type group struct {
	Category domain.Category
	Projects []domain.Project
}
type markdownData struct {
	Groups   []group
	Concepts []domain.Concept
}
type line struct {
	Y    int
	Text string
}
type card struct {
	Y      int
	TitleY int
	Title  string
	Lines  []line
}
type svgData struct {
	Height int
	Cards  []card
}

// Entity-encode punctuation, including @, URL delimiters, Markdown/HTML
// syntax and backticks. User text never becomes links, mentions or markup.
func md(s string) string {
	var b strings.Builder
	for _, r := range domain.Display(s) {
		if r < 128 && !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == ' ') {
			fmt.Fprintf(&b, "&#%d;", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func escapedXML(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
func short(s string, n int) string {
	rs := []rune(s)
	if len(rs) > n {
		return string(rs[:n-1]) + "…"
	}
	return s
}
func makeSVG(s domain.Snapshot) svgData {
	d := svgData{Height: 110, Cards: []card{}}
	for _, p := range s.Projects {
		if p.Category != domain.Featured {
			continue
		}
		y := d.Height - 30
		name := strings.TrimPrefix(p.FullName, domain.Owner+"/")
		c := card{Y: y, TitleY: y + 47, Title: short(name, 48)}
		r := []rune(domain.Display(p.Summary.Text))
		if len(r) == 0 {
			r = []rune("No repository description")
		}
		for i := 0; len(r) > 0; i++ {
			n := min(45, len(r))
			c.Lines = append(c.Lines, line{y + 76 + i*23, string(r[:n])})
			r = r[n:]
		}
		d.Cards = append(d.Cards, c)
		d.Height += 230
	}
	return d
}
func (Renderer) Render(ctx context.Context, base []byte, s domain.Snapshot) ([]application.Artifact, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	data := markdownData{Concepts: s.Concepts}
	for _, c := range domain.Categories() {
		g := group{Category: c, Projects: []domain.Project{}}
		for _, p := range s.Projects {
			if p.Category == c {
				g.Projects = append(g.Projects, p)
			}
		}
		data.Groups = append(data.Groups, g)
	}
	t, err := template.New("preview").Funcs(template.FuncMap{"md": md, "xml": escapedXML}).ParseFS(templates, "templates/*.tmpl")
	if err != nil {
		return nil, application.ErrArtifact
	}
	var body, svg bytes.Buffer
	if t.ExecuteTemplate(&body, "projects.md.tmpl", data) != nil {
		return nil, application.ErrArtifact
	}
	r, err := ReplaceRegion(base, body.Bytes())
	if err != nil {
		return nil, err
	}
	if t.ExecuteTemplate(&svg, "featured.svg.tmpl", makeSVG(s)) != nil {
		return nil, application.ErrArtifact
	}
	if err := ValidateSVG(svg.Bytes()); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []application.Artifact{{Path: application.ReadmePath, Content: r}, {Path: application.SVGPath, Content: svg.Bytes()}}, nil
}
