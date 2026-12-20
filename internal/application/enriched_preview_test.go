package application

import (
	"context"
	"errors"
	"testing"

	"github.com/sherzot/sherzot/internal/domain"
)

type encStub struct{ encode, load error }

func (s encStub) Encode(context.Context, domain.EnrichedSnapshot) ([]byte, error) {
	return []byte("snapshot"), s.encode
}
func (s encStub) Load(context.Context, []byte) (domain.EnrichedSnapshot, error) {
	return domain.EnrichedSnapshot{}, s.load
}

type erenderStub struct {
	arts []Artifact
	err  error
}

func (s erenderStub) RenderEnriched(context.Context, []byte, domain.EnrichedSnapshot) ([]Artifact, error) {
	return s.arts, s.err
}
func TestEnrichedPreview(t *testing.T) {
	ctx := context.Background()
	arts := []Artifact{{ReadmePath, []byte("readme")}, {SVGPath, []byte("svg")}}
	e := errors.New("failed")
	for _, p := range []EnrichedPreview{{}, {Codec: encStub{}, Renderer: erenderStub{}}, {Codec: encStub{encode: e}, Renderer: erenderStub{arts: arts}}, {Codec: encStub{load: e}, Renderer: erenderStub{arts: arts}}, {Codec: encStub{}, Renderer: erenderStub{err: e}}} {
		if _, err := p.Plan(ctx, nil, domain.EnrichedSnapshot{}); err == nil {
			t.Fatal("invalid preview")
		}
	}
	if c, err := (EnrichedPreview{Codec: encStub{}, Renderer: erenderStub{arts: arts}}).Plan(ctx, nil, domain.EnrichedSnapshot{}); err != nil || len(c.Artifacts) != 3 {
		t.Fatal(err)
	}
}
