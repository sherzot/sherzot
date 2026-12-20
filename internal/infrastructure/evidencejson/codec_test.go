package evidencejson

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/sherzot/sherzot/internal/domain"
)

func TestStrictCodec(t *testing.T) {
	ctx := context.Background()
	inv, _ := domain.NewSnapshot([]domain.Project{}, []domain.Concept{})
	s, _ := domain.NewEnrichedSnapshot(inv, []domain.EnrichedEntry{})
	j := JSON{}
	b, err := j.Encode(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = j.Load(ctx, b); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{nil, []byte("null"), append(append([]byte{}, b...), byte(' ')), bytes.Replace(b, []byte("\"schema_version\":2"), []byte("\"schema_version\":2,\"schema_version\":2"), 1), bytes.Replace(b, []byte("\"schema_version\":2"), []byte("\"Schema_version\":2"), 1), bytes.Replace(b, []byte("\"entries\":[]"), []byte("\"entries\":null"), 1), bytes.Replace(b, []byte("\"entries\":[]"), []byte("\"entries\":[],\"extra\":0"), 1), []byte(strings.Repeat(" ", domain.MaxEvidenceBytes+1))} {
		if _, err = j.Load(ctx, bad); err == nil {
			t.Fatal("bad codec")
		}
	}
	if _, err = j.Encode(ctx, domain.EnrichedSnapshot{}); err == nil {
		t.Fatal("invalid")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = j.Encode(canceled, s); err == nil {
		t.Fatal("cancel")
	}
	if _, err = j.Load(canceled, b); err == nil {
		t.Fatal("cancel")
	}
}
