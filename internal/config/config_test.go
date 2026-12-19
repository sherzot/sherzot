package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const profilePath = "../../config/profile.json"
const projectsPath = "../../config/projects.json"

func file(t *testing.T, s string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(s), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}
func loadText(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLoad(t *testing.T) {
	p, j, err := Load(profilePath, projectsPath)
	if err != nil || p.APIVersion != APIVersion || len(j.Policy().FeaturedIDs) != 2 {
		t.Fatalf("config %v", err)
	}
	original := loadText(t, profilePath)
	for _, bad := range []string{
		"{", "null", "[]", original + "{}", strings.Replace(original, `"schema_version": 1`, `"schema_version": 1,"schema_version": 1`, 1),
		strings.Replace(original, `"page_size": 100`, `"page_size": 101`, 1),
		strings.Replace(original, `"page_size": 100`, `"page_size": null`, 1),
		strings.Replace(original, `"page_size": 100`, `"Page_Size": 100`, 1),
		strings.Replace(original, `"page_size": 100,`, "", 1),
		strings.Replace(original, `"page_size": 100`, `"page_size": "100"`, 1),
		strings.Replace(original, `"owner": "sherzot"`, `"owner": {"x":1,"x":2}`, 1),
		strings.Repeat("[", 34) + strings.Repeat("]", 34),
		strings.Repeat(" ", 65537),
	} {
		if _, _, err := Load(file(t, bad), projectsPath); err == nil {
			t.Fatalf("accepted %.100s", bad)
		}
	}
	for _, bad := range []string{`{}`, `{"schema_version":1,"featured_ids":[1,1],"infrastructure_ids":[],"concepts":[]}`,
		`{"schema_version":1,"featured_ids":[],"infrastructure_ids":[],"concepts":[{}]}`,
		`{"schema_version":2,"featured_ids":[],"infrastructure_ids":[],"concepts":[]}`} {
		if _, _, err := Load(profilePath, file(t, bad)); err == nil {
			t.Fatal("accepted invalid projects")
		}
	}
	if _, _, err := Load("missing", projectsPath); err == nil {
		t.Fatal("missing profile")
	}
	if _, _, err := Load(profilePath, "missing"); err == nil {
		t.Fatal("missing projects")
	}
	if _, err := read(t.TempDir()); err == nil {
		t.Fatal("read directory")
	}
}

func TestDuplicateScanner(t *testing.T) {
	for _, raw := range []string{`{"a": [1, {"k":true,"k":false}]}`, `{"a":[1,}`, `{"a":`, `{"a":1`, `{"a":[1`} {
		var out struct {
			A any `json:"a"`
		}
		if decode(bytes.TrimSpace([]byte(raw)), &out, []string{"a"}) == nil {
			t.Fatalf("invalid %s", raw)
		}
	}
}
