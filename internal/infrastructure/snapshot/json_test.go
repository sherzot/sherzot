package snapshot

import (
	"bytes"
	"context"
	"github.com/sherzot/sherzot/internal/domain"
	"testing"
)

func TestCanonicalRoundTrip(t *testing.T) {
	s, e := domain.NewSnapshot(nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	j := JSON{}
	b, e := j.Encode(context.Background(), s)
	if e != nil {
		t.Fatal(e)
	}
	x, e := j.Load(context.Background(), b)
	if e != nil || x.SchemaVersion != 1 {
		t.Fatal(e)
	}
	for _, bad := range [][]byte{[]byte("bad"), bytes.TrimSpace(b), append(append([]byte{}, b...), []byte("{}")...), bytes.Replace(b, []byte("\"schema_version\":1"), []byte("\"schema_version\":1,\"schema_version\":1"), 1), bytes.Replace(b, []byte("\"schema_version\":1"), []byte("\"schema_version\":2"), 1), make([]byte, 16*1024*1024+1)} {
		if _, e := j.Load(context.Background(), bad); e == nil {
			t.Fatal("accepted invalid snapshot")
		}
	}
	s.SchemaVersion = 0
	if _, e := j.Encode(context.Background(), s); e == nil {
		t.Fatal("invalid schema")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := j.Encode(ctx, s); e == nil {
		t.Fatal("cancelled")
	}
	if _, e := j.Load(ctx, b); e == nil {
		t.Fatal("cancelled load")
	}
}
