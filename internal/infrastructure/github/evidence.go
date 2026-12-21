package github

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/domain"
)

type objectRef struct {
	Type string `json:"type"`
	SHA  string `json:"sha"`
}
type refDTO struct {
	Ref    string    `json:"ref"`
	Object objectRef `json:"object"`
}
type gitCommit struct {
	SHA  string `json:"sha"`
	Tree struct {
		SHA string `json:"sha"`
	} `json:"tree"`
}
type treeItem struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
	Size int    `json:"size"`
}
type treeDTO struct {
	SHA       string     `json:"sha"`
	Truncated *bool      `json:"truncated"`
	Tree      []treeItem `json:"tree"`
}
type blobDTO struct {
	SHA      string `json:"sha"`
	Size     int    `json:"size"`
	Encoding string `json:"encoding"`
	Content  string `json:"content"`
}

func (e *EvidenceClient) metadata(ctx context.Context, r domain.Repository) error {
	if e.budget.readToken != "" {
		if e.budget.publicRepos[r.Name] != r.ID {
			return ErrVisibility
		}
		delete(e.budget.verified, r.Name)
	}
	var d repositoryDTO
	if _, err := e.getEvidence(ctx, r.Name, "", evidenceResponse, &d); err != nil {
		return err
	}
	actual, ok, err := d.repository(e.client)
	if err != nil || !ok || !domain.CredentialSafeRepository(actual) || !reflect.DeepEqual(r, actual) {
		return ErrVisibility
	}
	if e.budget.readToken != "" {
		e.budget.verified[r.Name] = true
	}
	return nil
}
func (e *EvidenceClient) ref(ctx context.Context, name, kind, value string) (objectRef, error) {
	var d refDTO
	if _, err := e.getEvidence(ctx, name, "/git/ref/"+kind+"/"+value, evidenceResponse, &d); err != nil {
		return objectRef{}, err
	}
	if d.Ref != "refs/"+kind+"/"+value || !domain.IsSHA(d.Object.SHA) {
		return objectRef{}, ErrResponse
	}
	return d.Object, nil
}
func (e *EvidenceClient) pin(ctx context.Context, r domain.Repository) (string, error) {
	if !branchOK(r.DefaultBranch) {
		return "", ErrResponse
	}
	o, err := e.ref(ctx, r.Name, "heads", r.DefaultBranch)
	if err != nil {
		return "", err
	}
	if o.Type != "commit" {
		return "", ErrResponse
	}
	return o.SHA, nil
}
func (e *EvidenceClient) Collect(ctx context.Context, r domain.Repository) (application.EvidenceResult, error) {
	var result application.EvidenceResult
	if !domain.CredentialSafeRepository(r) {
		return result, domain.ErrEvidence
	}
	if !e.CanCollect() {
		result.Reason = "budget"
		return result, nil
	}
	if e.publication && e.budget.capacity()-e.budget.reserve < perRepoBudget {
		// Do not let the external quota decide which projects get evidence.
		return result, ErrRateLimit
	}
	if err := e.metadata(ctx, r); err != nil {
		return result, err
	}
	pin, err := e.pin(ctx, r)
	if err != nil {
		// Metadata remains subject to the complete final anonymous inventory check.
		// A valid but empty default ref is the only HTTP absence that can
		// become fallback here; unsupported branch syntax is local policy.
		if e.publication && branchOK(r.DefaultBranch) && err != errEvidenceAbsent {
			return result, err
		}
		if err := e.metadata(ctx, r); err != nil {
			return result, err
		}
		if e.publication && branchOK(r.DefaultBranch) {
			if _, err := e.pin(ctx, r); err != errEvidenceAbsent {
				return result, ErrResponse
			}
		}
		result.Reason = "revision_unavailable"
		return result, nil
	}
	result.Revision = pin
	result.Reason = "no_safe_evidence"
	var commit gitCommit
	_, err = e.getEvidence(ctx, r.Name, "/git/commits/"+pin, evidenceResponse, &commit)
	if e.publication {
		if err != nil && err != errEvidenceTooLarge {
			return application.EvidenceResult{}, err
		}
		if err == nil && (commit.SHA != pin || !domain.IsSHA(commit.Tree.SHA)) {
			return application.EvidenceResult{}, ErrResponse
		}
	}
	if err == nil && commit.SHA == pin && domain.IsSHA(commit.Tree.SHA) {
		var treeOK bool
		result.Sources, result.Facts, treeOK, err = e.rootEvidence(ctx, r, pin, commit.Tree.SHA)
		if err != nil {
			return application.EvidenceResult{}, err
		}
		if treeOK {
			s, f, ok, releaseErr := e.release(ctx, r, pin, commit.Tree.SHA)
			if releaseErr != nil {
				return application.EvidenceResult{}, releaseErr
			}
			if ok {
				if len(result.Facts) < domain.MaxFacts {
					result.Sources = append(result.Sources, s)
					result.Facts = append(result.Facts, f)
				}
			}
		}
	}
	if err := e.metadata(ctx, r); err != nil {
		return application.EvidenceResult{}, err
	}
	final, err := e.pin(ctx, r)
	if err != nil {
		if e.publication {
			return application.EvidenceResult{}, err
		}
		return application.EvidenceResult{}, ErrResponse
	}
	if final != pin {
		return application.EvidenceResult{}, ErrResponse
	}
	return result, nil
}
func (e *EvidenceClient) rootEvidence(ctx context.Context, r domain.Repository, rev, tree string) ([]domain.PinnedSource, []domain.Fact, bool, error) {
	var t treeDTO
	if _, err := e.getEvidence(ctx, r.Name, "/git/trees/"+tree, treeResponse, &t); err != nil {
		if e.publication && err != errEvidenceTooLarge {
			return nil, nil, false, err
		}
		return nil, nil, false, nil
	}
	if t.SHA != tree || t.Truncated == nil || t.Tree == nil {
		if e.publication {
			return nil, nil, false, ErrResponse
		}
		return nil, nil, false, nil
	}
	if *t.Truncated || len(t.Tree) > 2048 {
		return nil, nil, false, nil
	}
	byPath := map[string]treeItem{}
	for _, v := range t.Tree {
		if _, ok := byPath[v.Path]; ok {
			if e.publication {
				return nil, nil, false, ErrResponse
			}
			return nil, nil, false, nil
		}
		byPath[v.Path] = v
	}
	paths := []string{}
	for _, p := range domain.ReadmePaths() {
		if _, ok := byPath[p]; ok {
			paths = append(paths, p)
			break
		}
	}
	count := 0
	for _, p := range domain.ManifestPaths() {
		if _, ok := byPath[p]; ok && count < 2 {
			paths = append(paths, p)
			count++
		}
	}
	sources := []domain.PinnedSource{}
	facts := []domain.Fact{}
	for _, p := range paths {
		item := byPath[p]
		if e.publication && item.Type == "blob" && (item.Mode == "100644" || item.Mode == "100755") &&
			(!domain.IsSHA(item.SHA) || item.Size < 0) {
			return nil, nil, false, ErrResponse
		}
		if item.Type != "blob" || (item.Mode != "100644" && item.Mode != "100755") || !domain.IsSHA(item.SHA) || item.Size <= 0 || item.Size > domain.PathLimit(p) {
			continue
		}
		data, ok, err := e.blob(ctx, r.Name, item)
		if err != nil && e.publication {
			return nil, nil, false, err
		}
		if !ok {
			continue
		}
		if domain.CredentialShaped(string(data)) {
			return nil, nil, false, domain.ErrEvidence
		}
		s := domain.PinnedSource{OwnerID: r.OwnerID, RepositoryID: r.ID, Revision: rev, TreeSHA: tree, Path: p, Mode: item.Mode, BlobSHA: item.SHA, Size: len(data), ContentSHA256: domain.Digest(data)}
		fs := extract(s, data)
		// Reserve room for structural facts from both manifests and release.
		cap := domain.MaxFacts - len(facts)
		if domain.IsReadme(p) {
			cap = min(cap, 9)
		}
		if len(fs) > cap {
			fs = fs[:cap]
		}
		if len(fs) > 0 {
			sources = append(sources, s)
			facts = append(facts, fs...)
		}
	}
	return sources, facts, true, nil
}
func (e *EvidenceClient) blob(ctx context.Context, name string, t treeItem) ([]byte, bool, error) {
	var b blobDTO
	if _, err := e.getEvidence(ctx, name, "/git/blobs/"+t.SHA, evidenceResponse, &b); err != nil {
		return nil, false, err
	}
	if b.SHA != t.SHA || b.Size != t.Size || b.Encoding != "base64" {
		return nil, false, ErrResponse
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(b.Content)
	if err != nil || len(raw) != b.Size {
		return nil, false, ErrResponse
	}
	h := sha1.New()
	fmt.Fprintf(h, "blob %d%c", len(raw), 0)
	h.Write(raw)
	if hex.EncodeToString(h.Sum(nil)) != t.SHA {
		return nil, false, ErrResponse
	}
	// Verified but unsupported content is not a transient transport failure.
	if !utf8.Valid(raw) || bytes.ContainsRune(raw, 0) {
		return nil, false, nil
	}
	for _, r := range string(raw) {
		if unicode.Is(unicode.Cf, r) || unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return nil, false, nil
		}
	}
	return raw, true, nil
}

// fenceLine accepts only top-level fences (up to three ASCII spaces).
func fenceLine(line string) (byte, int, string) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || len(trimmed) == 0 || (trimmed[0] != '`' && trimmed[0] != '~') {
		return 0, 0, ""
	}
	ch := trimmed[0]
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, ""
	}
	return ch, n, trimmed[n:]
}

// Restrict extraction to conservative top-level blocks. Unsupported HTML
// syntax suppresses the remainder instead of guessing where a block ends.
var htmlTag = regexp.MustCompile(`(?i)</?([a-z][a-z0-9-]*)(?:[ \t]+[^<>]*)?[ \t]*/?>`)
var containerLine = regexp.MustCompile(`^(?:>|[-+*][ \t]|[0-9]{1,9}[.)][ \t])`)

func rawHTMLTag(name string) bool {
	return name == "pre" || name == "script" || name == "style" || name == "textarea"
}
func voidHTMLTag(name string) bool {
	switch name {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr":
		return true
	}
	return false
}

// htmlContext handles conservative explicit tag balance. Comments are handled
// first; nested tags must balance. Raw blocks only recognize their own close.
func htmlContext(line string, stack []string) ([]string, bool) {
	if len(stack) > 0 && rawHTMLTag(stack[len(stack)-1]) {
		tag := stack[len(stack)-1]
		if strings.EqualFold(strings.TrimSpace(line), "</"+tag+">") {
			return stack[:len(stack)-1], true
		}
		return stack, true
	}
	matches := htmlTag.FindAllStringSubmatchIndex(line, -1)
	if len(matches) == 0 {
		return stack, !strings.HasPrefix(strings.TrimSpace(line), "<")
	}
	for _, m := range matches {
		token := line[m[0]:m[1]]
		if strings.ContainsAny(token, "\"'") { // decline ambiguous quoted attributes
			// ordinary quoted attributes are allowed only if angle-free and balanced.
			if strings.Count(token, "\"")%2 != 0 || strings.Count(token, "'")%2 != 0 {
				return stack, false
			}
		}
		name := strings.ToLower(line[m[2]:m[3]])
		if strings.HasPrefix(token, "</") {
			if len(stack) == 0 || stack[len(stack)-1] != name || !strings.EqualFold(token, "</"+name+">") {
				return stack, false
			}
			stack = stack[:len(stack)-1]
		} else if !voidHTMLTag(name) {
			if len(stack) >= 64 {
				return stack, false
			}
			stack = append(stack, name)
		}
	}
	// A malformed/unmatched tag-like fragment can hide another opener.
	rest := htmlTag.ReplaceAllString(line, "")
	if strings.ContainsAny(rest, "<>") {
		return stack, false
	}
	return stack, true
}

func extract(s domain.PinnedSource, b []byte) []domain.Fact {
	if domain.IsReadme(s.Path) {
		out := []domain.Fact{}
		plannedDepth := 0
		var fence byte
		fenceLen := 0
		comment := false
		container := false
		htmlNeedsBlank := false
		html := []string{}
		for i, l := range strings.Split(string(b), "\n") {
			l = strings.TrimSuffix(l, "\r")
			trim := strings.TrimSpace(l)
			if fence != 0 {
				ch, n, tail := fenceLine(l)
				if ch == fence && n >= fenceLen && strings.TrimSpace(tail) == "" {
					fence = 0
				}
				continue
			}
			if comment {
				if _, after, ok := strings.Cut(trim, "-->"); ok {
					if strings.TrimSpace(after) != "" {
						break
					}
					comment = false
				}
				continue
			}
			// Recognize a top-level fence before interpreting HTML-looking
			// text in its info string. In a container, decline ambiguity.
			if !container && len(html) == 0 && !htmlNeedsBlank {
				if ch, n, tail := fenceLine(l); ch != 0 {
					if ch == '`' && strings.ContainsRune(tail, '`') {
						break
					}
					fence, fenceLen = ch, n
					continue
				}
			}
			if len(html) > 0 && rawHTMLTag(html[len(html)-1]) {
				var ok bool
				html, ok = htmlContext(l, html)
				if !ok {
					break
				}
				continue
			}
			if strings.Contains(trim, "<!--") {
				before, after, _ := strings.Cut(trim, "<!--")
				if strings.TrimSpace(before) != "" {
					break
				}
				_, tail, closed := strings.Cut(after, "-->")
				if closed && strings.TrimSpace(tail) != "" {
					break
				}
				comment = !closed
				continue
			}
			if len(html) > 0 || strings.HasPrefix(trim, "<") {
				// Non-raw HTML blocks can contain Markdown-looking text until
				// a blank line even after explicit closing tags.
				if len(html) == 0 {
					match := htmlTag.FindStringSubmatch(trim)
					if len(match) != 2 || !rawHTMLTag(strings.ToLower(match[1])) {
						htmlNeedsBlank = true
					}
				}
				var ok bool
				html, ok = htmlContext(l, html)
				if !ok {
					break
				}
				continue
			}
			if trim == "" {
				container = false
				htmlNeedsBlank = false
				continue
			}
			if htmlNeedsBlank {
				continue
			}
			if containerLine.MatchString(trim) {
				if strings.Contains(trim, "```") || strings.Contains(trim, "~~~") {
					break
				}
				container = true
				continue
			}
			if container {
				if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
					break
				}
				continue
			}
			n := len(l) - len(strings.TrimLeft(l, "#"))
			if n == 0 || n > 6 || len(l) <= n || l[n] != ' ' {
				continue
			}
			value := strings.TrimSpace(l[n:])
			if plannedDepth > 0 && n <= plannedDepth {
				plannedDepth = 0
			}
			if domain.PlannedHeading(value) && plannedDepth == 0 {
				plannedDepth = n
			}
			if !domain.SafeFactText(value) {
				continue
			}
			kind := domain.DocumentedFact
			if plannedDepth > 0 {
				kind = domain.PlannedFact
			}
			out = append(out, domain.NewFact(kind, s, "heading", i+1, value))
			if len(out) == 9 {
				break
			}
		}
		return out
	}
	if validManifest(s.Path, b) {
		return []domain.Fact{domain.NewFact(domain.ArtifactFact, s, "manifest", 0, domain.ArtifactLabel(s.Path))}
	}
	return nil
}
func validManifest(path string, b []byte) bool {
	switch path {
	case "go.mod":
		// Recognize a deliberately conservative subset of go.mod syntax:
		// module, go, toolchain and require (including require blocks).
		// Unsupported directives and malformed statements produce no fact.
		module, goVersion, toolchain, block := false, false, false, false
		pathOK := func(v string) bool {
			if !strings.Contains(v, "/") || strings.HasPrefix(v, "/") || strings.HasSuffix(v, "/") || strings.Contains(v, "//") {
				return false
			}
			for _, v := range strings.Split(v, "/") {
				if !segment(v) {
					return false
				}
			}
			return true
		}
		versionOK := func(v string, prefix string) bool {
			if !strings.HasPrefix(v, prefix) {
				return false
			}
			v = strings.TrimPrefix(v, prefix)
			parts := strings.SplitN(v, "-", 2)
			nums := strings.Split(parts[0], ".")
			if len(nums) < 2 || len(nums) > 3 {
				return false
			}
			for _, n := range nums {
				if n == "" || strings.IndexFunc(n, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
					return false
				}
			}
			return len(parts) == 1 || segment(parts[1])
		}
		for _, line := range strings.Split(string(b), "\n") {
			line, _, _ = strings.Cut(line, "//")
			v := strings.Fields(line)
			if len(v) == 0 {
				continue
			}
			if block {
				if len(v) == 1 && v[0] == ")" {
					block = false
					continue
				}
				if len(v) != 2 || !pathOK(v[0]) || !versionOK(v[1], "v") {
					return false
				}
				continue
			}
			switch v[0] {
			case "module":
				if module || len(v) != 2 || !pathOK(v[1]) {
					return false
				}
				module = true
			case "go":
				if goVersion || len(v) != 2 || !versionOK(v[1], "") {
					return false
				}
				goVersion = true
			case "toolchain":
				if toolchain || len(v) != 2 || !versionOK(v[1], "go") {
					return false
				}
				toolchain = true
			case "require":
				if len(v) == 2 && v[1] == "(" {
					block = true
					continue
				}
				if len(v) != 3 || !pathOK(v[1]) || !versionOK(v[2], "v") {
					return false
				}
			default:
				return false
			}
		}
		return module && !block
	case "package.json", "composer.json":
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		if uniqueValue(d, 0) != nil {
			return false
		}
		if _, err := d.Token(); err != io.EOF {
			return false
		}
		var obj struct {
			Name string `json:"name"`
		}
		return json.Unmarshal(b, &obj) == nil && obj.Name != "" && len(obj.Name) <= 214
	case "pom.xml":
		d := xml.NewDecoder(bytes.NewReader(b))
		var obj struct {
			XMLName  xml.Name `xml:"project"`
			Artifact string   `xml:"artifactId"`
		}
		if d.Decode(&obj) != nil || obj.Artifact == "" {
			return false
		}
		for {
			t, err := d.Token()
			if err == io.EOF {
				return true
			}
			if err != nil {
				return false
			}
			ch, ok := t.(xml.CharData)
			if !ok || strings.TrimSpace(string(ch)) != "" {
				return false
			}
		}
	}
	return false
}
