package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestPreviewRejectsUnsafeInputs(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(root, "valid-stage")
	if code, _, e := cli(t, append(argsFor("generate"), "--out", stage)); code != 0 {
		t.Fatal(code, e)
	}
	paths := []string{application.ReadmePath, application.SVGPath, application.SnapshotPath, application.ManifestPath}
	before := map[string][]byte{}
	for _, p := range paths {
		before[p], err = os.ReadFile(filepath.Join(stage, p))
		if err != nil {
			t.Fatal(err)
		}
	}
	marked, err := os.ReadFile(fixtureReadme)
	if err != nil {
		t.Fatal(err)
	}
	projects, err := filepath.Abs(fixtureProjects)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "config-link.json")
	if err := os.Symlink(projects, link); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "config-dir-link")
	if err := os.Symlink(filepath.Dir(projects), alias); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(root, "big.json")
	if err := os.WriteFile(big, bytes.Repeat([]byte(" "), 65537), 0600); err != nil {
		t.Fatal(err)
	}
	type inputCase struct {
		name, flag, path string
		code             int
	}
	cases := []inputCase{
		{"config-symlink", "--projects", link, 2},
		{"config-ancestor", "--projects", filepath.Join(alias, filepath.Base(projects)), 2},
		{"config-directory", "--projects", root, 2},
		{"config-oversize", "--projects", big, 2},
	}
	// Reproduce both malformed boundary contexts from review, including
	// the START fence that previously removed its closing fence on render.
	const start = "<!-- PROFILE_SYNC:PROJECTS:START -->\n"
	const end = "<!-- PROFILE_SYNC:PROJECTS:END -->\n"
	for name, bad := range map[string]string{
		"fenced-start":    strings.Replace(string(marked), start, "```\n"+start+"```\n", 1),
		"comment-start":   strings.Replace(string(marked), start, "<!--\n"+start+"-->\n", 1),
		"fenced-end":      strings.Replace(string(marked), end, "~~~\n\n"+end, 1),
		"unclosed-html":   strings.Replace(string(marked), end, "<div>\n\n"+end, 1),
		"protected-drift": strings.Replace(string(marked), "## Technology", "## Technology updated", 1),
	} {
		p := filepath.Join(root, name+".md")
		if err := os.WriteFile(p, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		cases = append(cases, inputCase{name, "--readme", p, 1})
	}
	if mkfifo, err := exec.LookPath("mkfifo"); err == nil {
		p := filepath.Join(root, "config.fifo")
		if err := exec.Command(mkfifo, p).Run(); err != nil {
			t.Fatal(err)
		}
		cases = append(cases, inputCase{"config-fifo", "--projects", p, 2})
	} else {
		t.Log("mkfifo unavailable on this platform")
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, cmd := range []string{"plan", "generate", "validate"} {
				args := append(argsFor(cmd), tc.flag, tc.path)
				out := filepath.Join(root, fmt.Sprintf("%s-failed-stage", tc.name))
				if cmd == "generate" {
					args = append(args, "--out", out)
				} else if cmd == "validate" {
					args = append(args, "--out", stage)
				}
				type result struct {
					code int
					out  string
				}
				done := make(chan result, 1)
				go func() {
					var o, e bytes.Buffer
					code := run(context.Background(), args, &o, &e, func(string) string { panic("preview read environment token") }, noNetwork)
					done <- result{code, o.String()}
				}()
				select {
				case r := <-done:
					if r.code != tc.code || r.out != "" {
						t.Fatalf("%s accepted unsafe input: code=%d", cmd, r.code)
					}
				case <-time.After(2 * time.Second):
					t.Fatalf("%s blocked on unsafe input", cmd)
				}
				if _, err := os.Lstat(out); !os.IsNotExist(err) {
					t.Fatalf("%s created an unsafe stage", cmd)
				}
			}
			for _, p := range paths {
				after, err := os.ReadFile(filepath.Join(stage, p))
				if err != nil || !bytes.Equal(before[p], after) {
					t.Fatal("validate modified an existing stage", p, err)
				}
			}
		})
	}
}
