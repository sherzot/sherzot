package render

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/sherzot/sherzot/internal/application"
)

func baseReadme(t *testing.T) []byte {
	t.Helper()
	b, e := os.ReadFile("../../../testdata/renderer/README.marked.md")
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func TestPreservedReadmeBytes(t *testing.T) {
	b := baseReadme(t)
	body := []byte("\n### Preview\nHello\n\n")
	out, e := ReplaceRegion(b, body)
	if e != nil {
		t.Fatal(e)
	}
	i := bytes.Index(b, []byte(Start)) + len(Start)
	j := bytes.Index(b, []byte(End))
	if !bytes.Equal(out, append(append(append([]byte{}, b[:i]...), body...), b[j:]...)) {
		t.Fatal("protected bytes changed")
	}
	if len(b) != 4939 {
		t.Fatal("marker fixture length")
	}
}
func TestReadmeMarkerFailures(t *testing.T) {
	b := string(baseReadme(t))
	for _, bad := range []string{
		strings.Replace(b, Start, "", 1), strings.Replace(b, End, "", 1), strings.Replace(b, Start, End, 1),
		strings.Replace(strings.Replace(b, Start, "TEMP", 1), End, Start, 1) + "\n" + strings.Replace("TEMP", "TEMP", End, 1),
		strings.Replace(b, Start, Start+Start, 1), strings.Replace(b, End, " "+End, 1),
		strings.Replace(b, Start, "<!-- profile_sync:projects:start -->\n", 1),
		strings.Replace(b, End, "\n## protected\n"+End, 1),
		strings.Replace(b, "## Featured work", "## Other", 1), strings.Replace(b, "## Technology", "## Other", 1),
		strings.Replace(b, Start, "\n## Other\n"+Start, 1), b + "\xff", strings.Repeat("x", application.MaxReadme+1),
	} {
		if _, e := ReplaceRegion([]byte(bad), []byte("\nbody\n")); e == nil {
			t.Fatal("accepted invalid marker layout")
		}
	}
	for _, body := range []string{Start, "\n## Protected\n", strings.Repeat("x", application.MaxReadme), "\xff"} {
		if _, e := ReplaceRegion([]byte(b), []byte(body)); e == nil {
			t.Fatal("invalid generated region")
		}
	}
}

func TestReadmeMarkerContext(t *testing.T) {
	b := string(baseReadme(t))
	body := []byte("\n### Preview\n- Safe repository metadata\n\n")
	for name, bad := range map[string]string{
		"start in backtick fence": strings.Replace(b, Start, "```\n"+Start+"```\n", 1),
		"start in tilde fence":    strings.Replace(b, Start, "~~~\n"+Start+"~~~\n", 1),
		"start in HTML comment":   strings.Replace(b, Start, "<!--\n"+Start+"-->\n", 1),
		"start in raw HTML":       strings.Replace(b, Start, "<div>\n"+Start+"</div>\n", 1),
		"nested start":            strings.Replace(b, Start, "> "+Start, 1),
		"end in fence":            strings.Replace(b, End, "```\n\n"+End, 1),
		"end in HTML comment":     strings.Replace(b, End, "<!--\n\n"+End, 1),
		"end in raw HTML":         strings.Replace(b, End, "<details>\n\n"+End, 1),
		"indented code":           strings.Replace(b, Start, Start+"    code\n\n", 1),
		"nested fence":            strings.Replace(b, Start, Start+"- ```\n\n", 1),
		"nested H2":               strings.Replace(b, Start, Start+"- ## Protected\n\n", 1),
		"setext heading":          strings.Replace(b, Start, Start+"Protected\n---\n\n", 1),
		"missing blank at end":    strings.Replace(b, "\n\n"+End, "\n"+End, 1),
		"protected prefix drift":  strings.Replace(b, "## About me", "## About Sher", 1),
		"protected suffix drift":  strings.Replace(b, "## Activity", "## Activity history", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if out, err := ReplaceRegion([]byte(bad), body); err == nil || out != nil {
				t.Fatal("unsafe Markdown context accepted")
			}
		})
	}
	for _, bad := range []string{
		"\n```\n\n", "\n~~~\n\n", "\n<!--\n\n", "\n<details>\n\n",
		"\n> nested\n\n", "\n\tindented\n\n", "\n## Protected\n\n",
		"\n-title\n===\n\n", "\ntext\r\n\n", "\ntext\x00\n\n", "\ntext\n",
	} {
		if out, err := ReplaceRegion([]byte(b), []byte(bad)); err == nil || out != nil {
			t.Fatal("unsafe generated body accepted")
		}
	}
	// The dynamic body is not pinned: empty and previously generated
	// regions remain valid, and repeating the same render is byte-identical.
	empty := b[:strings.Index(b, Start)+len(Start)] + b[strings.Index(b, End):]
	out, err := ReplaceRegion([]byte(empty), body)
	if err != nil {
		t.Fatal("empty region rejected", err)
	}
	repeat, err := ReplaceRegion(out, body)
	if err != nil || !bytes.Equal(out, repeat) {
		t.Fatal("previous preview cannot be rendered again", err)
	}
	golden, err := os.ReadFile("../../../testdata/renderer/golden/README.md")
	if err != nil {
		t.Fatal(err)
	}
	goldenBody := golden[bytes.Index(golden, []byte(Start))+len(Start) : bytes.Index(golden, []byte(End))]
	repeat, err = ReplaceRegion(golden, goldenBody)
	if err != nil || !bytes.Equal(golden, repeat) {
		t.Fatal("golden preview cannot be rendered again", err)
	}
}
