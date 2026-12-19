package github

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/sherzot/sherzot/internal/domain"
)

type ownerDTO struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}
type repositoryDTO struct {
	ID            int64    `json:"id"`
	Owner         ownerDTO `json:"owner"`
	Name          string   `json:"name"`
	FullName      string   `json:"full_name"`
	Description   string   `json:"description"`
	HTMLURL       string   `json:"html_url"`
	DefaultBranch string   `json:"default_branch"`
	Language      string   `json:"language"`
	Topics        []string `json:"topics"`
	Visibility    *string  `json:"visibility"`
	Private       *bool    `json:"private"`
	Archived      bool     `json:"archived"`
	Fork          bool     `json:"fork"`
	Disabled      bool     `json:"disabled"`
}

// decodePage rejects ambiguous duplicate keys before decoding typed visibility
// and identity fields. Unknown GitHub fields are tolerated, but invalid UTF-8,
// malformed JSON, excessive nesting and duplicate case-insensitive keys are not.
func decodePage(body []byte) ([]repositoryDTO, error) {
	if !utf8.Valid(body) {
		return nil, ErrResponse
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	if err := uniqueValue(d, 0); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, ErrResponse
	}
	var rows []repositoryDTO
	if err := json.Unmarshal(body, &rows); err != nil || rows == nil {
		return nil, ErrResponse
	}
	return rows, nil
}

func uniqueValue(d *json.Decoder, depth int) error {
	if depth > 64 {
		return ErrResponse
	}
	token, err := d.Token()
	if err != nil {
		return ErrResponse
	}
	switch token {
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			t, err := d.Token()
			key, ok := t.(string)
			lower := strings.ToLower(key)
			if err != nil || !ok || seen[lower] {
				return ErrResponse
			}
			// The identity/visibility contract names are exact, not aliases.
			switch lower {
			case "id", "owner", "login", "visibility", "private":
				if key != lower {
					return ErrResponse
				}
			}
			seen[lower] = true
			if err := uniqueValue(d, depth+1); err != nil {
				return err
			}
		}
		if t, err := d.Token(); err != nil || t != json.Delim('}') {
			return ErrResponse
		}
	case json.Delim('['):
		for d.More() {
			if err := uniqueValue(d, depth+1); err != nil {
				return err
			}
		}
		if t, err := d.Token(); err != nil || t != json.Delim(']') {
			return ErrResponse
		}
	}
	return nil
}

// Visibility must be explicitly present and consistent; never infer public.
func (d repositoryDTO) public() (bool, error) {
	if d.Visibility == nil || d.Private == nil || d.ID <= 0 {
		return false, ErrVisibility
	}
	switch *d.Visibility {
	case "public":
		if !*d.Private {
			return true, nil
		}
	case "private", "internal":
		if *d.Private {
			return false, nil
		}
	}
	return false, ErrVisibility
}

func (d repositoryDTO) repository(c *Client) (domain.Repository, bool, error) {
	public, err := d.public()
	if err != nil || !public {
		return domain.Repository{}, false, err
	}
	if d.Owner.ID <= 0 || d.Owner.Login == "" {
		return domain.Repository{}, false, ErrResponse
	}
	if d.Owner.ID != c.profile.OwnerID || !strings.EqualFold(d.Owner.Login, c.profile.Owner) {
		return domain.Repository{}, false, nil
	}
	r := domain.Repository{ID: d.ID, OwnerID: d.Owner.ID, Owner: d.Owner.Login, Name: d.Name, FullName: d.FullName, Description: d.Description,
		URL: d.HTMLURL, DefaultBranch: d.DefaultBranch, Language: d.Language, Topics: d.Topics, Visibility: "public", Archived: d.Archived, Fork: d.Fork, Disabled: d.Disabled}
	r, err = r.Normalize()
	if err != nil {
		return domain.Repository{}, false, ErrResponse
	}
	return r, true, nil
}
