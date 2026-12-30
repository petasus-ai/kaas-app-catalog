// Package icons puts the catalog's icons (catalog/icons) where the App Store reads them: a chart's
// logo in the icon of its Chart.yaml, and a stack template's drawing in its annotation
// catalog.petasus.io/icon, each as a data URI, as a closed site's browser may reach no address
// outside it. The files hold the logo or the drawing alone: the console draws the frame, colored
// for the area.
package icons

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/petasus-ai/kaas-app-catalog/internal/constants"
)

// Dir is where the files are: apps/<chart>.webp, .png or .svg, templates/<spec.name>.svg, and
// models/<name>, which the model files name (internal/models).
const Dir = "catalog/icons"

// MaxSize is the most an icon's file may have: every app's icon is in the App Store's list.
const MaxSize = 12 << 10

// Areas are the areas a template may be of; the console has a color for each.
var Areas = map[string]bool{"ai": true, "database": true, "data": true, "devops": true, "platform": true, "web": true}

var types = map[string]string{".webp": "image/webp", ".png": "image/png", ".svg": "image/svg+xml"}

var (
	modelLine    = regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(constants.ModelAnnotationKey) + `:`)
	chartLine    = regexp.MustCompile(`(?m)^icon:.*$`)
	templateLine = regexp.MustCompile(`(?m)^(\s+)` + regexp.QuoteMeta(constants.IconAnnotationKey) + `:.*$`)
	specName     = regexp.MustCompile(`(?m)^  name: ([a-z0-9-]+)$`)
)

// URI is the icon of the name as a data URI; kind is apps, templates or models.
func URI(root, kind, name string) (string, error) {
	files, err := filepath.Glob(filepath.Join(root, Dir, kind, name+".*"))
	if err != nil {
		return "", err
	}
	if len(files) != 1 {
		return "", fmt.Errorf("%s has %d files for %s, want one", filepath.Join(Dir, kind), len(files), name)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		return "", err
	}
	typ := types[filepath.Ext(files[0])]
	if typ == "" || (kind == "templates" && typ != types[".svg"]) {
		return "", fmt.Errorf("%s: not a type of icon the catalog takes", files[0])
	}
	if len(data) > MaxSize {
		return "", fmt.Errorf("%s has %d bytes, over %d", files[0], len(data), MaxSize)
	}
	return "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// Files are the files that hold icons, each with the text it should have.
func Files(root string) (map[string]string, error) {
	out := map[string]string{}
	charts, err := filepath.Glob(filepath.Join(root, "charts", "*", "Chart.yaml"))
	if err != nil {
		return nil, err
	}
	for _, file := range charts {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		// The chart of a model has its icon from make models, as models share the logo of their maker.
		if modelLine.Match(data) {
			continue
		}
		if err := put(out, root, file, "apps", filepath.Base(filepath.Dir(file)), chartLine, "icon: "); err != nil {
			return nil, err
		}
	}
	templates, err := filepath.Glob(filepath.Join(root, "catalog", "templates", "*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(templates)
	for _, file := range templates {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		_, spec, _ := strings.Cut(string(data), "\nspec:\n")
		m := specName.FindStringSubmatch(spec)
		if m == nil {
			return nil, fmt.Errorf("%s has no spec.name", file)
		}
		if err := put(out, root, file, "templates", m[1], templateLine, "${1}"+constants.IconAnnotationKey+": "); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func put(out map[string]string, root, file, kind, name string, line *regexp.Regexp, key string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	uri, err := URI(root, kind, name)
	if err != nil {
		return err
	}
	if n := len(line.FindAllString(string(data), -1)); n != 1 {
		return fmt.Errorf("%s has %d lines for its icon, want one", file, n)
	}
	out[file] = line.ReplaceAllString(string(data), key+uri)
	return nil
}
