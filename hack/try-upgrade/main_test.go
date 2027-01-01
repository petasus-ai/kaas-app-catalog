package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const root = "../.."

func TestChoose(t *testing.T) {
	t.Parallel()
	cases := []Case{{App: "gitea"}, {App: "kagent", Covers: []string{"kagent-crds"}}}
	tries, without := Choose(cases, []string{"kagent", "kagent-crds", "redash"})
	if len(tries) != 1 || tries[0].App != "kagent" {
		t.Errorf("tries %v, want kagent once", tries)
	}
	if !slices.Equal(without, []string{"redash"}) {
		t.Errorf("without a try %v, want redash", without)
	}
}

// A command that reads its input must not take the rest of the script with it.
func TestAScriptRunsToItsEnd(t *testing.T) {
	t.Parallel()
	if err := bash("set -e\ncat > /dev/null\nexit 3\n"); err == nil {
		t.Error("the script ended at the command that reads its input, and passed")
	}
}

func TestCases(t *testing.T) {
	t.Parallel()
	cases, err := Cases(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatalf("no case in %s", casesDir)
	}
	lib, err := os.ReadFile(filepath.Join(root, casesDir, "lib.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		dir := filepath.Join(root, casesDir, c.App)
		for _, app := range slices.Concat([]string{c.App}, c.Covers, c.First) {
			if chartOf(root, app).Version == "" {
				t.Errorf("%s: there is no chart %s", dir, app)
			}
		}
		// What a try puts in, and what it looks for after the upgrade.
		for _, name := range []string{"seed.sh", "check.sh"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
				t.Errorf("%s: %v", c.App, err)
			}
		}
		files, _ := filepath.Glob(filepath.Join(dir, "*"))
		for _, file := range files {
			name := filepath.Base(file)
			switch {
			case slices.Contains([]string{"seed.sh", "check.sh", "prepare.sh"}, name):
				text, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				if out, err := exec.Command("bash", "-nc", string(lib)+"\n"+string(text)).CombinedOutput(); err != nil {
					t.Errorf("%s: %s", file, out)
				}
			case name == "case.yaml":
			default:
				app, ok := strings.CutSuffix(name, ".values.yaml")
				if !ok || app != c.App && !slices.Contains(c.First, app) {
					t.Errorf("%s: nothing reads it", file)
				}
			}
		}
	}
	if _, err := probeImage(root); err != nil {
		t.Error(err)
	}
}
