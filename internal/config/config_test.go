package config

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestOwnerManagedConcepts(t *testing.T) {
	j, e := LoadProjects(projectsPath)
	if e != nil || len(j.Concepts) != 2 || j.Concepts[0].Key != "engineering-framework" || j.Concepts[1].Kind != "architecture_concept" {
		t.Fatal("owner concepts", e)
	}
	empty := `{"schema_version":1,"featured_ids":[],"infrastructure_ids":[],"concepts":[]}`
	if _, e := LoadProjects(file(t, empty)); e != nil {
		t.Fatal("P1 empty configuration not compatible")
	}
	for _, raw := range []string{
		`{"schema_version":1,"featured_ids":[],"infrastructure_ids":[],"concepts":[{"key":"a","title":"A","description":"B","kind":"owner_managed","url":"https://example.org"}]}`,
		`{"schema_version":1,"featured_ids":[],"infrastructure_ids":[],"concepts":[{"key":"a","title":"A","description":"B","kind":"owner_managed"},{"key":"a","title":"A","description":"B","kind":"owner_managed"}]}`,
		`{"schema_version":1,"featured_ids":[],"infrastructure_ids":[],"concepts":[{"key":"a","key":"b","title":"A","description":"B","kind":"owner_managed"}]}`,
	} {
		if _, e := LoadProjects(file(t, raw)); e == nil {
			t.Fatal("invalid concept accepted")
		}
	}
}

func TestConfigRegularInputs(t *testing.T) {
	raw := loadText(t, projectsPath)
	parent := t.TempDir()
	// Resolve platform system-temp aliases before testing caller paths.
	parent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(parent, "projects.json")
	if err := os.WriteFile(p, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadProjects(p); err != nil {
		t.Fatal("regular file rejected", err)
	}
	if _, err := LoadProjects(projectsPath); err != nil {
		t.Fatal("P1 relative path rejected", err)
	}
	link := filepath.Join(parent, "link.json")
	dir := filepath.Join(parent, "real")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "projects.json"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(parent, "alias")
	if err := os.Symlink(p, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	// Preserve the raw path instead of using Join, which would erase alias/...
	hiddenAlias := alias + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "projects.json"
	oversized := filepath.Join(parent, "oversized.json")
	if err := os.WriteFile(oversized, []byte(strings.Repeat(" ", maxConfigBytes+1)), 0600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", parent, link, filepath.Join(alias, "projects.json"), hiddenAlias, oversized, p + string(os.PathSeparator), filepath.Join(parent, "missing")} {
		if _, err := LoadProjects(bad); err == nil {
			t.Fatalf("unsafe config accepted: %q", bad)
		}
	}
	// The bound is inclusive and still permits valid JSON with whitespace.
	limit := filepath.Join(parent, "limit.json")
	if err := os.WriteFile(limit, []byte(raw+strings.Repeat(" ", maxConfigBytes-len(raw))), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadProjects(limit); err != nil {
		t.Fatal("exact size limit rejected", err)
	}
}

func TestConfigRejectsFIFO(t *testing.T) {
	mkfifo, err := exec.LookPath("mkfifo")
	if err != nil {
		t.Skip("mkfifo unavailable on this platform")
	}
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(parent, "config.fifo")
	if err := exec.Command(mkfifo, p).Run(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := LoadProjects(p)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("FIFO accepted")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("FIFO blocked configuration loader")
	}
}
