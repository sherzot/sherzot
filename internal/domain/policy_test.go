package domain

import (
	"reflect"
	"testing"
)

func TestClassificationPrecedence(t *testing.T) {
	p := Policy{FeaturedIDs: []int64{1}, InfrastructureIDs: []int64{2}}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id                       int64
		disabled, archived, fork bool
		want                     Category
	}{
		{1, true, true, true, Infrastructure}, {2, false, true, true, Infrastructure}, {1, false, true, true, Archived},
		{1, false, false, true, Forked}, {1, false, false, false, Featured}, {3, false, false, false, Standard},
	} {
		r := sampleRepository()
		r.ID = tc.id
		r.Disabled = tc.disabled
		r.Archived = tc.archived
		r.Fork = tc.fork
		got, err := p.Classify(r)
		if err != nil || got != tc.want {
			t.Fatalf("%#v: %v %v", tc, got, err)
		}
	}
	r := sampleRepository()
	r.Visibility = "private"
	if _, err := p.Classify(r); err == nil {
		t.Fatal("classified private")
	}
	if !reflect.DeepEqual(Categories(), []Category{Featured, Standard, Archived, Forked, Infrastructure}) {
		t.Fatal("order")
	}
	for _, p := range []Policy{{FeaturedIDs: []int64{0}}, {FeaturedIDs: []int64{1, 1}}, {FeaturedIDs: []int64{1}, InfrastructureIDs: []int64{1}}} {
		if p.Validate() == nil {
			t.Fatal("invalid policy accepted")
		}
	}
}
