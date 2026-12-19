package discoveryjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/domain"
)

const MaxInput = 16 * 1024 * 1024

var ErrJSON = errors.New("invalid discovery JSON")

// unique verifies nested objects, duplicate keys, and depth before typed parsing.
func unique(d *json.Decoder, depth int) error {
	if depth > 32 {
		return ErrJSON
	}
	t, err := d.Token()
	if err != nil {
		return ErrJSON
	}
	switch t {
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			k, err := d.Token()
			key, ok := k.(string)
			if err != nil || !ok || seen[key] {
				return ErrJSON
			}
			seen[key] = true
			if err := unique(d, depth+1); err != nil {
				return err
			}
		}
		if t, err := d.Token(); err != nil || t != json.Delim('}') {
			return ErrJSON
		}
	case json.Delim('['):
		for d.More() {
			if err := unique(d, depth+1); err != nil {
				return err
			}
		}
		if t, err := d.Token(); err != nil || t != json.Delim(']') {
			return ErrJSON
		}
	}
	return nil
}
func exact(b []byte, keys ...string) (map[string]json.RawMessage, error) {
	var m map[string]json.RawMessage
	if json.Unmarshal(b, &m) != nil || len(m) != len(keys) {
		return nil, ErrJSON
	}
	for _, k := range keys {
		v, ok := m[k]
		if !ok || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return nil, ErrJSON
		}
	}
	return m, nil
}
func Decode(b []byte) (application.Discovery, error) {
	var result application.Discovery
	if len(b) > MaxInput || !utf8.Valid(b) {
		return result, ErrJSON
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := unique(d, 0); err != nil {
		return result, err
	}
	if _, err := d.Token(); err != io.EOF {
		return result, ErrJSON
	}
	m, err := exact(b, "schema_version", "groups")
	if err != nil {
		return result, err
	}
	var groups []json.RawMessage
	if json.Unmarshal(m["groups"], &groups) != nil || len(groups) != len(domain.Categories()) {
		return result, ErrJSON
	}
	count := 0
	for _, g := range groups {
		fields, err := exact(g, "category", "repositories")
		if err != nil {
			return result, err
		}
		var rows []json.RawMessage
		if json.Unmarshal(fields["repositories"], &rows) != nil || rows == nil {
			return result, ErrJSON
		}
		count += len(rows)
		if count > domain.MaxRepositories {
			return result, ErrJSON
		}
		for _, r := range rows {
			f, err := exact(r, "id", "owner_id", "owner", "name", "full_name", "description", "url", "default_branch", "language", "topics", "visibility", "archived", "fork", "disabled")
			if err != nil {
				return result, err
			}
			var topics []json.RawMessage
			if json.Unmarshal(f["topics"], &topics) != nil || topics == nil {
				return result, ErrJSON
			}
			for _, t := range topics {
				if bytes.Equal(bytes.TrimSpace(t), []byte("null")) {
					return result, ErrJSON
				}
			}
		}
	}
	d = json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&result) != nil {
		return application.Discovery{}, ErrJSON
	}
	return result, nil
}
