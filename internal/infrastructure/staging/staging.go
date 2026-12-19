package staging

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/sherzot/sherzot/internal/application"
)

var ErrStage = errors.New("invalid or incomplete preview stage")

type Store struct{}

// Require an absolute, clean, real path. Reject repository checkouts even
// when the caller's working directory is elsewhere. Root APIs confine
// filesystem operations; stage creation is exclusive and private.
func realDir(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return ErrStage
	}
	r, err := filepath.EvalSymlinks(path)
	if err != nil || r != path {
		return ErrStage
	}
	st, err := os.Stat(path)
	if err != nil || !st.IsDir() {
		return ErrStage
	}
	for d := path; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil || !os.IsNotExist(err) {
			return ErrStage
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	return nil
}
func files(c application.Candidate) ([]application.Artifact, error) {
	expected, err := application.NewCandidate(c.Artifacts)
	if err != nil || !bytes.Equal(expected.Manifest, c.Manifest) {
		return nil, ErrStage
	}
	return append(expected.Artifacts, application.Artifact{Path: application.ManifestPath, Content: expected.Manifest}), nil
}
func (Store) Write(ctx context.Context, path string, c application.Candidate) error {
	as, err := files(c)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == filepath.Dir(path) {
		return ErrStage
	}
	parent := filepath.Dir(path)
	if err := realDir(parent); err != nil {
		return err
	}
	pr, err := os.OpenRoot(parent)
	if err != nil {
		return ErrStage
	}
	defer pr.Close()
	name := filepath.Base(path)
	if err = pr.Mkdir(name, 0700); err != nil {
		return ErrStage
	}
	root, err := pr.OpenRoot(name)
	if err != nil {
		return ErrStage
	}
	defer root.Close()
	// Manifest last is the completion record. Failure leaves the private
	// incomplete staging directory for owner inspection; never delete it.
	for _, a := range as {
		if err := ctx.Err(); err != nil {
			return err
		}
		if dir := filepath.Dir(a.Path); dir != "." {
			if err := root.MkdirAll(dir, 0700); err != nil {
				return ErrStage
			}
		}
		if err := exclusive(root, a); err != nil {
			return err
		}
	}
	return nil
}
func exclusive(root *os.Root, a application.Artifact) error {
	// No preexisting file/link or caller-chosen internal path is accepted.
	for dir := filepath.Dir(a.Path); dir != "."; dir = filepath.Dir(dir) {
		info, err := root.Lstat(dir)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return ErrStage
		}
	}
	f, err := root.OpenFile(a.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return ErrStage
	}
	n, e := f.Write(a.Content)
	closeErr := f.Close()
	if e != nil || closeErr != nil || n != len(a.Content) {
		return ErrStage
	}
	return nil
}
func (Store) Validate(ctx context.Context, path string, c application.Candidate) error {
	as, err := files(c)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := realDir(path); err != nil {
		return err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return ErrStage
	}
	defer root.Close()
	want := map[string][]byte{}
	dirs := map[string]bool{".": true}
	for _, a := range as {
		want[a.Path] = a.Content
		for d := filepath.ToSlash(filepath.Dir(a.Path)); d != "."; d = filepath.ToSlash(filepath.Dir(d)) {
			dirs[d] = true
		}
	}
	count := 0
	err = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return ErrStage
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return ErrStage
		}
		if d.IsDir() {
			if !dirs[path] {
				return ErrStage
			}
			return nil
		}
		expected, ok := want[path]
		if !ok || !d.Type().IsRegular() {
			return ErrStage
		}
		f, err := root.Open(path)
		if err != nil {
			return ErrStage
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() || st.Size() != int64(len(expected)) {
			return ErrStage
		}
		b, err := io.ReadAll(io.LimitReader(f, int64(application.ArtifactLimit(path))+1))
		if err != nil || !bytes.Equal(b, expected) {
			return ErrStage
		}
		count++
		return nil
	})
	if err != nil || count != len(want) {
		return ErrStage
	}
	return nil
}

// ReadInput is bounded and read-only. Reject symlink paths, devices,
// directories, and replacement of the inspected regular file.
func ReadInput(path string, max int) ([]byte, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, ErrStage
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil || real != abs {
		return nil, ErrStage
	}
	if strings.ContainsRune(abs, 0) {
		return nil, ErrStage
	}
	st, err := os.Lstat(abs)
	if err != nil || !st.Mode().IsRegular() || st.Size() > int64(max) {
		return nil, ErrStage
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, ErrStage
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) || !opened.Mode().IsRegular() {
		return nil, ErrStage
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil || len(b) > max {
		return nil, ErrStage
	}
	return b, nil
}
