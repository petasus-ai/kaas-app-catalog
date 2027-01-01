package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-app-catalog/internal/bump"
	"github.com/petasus-ai/kaas-app-catalog/internal/vendored"
)

var versionSetting = regexp.MustCompile(`(?m)^[ \t]*(\w*[vV]ersion):[ \t]*"?v?(\d[^"\s]*\.[^"\s]+)"?[ \t]*$`)

// A chart's values may say the version of its image once more, such as rayVersion, and an operator then installs that
// version with images of another if only the tag moves. hack/bump moves both; a hand may forget one.
func TestVersionSettingsAreTheImages(t *testing.T) {
	t.Parallel()
	// Not of an image: the version of an app that Nextcloud downloads.
	others := map[string]bool{"nextcloud version": true}
	files, err := filepath.Glob(filepath.Join(root, "charts", "*", "values.yaml"))
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	for _, file := range files {
		chart := filepath.Base(filepath.Dir(file))
		text := readText(t, file)
		var meta struct{ AppVersion string }
		if err := yaml.Unmarshal([]byte(readText(t, filepath.Join(filepath.Dir(file), "Chart.yaml"))), &meta); err != nil {
			t.Fatal(err)
		}
		app := strings.TrimPrefix(meta.AppVersion, "v")
		for _, m := range versionSetting.FindAllStringSubmatch(text, -1) {
			key, version := m[1], m[2]
			if others[chart+" "+key] || version == app {
				continue
			}
			// 11.8 is the version of 11.8.10 too.
			of := regexp.MustCompile(`(^|[^\d.])` + regexp.QuoteMeta(version) + `($|[^\d])`)
			found := false
			for _, image := range taggedImages(t, text) {
				found = found || of.MatchString(image.tag)
			}
			if !found {
				t.Errorf("charts/%s/values.yaml: %s is %s, and neither the chart's appVersion %s nor an image has that version: they move together", chart, key, version, meta.AppVersion)
			}
		}
	}
}

// The images of a chart below the one a chart of others is, such as the controller kmcp of kagent's, come with the rights and the
// CustomResourceDefinitions of that chart's version. So Renovate leaves them alone (.github/renovate.json), hack/bump
// moves them with the chart, and they have the tag that the chart gives them.
func TestImagesOfChartsBelowMoveWithTheChart(t *testing.T) {
	t.Parallel()
	// A database that the chart below only starts: it has new versions of its own.
	alone := map[string]bool{"quay.io/petasus-ai/catalog/qdrant/qdrant": true}
	held := heldImages(t)
	lists, err := vendored.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for chart, list := range lists {
		file := filepath.Join(root, "charts", chart, "values.yaml")
		if _, err := os.Stat(file); err != nil {
			continue
		}
		var all, below []bump.File
		for _, s := range list {
			if s.Local != "" {
				continue
			}
			dir := filepath.Join(root, "charts", chart, "charts", s.Name)
			files, err := bump.ChartFiles(dir)
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, files...)
			if _, err := os.Stat(filepath.Join(dir, "charts")); err == nil {
				if files, err = bump.ChartFiles(filepath.Join(dir, "charts")); err != nil {
					t.Fatal(err)
				}
				below = append(below, files...)
			}
		}
		gives, givesBelow := bump.Tags(all), bump.Tags(below)
		for _, image := range taggedImages(t, readText(t, file)) {
			// One without a maker is put together in the chart's template, and Renovate does not see it.
			if image.tag == "" || !strings.Contains(image.name, "/") {
				continue
			}
			same := func(tag string) bool { return strings.TrimPrefix(image.tag, "v") == strings.TrimPrefix(tag, "v") }
			if held("charts/"+chart+"/values.yaml", image.name) {
				seen++
				if tag := bump.TagOf(gives, image.name); !same(tag) {
					t.Errorf("charts/%s: %s has the tag %s, and its chart gives %q: it moves only with the chart", chart, image.name, image.tag, tag)
				}
			} else if same(bump.TagOf(givesBelow, image.name)) && !alone[image.name] {
				t.Errorf("charts/%s: %s comes with a chart below that of others, and Renovate would move it alone: add it to the rule of .github/renovate.json for these", chart, image.name)
			}
		}
	}
	if seen == 0 {
		t.Error("no image is held: the rule of .github/renovate.json is not found")
	}
}

// heldImages says whether a rule of .github/renovate.json that turns updates off has the image in the file.
func heldImages(t *testing.T) func(file, image string) bool {
	t.Helper()
	var config struct {
		PackageRules []struct {
			Files    []string `json:"matchFileNames"`
			Packages []string `json:"matchPackageNames"`
			Enabled  *bool    `json:"enabled"`
		} `json:"packageRules"`
	}
	if err := json.Unmarshal([]byte(readText(t, filepath.Join(root, ".github/renovate.json"))), &config); err != nil {
		t.Fatal(err)
	}
	return func(file, image string) bool {
		for _, r := range config.PackageRules {
			if r.Enabled == nil || *r.Enabled || len(r.Files) == 0 || len(r.Packages) == 0 {
				continue
			}
			for _, f := range r.Files {
				for _, p := range r.Packages {
					if f == file && (p == image || strings.HasSuffix(p, "/**") && strings.HasPrefix(image, strings.TrimSuffix(p, "**"))) {
						return true
					}
				}
			}
		}
		return false
	}
}

type taggedImage struct{ name, tag string }

// taggedImages are the images in a chart's values that are given as repository and tag.
func taggedImages(t *testing.T, text string) []taggedImage {
	t.Helper()
	var values interface{}
	if err := yaml.Unmarshal([]byte(text), &values); err != nil {
		t.Fatal(err)
	}
	var out []taggedImage
	var walk func(v interface{})
	walk = func(v interface{}) {
		switch v := v.(type) {
		case map[string]interface{}:
			if repository, _ := v["repository"].(string); repository != "" {
				if registry, _ := v["registry"].(string); registry != "" {
					repository = registry + "/" + repository
				}
				tag, _ := v["tag"].(string)
				out = append(out, taggedImage{repository, tag})
			}
			for _, x := range v {
				walk(x)
			}
		case []interface{}:
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(values)
	return out
}

func readText(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
