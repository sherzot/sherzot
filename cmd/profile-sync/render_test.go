package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sherzot/sherzot/internal/application"
	"github.com/sherzot/sherzot/internal/config"
)

const fixtureDiscovery = "../../testdata/renderer/discovery.json"
const fixtureReadme = "../../testdata/renderer/README.marked.md"
const fixtureProjects = "../../config/projects.json"

func argsFor(cmd string) []string {
	return []string{cmd, "--discovery", fixtureDiscovery, "--readme", fixtureReadme, "--projects", fixtureProjects}
}
func noNetwork(config.Profile, string) (application.RepositorySource, error) {
	panic("preview accessed network source")
}
func cli(t *testing.T, args []string) (int, string, string) {
	t.Helper()
	var o, e bytes.Buffer
	code := run(context.Background(), args, &o, &e, func(string) string { panic("preview read environment token") }, noNetwork)
	return code, o.String(), e.String()
}
func TestPreviewCLI(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	code, planned, e := cli(t, argsFor("plan"))
	if code != 0 || !strings.Contains(planned, `"preview_only":true`) {
		t.Fatal(code, e)
	}
	files, err := os.ReadDir(root)
	if err != nil || len(files) != 0 {
		t.Fatal("plan wrote stage")
	}
	for _, dir := range []string{a, b} {
		code, out, e := cli(t, append(argsFor("generate"), "--out", dir))
		if code != 0 || out != planned {
			t.Fatal(code, e)
		}
		code, out, e = cli(t, append(argsFor("validate"), "--out", dir))
		if code != 0 || out != planned {
			t.Fatal(code, e)
		}
	}
	if code, _, _ := cli(t, append(argsFor("generate"), "--out", a)); code != 1 {
		t.Fatal("overwrite")
	}
	if err := os.WriteFile(filepath.Join(a, application.ReadmePath), []byte("tamper"), 0600); err != nil {
		t.Fatal(err)
	}
	if code, o, _ := cli(t, append(argsFor("validate"), "--out", a)); code != 1 || o != "" {
		t.Fatal("tamper")
	}
}
func TestPreviewCLIErrors(t *testing.T) {
	for _, args := range [][]string{
		{"plan"}, {"plan", "--bad"}, {"generate", "--discovery", fixtureDiscovery}, {"validate", "--discovery", fixtureDiscovery},
		append(argsFor("plan"), "--out", "/tmp/no-write"), {"plan", "--discovery", "missing", "--projects", fixtureProjects},
		{"plan", "--discovery", fixtureDiscovery, "--projects", "missing"},
		{"plan", "--discovery", fixtureDiscovery, "--projects", fixtureProjects, "--readme", "missing"},
		{"plan", "--discovery", fixtureReadme, "--projects", fixtureProjects},
	} {
		if code, o, _ := cli(t, args); code != 2 || o != "" {
			t.Fatal("usage", args, code)
		}
	}
	if code, o, _ := cli(t, []string{"plan", "--discovery", fixtureDiscovery, "--projects", fixtureProjects, "--readme", fixtureDiscovery}); code != 1 || o != "" {
		t.Fatal("invalid marker")
	}
	if code := run(context.Background(), argsFor("plan"), badWriter{}, &bytes.Buffer{}, func(string) string { return "" }, noNetwork); code != 1 {
		t.Fatal("output failure")
	}
}
