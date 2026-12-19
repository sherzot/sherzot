package application

import (
	"bytes"
	"testing"
)

func artifacts() []Artifact {
	return []Artifact{{SVGPath, []byte("svg")}, {SnapshotPath, []byte("json")}, {ReadmePath, []byte("md")}}
}
func TestCandidate(t *testing.T) {
	a := artifacts()
	c, e := NewCandidate(a)
	if e != nil {
		t.Fatal(e)
	}
	b := artifacts()
	b[0], b[2] = b[2], b[0]
	d, e := NewCandidate(b)
	if e != nil || !bytes.Equal(c.Manifest, d.Manifest) {
		t.Fatal("noncanonical")
	}
	a[0].Content[0] = 'z'
	if bytes.Contains(c.Artifacts[1].Content, []byte("zvg")) {
		t.Fatal("mutable")
	}
	for _, path := range []string{"../bad", ManifestPath, SVGPath, "/tmp/x"} {
		b := artifacts()
		b[2].Path = path
		if _, e := NewCandidate(b); e == nil {
			t.Fatal("invalid paths")
		}
	}
	b = artifacts()
	b[0].Content = nil
	if _, e := NewCandidate(b); e == nil {
		t.Fatal("empty")
	}
	b = artifacts()
	b[0].Content = make([]byte, MaxSVG+1)
	if _, e := NewCandidate(b); e == nil {
		t.Fatal("large")
	}
	if _, e := NewCandidate(b[:1]); e == nil {
		t.Fatal("incomplete")
	}
}
