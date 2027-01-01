package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/petasus-ai/kaas-app-catalog/internal/vendored"
)

type renovate struct {
	IgnorePaths    []string `json:"ignorePaths"`
	CustomManagers []struct {
		Files    []string `json:"managerFilePatterns"`
		Match    []string `json:"matchStrings"`
		DepName  string   `json:"depNameTemplate"`
		Describe string   `json:"description"`
	} `json:"customManagers"`
}

// Renovate looks for new versions of what .github/renovate.json finds in the files, and says nothing of the rest: an
// image or a chart written in another way would stay at its version for good. So each chart of others is found, and
// each image, unless its chart comes from others and names it itself.
func TestRenovateFindsEveryVersion(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(root, ".github/renovate.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config renovate
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	// The preset config:recommended leaves out every directory vendor, hack/vendor among them.
	if len(config.IgnorePaths) == 0 {
		t.Error("ignorePaths has to replace that of the preset, which has **/vendor/**")
	}
	found := map[string]bool{}
	var files []string
	for _, glob := range []string{"charts/*/values.yaml", "charts/*/templates/*", "charts/*/templates/*/*", "catalog/templates/*.yaml", vendored.Dir + "/*.yaml"} {
		some, err := filepath.Glob(filepath.Join(root, glob))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, some...)
	}
	for _, file := range files {
		rel, _ := filepath.Rel(root, file)
		for _, m := range config.CustomManagers {
			of := false
			for _, p := range m.Files {
				of = of || regexp.MustCompile(strings.Trim(p, "/")).MatchString(filepath.ToSlash(rel))
			}
			if info, err := os.Stat(file); !of || err != nil || info.IsDir() {
				continue
			}
			text, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range m.Match {
				re := regexp.MustCompile(s)
				for _, g := range re.FindAllStringSubmatch(string(text), -1) {
					name := m.DepName
					for i, group := range re.SubexpNames() {
						name = strings.ReplaceAll(name, "{{{"+group+"}}}", g[i])
						if m.DepName == "" && group == "depName" {
							name = g[i]
						}
					}
					found[name] = true
					if strings.HasPrefix(rel, vendored.Dir) {
						found[filepath.Base(rel)] = true
					}
				}
			}
		}
	}
	lists, err := vendored.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	others := map[string]bool{}
	for chart, list := range lists {
		for _, s := range list {
			if s.Local == "" {
				others[chart] = true
				if !found[chart+".yaml"] {
					t.Errorf("%s/%s.yaml: Renovate does not find %s: write a line # renovate: above it, as the other lists have", vendored.Dir, chart, s.Name)
				}
			}
		}
	}
	c := load(t)
	images, err := c.ImageList("")
	if err != nil {
		t.Fatal(err)
	}
	for key, list := range images.Images {
		name := key[:strings.LastIndex(key, "-")]
		for _, image := range list {
			repository := image[:strings.LastIndex(image, ":")]
			if !found[repository] && !others[name] {
				t.Errorf("%s: Renovate does not find %s: give it as registry, repository and tag, or add a pattern to .github/renovate.json", key, image)
			}
		}
	}
}
