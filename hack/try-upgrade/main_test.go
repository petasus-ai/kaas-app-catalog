package main

import (
	"encoding/json"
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

func TestLicenses(t *testing.T) {
	t.Parallel()
	got := parseLicenses([]byte(`[{"name":"LICENSE","sha":"1"},{"name":"LICENSE-ENTERPRISE","sha":"2"},{"name":"README.md","sha":"3"}]`))
	if len(got) != 2 || got["LICENSE"] != "1" || got["LICENSE-ENTERPRISE"] != "2" {
		t.Errorf("license files %v", got)
	}
	why := person(nil, []string{"redash"}, []string{"redash"}, "")
	if len(why) != 1 {
		t.Errorf("a chart that was not tried gives %v, want one reason", why)
	}
}

// An app that can be tried merges itself, and no other does.
func TestTheAppsThatMergeThemselvesAreTheTried(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(filepath.Join(root, ".github", "renovate.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		PackageRules []struct {
			MatchFileNames []string
			Automerge      bool
		}
	}
	if err := json.Unmarshal(text, &config); err != nil {
		t.Fatal(err)
	}
	merges := map[string]bool{}
	for _, rule := range config.PackageRules {
		for _, file := range rule.MatchFileNames {
			if app, ok := strings.CutPrefix(file, "charts/"); ok && rule.Automerge {
				merges[strings.TrimSuffix(app, "/values.yaml")] = true
			}
		}
	}
	cases, err := Cases(root)
	if err != nil {
		t.Fatal(err)
	}
	tried := map[string]bool{}
	for _, c := range cases {
		for _, app := range append(c.Covers, c.App) {
			tried[app] = app != "litellm" // its image is ours
		}
	}
	for app, yes := range tried {
		if yes != merges[app] {
			t.Errorf("%s is tried, and merges itself: %v (.github/renovate.json)", app, merges[app])
		}
	}
	for app := range merges {
		if !tried[app] {
			t.Errorf("%s merges itself, and %s has nothing for it", app, casesDir)
		}
	}
}
