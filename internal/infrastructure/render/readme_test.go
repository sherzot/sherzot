package render

import (
	"bytes"
	"github.com/sherzot/sherzot/internal/application"
	"os"
	"strings"
	"testing"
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
