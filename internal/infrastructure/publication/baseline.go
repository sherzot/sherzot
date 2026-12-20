// Package publication reads only the fixed local baseline projection. It
// does not establish Git provenance or provide publication capabilities.
package publication

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/domain"
)

var ErrBaseline = errors.New("invalid or changed local preflight input")

type observed struct {
	info os.FileInfo
	data []byte
}

func same(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	as, aok := a.Sys().(*syscall.Stat_t)
	bs, bok := b.Sys().(*syscall.Stat_t)
	return aok && bok && as.Uid == bs.Uid && as.Gid == bs.Gid && as.Nlink == bs.Nlink &&
		os.SameFile(a, b) && a.Mode() == b.Mode() && a.Size() == b.Size() &&
		a.ModTime().Equal(b.ModTime())
}

// ExactPath also rejects symlink components and noncanonical lexical paths.
func ExactPath(path string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsRune(path, 0) {
		return false
	}
	resolved, err := filepath.EvalSymlinks(path)
	return err == nil && resolved == path
}

func regular(info os.FileInfo, mode os.FileMode, max int) bool {
	if !info.Mode().IsRegular() || info.Mode() != mode || info.Size() <= 0 || info.Size() > int64(max) {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1
}

// read records every existing parent and the observed absence of missing
// directories/files, refusing symlinks instead of following them. OpenRoot
// confines all relative accesses; NONBLOCK prevents a swapped FIFO from
// blocking open; NOFOLLOW refuses a swapped final symlink.
func read(ctx context.Context, root *os.Root, path string, limit int, mode os.FileMode, records map[string]observed, optional bool) ([]byte, error) {
	if ctx.Err() != nil {
		return nil, ErrBaseline
	}
	parts := strings.Split(path, "/")
	for i := 1; i < len(parts); i++ {
		dir := strings.Join(parts[:i], "/")
		st, err := root.Lstat(dir)
		if optional && os.IsNotExist(err) {
			records[dir] = observed{}
			return nil, nil
		}
		if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return nil, ErrBaseline
		}
		records[dir] = observed{info: st}
	}
	st, err := root.Lstat(path)
	if optional && os.IsNotExist(err) {
		records[path] = observed{}
		return nil, nil
	}
	if err != nil || !regular(st, mode, limit) {
		return nil, ErrBaseline
	}
	f, err := root.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, ErrBaseline
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !same(st, opened) || !regular(opened, mode, limit) {
		return nil, ErrBaseline
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	after, statErr := f.Stat()
	if err != nil || statErr != nil || len(data) != int(st.Size()) || !same(st, after) || !regular(after, mode, limit) || ctx.Err() != nil {
		return nil, ErrBaseline
	}
	records[path] = observed{st, data}
	return data, nil
}

// LocalBaseline holds inspected bytes and filesystem identities for recheck.
type LocalBaseline struct {
	root     string
	records  map[string]observed
	Contents application.PublicationBaseline
}

func openDir(path string) (*os.Root, os.FileInfo, error) {
	if !ExactPath(path) {
		return nil, nil, ErrBaseline
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, nil, ErrBaseline
	}
	st, err := root.Stat(".")
	outside, outerErr := os.Lstat(path)
	if err != nil || outerErr != nil || !st.IsDir() || !same(st, outside) {
		root.Close()
		return nil, nil, ErrBaseline
	}
	return root, st, nil
}

func ReadBaseline(ctx context.Context, path string) (LocalBaseline, error) {
	r, info, err := openDir(path)
	if err != nil {
		return LocalBaseline{}, ErrBaseline
	}
	defer r.Close()
	records := map[string]observed{".": {info: info}}
	a, err := read(ctx, r, application.ReadmePath, application.MaxReadme, 0644, records, false)
	if err != nil {
		return LocalBaseline{}, err
	}
	b, err := read(ctx, r, application.SVGPath, application.MaxSVG, 0644, records, true)
	if err != nil {
		return LocalBaseline{}, err
	}
	c, err := read(ctx, r, application.SnapshotPath, domain.MaxEvidenceBytes, 0644, records, true)
	if err != nil || (b == nil) != (c == nil) {
		return LocalBaseline{}, ErrBaseline
	}
	return LocalBaseline{path, records, application.PublicationBaseline{Readme: a, SVG: b, Snapshot: c}}, nil
}

func equalRecords(a, b map[string]observed) bool {
	if len(a) != len(b) {
		return false
	}
	for path, v := range a {
		w, ok := b[path]
		if !ok || !same(v.info, w.info) || !bytes.Equal(v.data, w.data) {
			return false
		}
	}
	return true
}

func (b LocalBaseline) Recheck(ctx context.Context) error {
	n, err := ReadBaseline(ctx, b.root)
	if err != nil || !equalRecords(b.records, n.records) {
		return ErrBaseline
	}
	return nil
}

// LocalEnrichment is an observed standalone canonical-input file, not stage
// content. The codec validates its bytes separately.
type LocalEnrichment struct {
	path    string
	records map[string]observed
	Data    []byte
}

func ReadEnrichment(ctx context.Context, path string) (LocalEnrichment, error) {
	if !ExactPath(path) {
		return LocalEnrichment{}, ErrBaseline
	}
	r, info, err := openDir(filepath.Dir(path))
	if err != nil {
		return LocalEnrichment{}, ErrBaseline
	}
	defer r.Close()
	name := filepath.Base(path)
	st, err := r.Lstat(name)
	if err != nil || (st.Mode().Perm() != 0600 && st.Mode().Perm() != 0644) {
		return LocalEnrichment{}, ErrBaseline
	}
	records := map[string]observed{".": {info: info}}
	b, err := read(ctx, r, name, domain.MaxEvidenceBytes, st.Mode().Perm(), records, false)
	if err != nil {
		return LocalEnrichment{}, err
	}
	return LocalEnrichment{path, records, b}, nil
}

func (e LocalEnrichment) Recheck(ctx context.Context) error {
	n, err := ReadEnrichment(ctx, e.path)
	if err != nil || !equalRecords(e.records, n.records) {
		return ErrBaseline
	}
	return nil
}

// LocalStage binds each expected file and directory to a bounded observed
// identity and exact bytes. This detects drift between observations, not
// arbitrary concurrent same-UID changes after the final check.
type LocalStage struct {
	root      string
	records   map[string]observed
	candidate application.Candidate
}

func StageEntryPolicy(info os.FileInfo, directory bool, uid uint32) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uid {
		return false
	}
	if directory {
		return info.Mode() == os.ModeDir|0700
	}
	return info.Mode() == 0600 && stat.Nlink == 1
}

// directory reads at most the expected entries plus one. Unlike a recursive
// walk it does not allocate proportional to untrusted directory contents.
func stageDirectory(ctx context.Context, root *os.Root, path string, expected []string) (os.FileInfo, error) {
	if ctx.Err() != nil {
		return nil, ErrBaseline
	}
	st, err := root.Lstat(path)
	if err != nil || !StageEntryPolicy(st, true, uint32(os.Geteuid())) {
		return nil, ErrBaseline
	}
	f, err := root.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, ErrBaseline
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !same(st, opened) || !StageEntryPolicy(opened, true, uint32(os.Geteuid())) {
		return nil, ErrBaseline
	}
	entries, err := f.ReadDir(len(expected) + 1)
	if (err != nil && !errors.Is(err, io.EOF)) || len(entries) != len(expected) {
		return nil, ErrBaseline
	}
	names := make(map[string]bool, len(expected))
	for _, name := range expected {
		names[name] = true
	}
	for _, e := range entries {
		if !names[e.Name()] || e.Type()&os.ModeSymlink != 0 {
			return nil, ErrBaseline
		}
	}
	after, err := f.Stat()
	if err != nil || !same(st, after) || ctx.Err() != nil {
		return nil, ErrBaseline
	}
	return st, nil
}

func ReadStage(ctx context.Context, path string, c application.Candidate) (LocalStage, error) {
	canonical, err := application.NewCandidate(c.Artifacts)
	if err != nil || !bytes.Equal(canonical.Manifest, c.Manifest) || !ExactPath(path) {
		return LocalStage{}, ErrBaseline
	}
	// Stage must remain outside any checkout, as in the P3 stage policy.
	for d := path; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil || !os.IsNotExist(err) {
			return LocalStage{}, ErrBaseline
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	r, info, err := openDir(path)
	if err != nil {
		return LocalStage{}, ErrBaseline
	}
	defer r.Close()
	records := map[string]observed{}
	dirs := []struct {
		path  string
		names []string
	}{
		{".", []string{"README.md", "assets", "data", "manifest.json"}},
		{"assets", []string{"profile-sync"}},
		{"assets/profile-sync", []string{"featured.svg"}},
		{"data", []string{"profile-sync"}},
		{"data/profile-sync", []string{"snapshot.json"}},
	}
	for _, d := range dirs {
		st, err := stageDirectory(ctx, r, d.path, d.names)
		if err != nil || (d.path == "." && !same(st, info)) {
			return LocalStage{}, ErrBaseline
		}
		records[d.path] = observed{info: st}
	}
	artifacts := append(canonical.Artifacts, application.Artifact{Path: application.ManifestPath, Content: canonical.Manifest})
	for _, a := range artifacts {
		limit := application.ArtifactLimit(a.Path)
		if a.Path == application.SnapshotPath {
			limit = domain.MaxEvidenceBytes
		}
		seen := map[string]observed{}
		data, err := read(ctx, r, a.Path, limit, 0600, seen, false)
		if err != nil || !bytes.Equal(data, a.Content) || !StageEntryPolicy(seen[a.Path].info, false, uint32(os.Geteuid())) {
			return LocalStage{}, ErrBaseline
		}
		for key, v := range seen {
			if old, ok := records[key]; ok && !same(old.info, v.info) {
				return LocalStage{}, ErrBaseline
			}
			records[key] = v
		}
	}
	// Re-observe entry sets and metadata after reading all four files.
	for _, d := range dirs {
		st, err := stageDirectory(ctx, r, d.path, d.names)
		if err != nil || !same(st, records[d.path].info) {
			return LocalStage{}, ErrBaseline
		}
	}
	for _, a := range artifacts {
		st, err := r.Lstat(a.Path)
		if err != nil || !same(st, records[a.Path].info) || !StageEntryPolicy(st, false, uint32(os.Geteuid())) {
			return LocalStage{}, ErrBaseline
		}
	}
	return LocalStage{path, records, canonical}, nil
}

func (s LocalStage) Recheck(ctx context.Context) error {
	n, err := ReadStage(ctx, s.root, s.candidate)
	if err != nil || !equalRecords(s.records, n.records) || ctx.Err() != nil {
		return ErrBaseline
	}
	return nil
}
