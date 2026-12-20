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
	return os.SameFile(a, b) && a.Mode() == b.Mode() && a.Size() == b.Size() &&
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
