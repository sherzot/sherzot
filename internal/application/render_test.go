package application

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/sherzot/sherzot/internal/domain"
)

func discovery() Discovery {
	d := Discovery{SchemaVersion: 1, Groups: []Group{}}
	for _, c := range domain.Categories() {
		d.Groups = append(d.Groups, Group{c, []domain.Repository{}})
	}
	d.Groups[0].Repositories = append(d.Groups[0].Repositories, repo(1, "nexora"))
	d.Groups[1].Repositories = append(d.Groups[1].Repositories, repo(2, "a"), repo(3, "b"))
	return d
}
func input() RenderInput {
	return RenderInput{Discovery: discovery(), Policy: domain.Policy{FeaturedIDs: []int64{1}}, Concepts: []domain.Concept{}}
}
func TestPreviewIdentity(t *testing.T) {
	ctx := context.Background()
	in := input()
	a, e := BuildSnapshot(ctx, in.Discovery, in.Policy, in.Concepts)
	if e != nil {
		t.Fatal(e)
	}
	d := in.Discovery
	d.Groups[1].Repositories[0], d.Groups[1].Repositories[1] = d.Groups[1].Repositories[1], d.Groups[1].Repositories[0]
	d.Groups[0], d.Groups[4] = d.Groups[4], d.Groups[0]
	b, e := BuildSnapshot(ctx, d, in.Policy, in.Concepts)
	if e != nil || !reflect.DeepEqual(a, b) {
		t.Fatal("canonical")
	}
	in = input()
	in.Discovery.Groups[0].Repositories[0] = repo(1, "renamed")
	b, e = BuildSnapshot(ctx, in.Discovery, in.Policy, in.Concepts)
	if e != nil || b.Projects[0].RepositoryID != 1 || b.Projects[0].Category != domain.Featured {
		t.Fatal("rename")
	}
	in.Discovery.Groups[0].Repositories = []domain.Repository{}
	b, e = BuildSnapshot(ctx, in.Discovery, in.Policy, in.Concepts)
	if e != nil || len(b.Projects) != 2 {
		t.Fatal("stale inventory")
	}
}
func TestPreviewInvalid(t *testing.T) {
	for _, edit := range []func(*RenderInput){
		func(i *RenderInput) { i.Discovery.SchemaVersion = 2 }, func(i *RenderInput) { i.Discovery.Groups = i.Discovery.Groups[:1] },
		func(i *RenderInput) { i.Policy.FeaturedIDs = []int64{0} }, func(i *RenderInput) { i.Discovery.Groups[0].Category = "unknown" },
		func(i *RenderInput) { i.Discovery.Groups[1].Category = domain.Featured }, func(i *RenderInput) { i.Discovery.Groups[4].Repositories = nil },
		func(i *RenderInput) { i.Discovery.Groups[0].Repositories[0].Visibility = "private" }, func(i *RenderInput) { i.Discovery.Groups[0].Repositories[0].Visibility = "internal" },
		func(i *RenderInput) { i.Discovery.Groups[0].Repositories[0].Visibility = "" }, func(i *RenderInput) { i.Discovery.Groups[0].Repositories[0].OwnerID = 3 },
		func(i *RenderInput) { i.Discovery.Groups[0].Repositories[0].Owner = "other" }, func(i *RenderInput) { i.Discovery.Groups[1].Repositories[1] = repo(2, "dup") },
		func(i *RenderInput) { i.Discovery.Groups[1].Repositories[1] = repo(3, "A") }, func(i *RenderInput) { i.Discovery.Groups[0].Repositories[0].Archived = true },
		func(i *RenderInput) { i.Discovery.Groups[0].Repositories[0].Description = "\x00" },
	} {
		in := input()
		edit(&in)
		if _, e := BuildSnapshot(context.Background(), in.Discovery, in.Policy, in.Concepts); e == nil {
			t.Fatal("invalid discovery")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	in := input()
	if _, e := BuildSnapshot(ctx, in.Discovery, in.Policy, in.Concepts); e == nil {
		t.Fatal("cancelled")
	}
}

type fakeCodec struct{ encode, load bool }

func (f fakeCodec) Encode(_ context.Context, s domain.Snapshot) ([]byte, error) {
	if f.encode {
		return nil, errors.New("test")
	}
	return json.Marshal(s)
}
func (f fakeCodec) Load(_ context.Context, b []byte) (s domain.Snapshot, e error) {
	if f.load {
		return s, errors.New("test")
	}
	e = json.Unmarshal(b, &s)
	return
}

type fakeRender struct{ fail, short bool }

func (f fakeRender) Render(context.Context, []byte, domain.Snapshot) ([]Artifact, error) {
	if f.fail {
		return nil, errors.New("test")
	}
	if f.short {
		return nil, nil
	}
	return artifacts()[:0:0], nil
}

type goodRender struct{}

func (goodRender) Render(context.Context, []byte, domain.Snapshot) ([]Artifact, error) {
	return []Artifact{{ReadmePath, []byte("r")}, {SVGPath, []byte("s")}}, nil
}
func TestPreviewPorts(t *testing.T) {
	for _, p := range []Preview{{}, {fakeRender{}, fakeCodec{encode: true}}, {fakeRender{}, fakeCodec{load: true}}, {fakeRender{fail: true}, fakeCodec{}}, {fakeRender{short: true}, fakeCodec{}}} {
		if _, e := p.Plan(context.Background(), input()); e == nil {
			t.Fatal("invalid candidate")
		}
	}
	p := Preview{goodRender{}, fakeCodec{}}
	c, e := p.Plan(context.Background(), input())
	if e != nil || len(c.Artifacts) != 3 {
		t.Fatal(e)
	}
	in := input()
	in.Discovery.SchemaVersion = 0
	if _, e := p.Plan(context.Background(), in); e == nil {
		t.Fatal("invalid input")
	}
}
