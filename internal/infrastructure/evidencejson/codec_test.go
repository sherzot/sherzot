package evidencejson

import (
	"bytes"
	"context"
	"encoding/json"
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

func TestResealedCredentialSnapshot(t *testing.T) {
	ctx := context.Background()
	bad := "ghs_" + strings.Repeat("X", 36)
	r := domain.Repository{ID: 1, OwnerID: domain.OwnerID, Owner: domain.Owner, Name: "test", FullName: domain.Owner + "/test", URL: "https://github.com/" + domain.Owner + "/test", DefaultBranch: "main", Visibility: "public", Description: bad}
	p, err := domain.ProjectFromRepository(r, domain.Standard)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := domain.NewSnapshot([]domain.Project{p}, []domain.Concept{})
	if err != nil {
		t.Fatal(err)
	}
	entry := domain.MetadataEntry(inv.Projects[0], "budget")
	s := domain.EnrichedSnapshot{SchemaVersion: domain.EvidenceSchema, GeneratorVersion: domain.EvidenceGenerator, EvidenceMode: domain.PinnedEvidenceMode, Inventory: inv, Entries: []domain.EnrichedEntry{entry}}
	j := JSON{}
	if b, err := j.Encode(ctx, s); err == nil || b != nil || strings.Contains(err.Error(), bad) {
		t.Fatal("unsafe encode")
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	for _, b := range [][]byte{raw, bytes.ReplaceAll(raw, []byte("ghs_"), []byte("\\u0067hs_"))} {
		if _, err := j.Load(ctx, b); err == nil || strings.Contains(err.Error(), bad) {
			t.Fatal("unsafe load")
		}
	}
}
