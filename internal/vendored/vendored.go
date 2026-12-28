// Package vendored reads the lists of the charts the catalog takes from others, or from itself,
// as subcharts: hack/vendor/charts/<chart>.yaml, one list for each chart of charts/ that has any.
// hack/vendor fetches what they name, and the catalog's tests check that charts/ holds it.
package vendored

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"sigs.k8s.io/yaml"
)

// Dir is where the lists are, under the repository's top.
const Dir = "hack/vendor/charts"

// Subchart is one subchart, charts/<chart>/charts/<name>.
type Subchart struct {
	// Name and Version are the subchart's, as its Chart.yaml has them.
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
	// URL is the package's address, https:// or, without the version, oci://.
	URL string `json:"url,omitempty"`
	// SHA256 is the package's digest.
	SHA256 string `json:"sha256,omitempty"`
	// Drop are the subcharts to take out, with the dependencies that name them: Bitnami's, and
	// what the catalog has another chart for.
	Drop []string `json:"drop,omitempty"`
	// Remove are other files to take out, such as tests and examples: paths in the chart.
	Remove []string `json:"remove,omitempty"`
	// Trim are globs of files, paths in the chart, whose descriptions go: those of large
	// CustomResourceDefinitions, as a release must fit in a Secret. Only kubectl explain has them.
	Trim []string `json:"trim,omitempty"`
	// Patches are changes to the chart, files beside the list, for git apply in the chart's folder.
	Patches []string `json:"patches,omitempty"`
	// Local is a chart of the catalog's own to copy instead, such as postgresql.
	Local string `json:"local,omitempty"`
}

// Is is the name of the subchart's folder.
func (s Subchart) Is() string {
	if s.Local != "" {
		return s.Local
	}
	return s.Name
}

// Load reads every list under root, by chart.
func Load(root string) (map[string][]Subchart, error) {
	files, err := filepath.Glob(filepath.Join(root, Dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	out := map[string][]Subchart{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var list []Subchart
		if err := yaml.UnmarshalStrict(data, &list); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		for _, s := range list {
			if s.Local == "" && (s.Name == "" || s.Version == "" || s.URL == "" || len(s.SHA256) != 64) {
				return nil, fmt.Errorf("%s: %s needs a name, a version, a url and a sha256", file, s.Name)
			}
		}
		out[strings.TrimSuffix(filepath.Base(file), ".yaml")] = list
	}
	return out, nil
}
