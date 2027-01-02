package publish

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-catalog/internal/feed"
)

// withdrawnFile has the versions that the catalog takes back. A repository without it takes none back.
const withdrawnFile = "withdrawn.yaml"

// withdrawn reads the versions that the catalog takes back, and refuses it when a stack template of the list installs one that
// goes.
func withdrawn(root string, templates []feed.Template) ([]feed.Withdrawn, error) {
	list, err := readWithdrawn(root)
	if err != nil {
		return nil, err
	}
	gone := func(chart, template, version string) bool {
		return slices.ContainsFunc(list, func(w feed.Withdrawn) bool {
			return w.Chart == chart && w.Template == template && w.Version == version
		})
	}
	var wrong []string
	for _, t := range templates {
		for _, a := range t.Apps {
			if gone(a.Chart, "", a.Version) && !gone("", t.Name, t.Version) {
				wrong = append(wrong, fmt.Sprintf("the stack template %s %s installs %s %s: give it another version of the chart, or withdraw it too", t.Name, t.Version, a.Chart, a.Version))
			}
		}
	}
	if len(wrong) > 0 {
		return nil, fmt.Errorf("catalog/%s: %s", withdrawnFile, strings.Join(wrong, "; "))
	}
	return list, nil
}

// unpublished says which of the versions were never published, most likely for a mistake in the name or the version. Of a template
// it knows the name alone: the published list has only the newest version.
func unpublished(list []feed.Withdrawn, index *feed.Index, templates []feed.Template) error {
	var wrong []string
	for _, w := range list {
		if w.Chart != "" && index.Get(w.Chart, w.Version) == nil {
			wrong = append(wrong, fmt.Sprintf("the chart %s %s was never published", w.Chart, w.Version))
		}
		if w.Template != "" && !slices.ContainsFunc(templates, func(t feed.Template) bool { return t.Name == w.Template }) {
			wrong = append(wrong, "no stack template "+w.Template+" is published")
		}
	}
	if len(wrong) > 0 {
		return fmt.Errorf("catalog/%s: %s", withdrawnFile, strings.Join(wrong, "; "))
	}
	return nil
}

func readWithdrawn(root string) ([]feed.Withdrawn, error) {
	data, err := os.ReadFile(filepath.Join(root, "catalog", withdrawnFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var file struct {
		Withdrawn []feed.Withdrawn `json:"withdrawn"`
	}
	if err := yaml.UnmarshalStrict(data, &file); err != nil {
		return nil, fmt.Errorf("catalog/%s: %w", withdrawnFile, err)
	}
	for _, w := range file.Withdrawn {
		if (w.Chart == "") == (w.Template == "") || w.Version == "" || w.Reason == "" {
			return nil, fmt.Errorf("catalog/%s: each has a chart or a template, a version and a reason, and this one does not: %+v", withdrawnFile, w)
		}
	}
	return file.Withdrawn, nil
}
