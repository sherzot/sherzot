package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sherzot/sherzot/internal/domain"
)

const APIVersion = "2026-03-10"

type Profile struct {
	SchemaVersion    int    `json:"schema_version"`
	Owner            string `json:"owner"`
	OwnerID          int64  `json:"owner_id"`
	APIVersion       string `json:"github_api_version"`
	PageSize         int    `json:"page_size"`
	MaxPages         int    `json:"max_pages"`
	RequestTimeout   int    `json:"request_timeout_seconds"`
	DiscoveryTimeout int    `json:"discovery_timeout_seconds"`
	MaxAttempts      int    `json:"max_attempts"`
	MaxResponseBytes int64  `json:"max_response_bytes"`
	MaxRepositories  int    `json:"max_repositories"`
}

type Projects struct {
	SchemaVersion     int              `json:"schema_version"`
	FeaturedIDs       []int64          `json:"featured_ids"`
	InfrastructureIDs []int64          `json:"infrastructure_ids"`
	Concepts          []domain.Concept `json:"concepts"`
}

func (p Projects) Policy() domain.Policy {
	return domain.Policy{FeaturedIDs: p.FeaturedIDs, InfrastructureIDs: p.InfrastructureIDs}
}

var errConfig = errors.New("invalid configuration")

func (p Profile) Validate() error {
	// The approved P1 discovery target and ceilings cannot be overridden.
	if p.SchemaVersion != 1 || p.Owner != "sherzot" || p.OwnerID != 102805587 || p.APIVersion != APIVersion ||
		p.PageSize < 1 || p.PageSize > 100 || p.MaxPages < 1 || p.MaxPages > 100 ||
		p.RequestTimeout < 1 || p.RequestTimeout > 15 || p.DiscoveryTimeout < 1 || p.DiscoveryTimeout > 120 ||
		p.MaxAttempts < 1 || p.MaxAttempts > 3 || p.MaxResponseBytes < 1 || p.MaxResponseBytes > 8388608 ||
		p.MaxRepositories < 1 || p.MaxRepositories > 10000 {
		return errConfig
	}
	return nil
}

func (p Projects) Validate() error {
	if p.SchemaVersion != 1 || p.FeaturedIDs == nil || p.InfrastructureIDs == nil || p.Concepts == nil || domain.ValidateConcepts(p.Concepts) != nil {
		return errConfig
	}
	return p.Policy().Validate()
}

// rejectDuplicateKeys checks nested objects as well as the root, with a depth limit.
func rejectDuplicateKeys(d *json.Decoder, depth int) error {
	if depth > 32 {
		return errConfig
	}
	t, err := d.Token()
	if err != nil {
		return errConfig
	}
	switch t {
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			k, err := d.Token()
			key, ok := k.(string)
			if err != nil || !ok || seen[key] {
				return errConfig
			}
			seen[key] = true
			if err := rejectDuplicateKeys(d, depth+1); err != nil {
				return err
			}
		}
		if t, err := d.Token(); err != nil || t != json.Delim('}') {
			return errConfig
		}
	case json.Delim('['):
		for d.More() {
			if err := rejectDuplicateKeys(d, depth+1); err != nil {
				return err
			}
		}
		if t, err := d.Token(); err != nil || t != json.Delim(']') {
			return errConfig
		}
	}
	return nil
}

func decode(data []byte, out any, keys []string) error {
	d := json.NewDecoder(bytes.NewReader(data))
	if err := rejectDuplicateKeys(d, 0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errConfig
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || len(fields) != len(keys) {
		return errConfig
	}
	for _, k := range keys {
		if v, ok := fields[k]; !ok || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return errConfig
		}
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return errConfig
	}
	return nil
}

const maxConfigBytes = 65536

// regularConfig checks the original path components before opening anything.
// Inspect before collapsing ".." so a symlink ancestor cannot be hidden by
// lexical cleaning. Ordinary relative paths (including ../..) still work.
// Keep configuration I/O independent of the output staging adapter.
func regularConfig(path string) (string, os.FileInfo, error) {
	if path == "" {
		return "", nil, errConfig
	}
	if !filepath.IsAbs(path) {
		wd, err := os.Getwd()
		if err != nil {
			return "", nil, errConfig
		}
		path = wd + string(os.PathSeparator) + path
	}
	volume := filepath.VolumeName(path)
	current := volume + string(os.PathSeparator)
	parts := strings.Split(filepath.ToSlash(path[len(volume):]), "/")
	for i, part := range parts {
		switch part {
		case "", ".":
			continue
		case "..":
			current = filepath.Dir(current)
		default:
			current = filepath.Join(current, part)
			info, err := os.Lstat(current)
			if err != nil || info.Mode()&os.ModeSymlink != 0 || i < len(parts)-1 && !info.IsDir() {
				return "", nil, errConfig
			}
		}
	}
	info, err := os.Lstat(current)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxConfigBytes {
		return "", nil, errConfig
	}
	return current, info, nil
}

func read(path string) ([]byte, error) {
	abs, inspected, err := regularConfig(path)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, errConfig
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(inspected, opened) || opened.Size() > maxConfigBytes {
		return nil, errConfig
	}
	b, err := io.ReadAll(io.LimitReader(f, maxConfigBytes+1))
	if err != nil || len(b) > maxConfigBytes {
		return nil, errConfig
	}
	return b, nil
}

func Load(profilePath, projectsPath string) (Profile, Projects, error) {
	var p Profile
	var j Projects
	b, err := read(profilePath)
	if err != nil {
		return p, j, err
	}
	if err = decode(b, &p, []string{"schema_version", "owner", "owner_id", "github_api_version", "page_size", "max_pages", "request_timeout_seconds", "discovery_timeout_seconds", "max_attempts", "max_response_bytes", "max_repositories"}); err != nil {
		return p, j, err
	}
	if err = p.Validate(); err != nil {
		return p, j, err
	}
	j, err = LoadProjects(projectsPath)
	return p, j, err
}

// LoadProjects supports offline preview without opening network configuration.
func LoadProjects(path string) (Projects, error) {
	var j Projects
	b, err := read(path)
	if err != nil {
		return j, err
	}
	if err = decode(b, &j, []string{"schema_version", "featured_ids", "infrastructure_ids", "concepts"}); err != nil {
		return j, err
	}
	return j, j.Validate()
}
