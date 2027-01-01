package models

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-app-catalog/internal/constants"
	"github.com/petasus-ai/kaas-app-catalog/internal/icons"
	"github.com/petasus-ai/kaas-app-catalog/internal/level"
	"github.com/petasus-ai/kaas-app-catalog/internal/vendored"
)

// category is the model apps' in the App Store.
const category = "AI/ML"

// EngineChart reads the versions of charts/vllm and of its vLLM, and the image, and those of charts/llama-cpp.
func EngineChart(root string) (On, error) {
	on, err := engineChart(root, Engine)
	if err != nil {
		return On{}, err
	}
	cpu, err := engineChart(root, CPUEngine)
	on.CPU = OnCPU{Chart: cpu.Chart, EngineVersion: cpu.EngineVersion, Image: cpu.Image, APIs: cpu.APIs}
	return on, err
}

func engineChart(root, engine string) (On, error) {
	data, err := os.ReadFile(filepath.Join(root, "charts", engine, "Chart.yaml"))
	if err != nil {
		return On{}, err
	}
	var c struct {
		Version    string `json:"version"`
		AppVersion string `json:"appVersion"`
	}
	if err := yaml.Unmarshal(data, &c); err != nil {
		return On{}, err
	}
	if data, err = os.ReadFile(filepath.Join(root, "charts", engine, "values.yaml")); err != nil {
		return On{}, err
	}
	var v struct {
		Image Image `json:"image"`
		Model struct {
			Exclude []string `json:"exclude"`
		} `json:"model"`
	}
	if err := yaml.Unmarshal(data, &v); err != nil {
		return On{}, err
	}
	if v.Image.Registry == "" || v.Image.Repository == "" || v.Image.Tag == "" {
		return On{}, fmt.Errorf("charts/%s has no image with a registry, a repository and a tag", engine)
	}
	apis, err := LoadAPIs(root, engine, c.AppVersion)
	return On{Chart: c.Version, EngineVersion: c.AppVersion, Image: v.Image, Exclude: v.Model.Exclude, APIs: apis}, err
}

// Made is what the model files make.
type Made struct {
	// Files are all files, by their path under the root: the charts with their copies of charts/vllm and charts/llama-cpp,
	// their lists for hack/vendor, and the catalog's settings with their lines in them.
	Files map[string]string
	// Charts are the names of the charts.
	Charts []string
	// Left are the options that are in no app, each with the reason.
	Left []string
	// Unasked are the charts whose card has no table of APIs: APIsDir has none of the model as it is now.
	Unasked []string
}

// Make makes the files of every model that has a profile which passed its test. It fails when the
// engine cannot run a model, whether that is in an app or not.
func Make(root string) (*Made, error) {
	all, err := Load(root)
	if err != nil {
		return nil, err
	}
	on, err := EngineChart(root)
	if err != nil {
		return nil, err
	}
	made := &Made{Files: map[string]string{}}
	if len(all) > 0 {
		checks, err := LoadEngine(root, Engine, on.EngineVersion)
		if err != nil {
			return nil, err
		}
		var bad []error
		for _, m := range all {
			bad = append(bad, checks.Refuses(m))
		}
		if err := errors.Join(bad...); err != nil {
			return nil, err
		}
	}
	var levels, categories []string
	for _, m := range all {
		options := m.Options(on)
		usable := m.CPU != nil
		for _, o := range options {
			usable = usable || o.Why == ""
			if o.Why != "" {
				made.Left = append(made.Left, fmt.Sprintf("%s, %s: %s", m.Name, o.Name, o.Why))
			}
		}
		// A name the catalog has for another app: the generator would write over it.
		if theirs, err := notOurs(root, m.Name); err != nil || theirs {
			return nil, errors.Join(err, fmt.Errorf("%s: charts/%[1]s is a chart that no model file made: give the model another name", m.Name))
		}
		if _, err := level.Parse(m.Level); err != nil {
			return nil, fmt.Errorf("%s: %w", m.Name, err)
		}
		// A missing logo shows before the test has passed.
		icon, err := icons.URI(root, "models", m.Icon)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", m.Name, err)
		}
		if !usable {
			continue
		}
		files, err := m.App(root, on, options, icon)
		if err != nil {
			return nil, err
		}
		for name, text := range files {
			made.Files[path.Join("charts", m.Name, name)] = text
		}
		made.Files[path.Join(vendored.Dir, m.Name+".yaml")] = fmt.Sprintf(generated, m.Name) + "- local: " + strings.Join(m.engineCharts(options), "\n- local: ") + "\n"
		made.Charts = append(made.Charts, m.Name)
		if (len(m.Profiles) > 0 && on.APIs.of(m) == nil) || (m.CPU != nil && on.CPU.APIs.find(m.cpuRequest().EngineRequest) == nil) {
			made.Unasked = append(made.Unasked, m.Name)
		}
		levels = append(levels, fmt.Sprintf("  %s: %s", m.Name, m.Level))
		categories = append(categories, fmt.Sprintf("  %s: %q", m.Name, category))
	}
	for file, lines := range map[string][]string{"catalog/levels.yaml": levels, "catalog/import-config.yaml": categories} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			return nil, err
		}
		text, err := putLines(string(data), lines)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		made.Files[file] = text
	}
	return made, nil
}

// engineCharts are the charts that the model's app wraps.
func (m *Model) engineCharts(options []Option) []string {
	var out []string
	if slices.ContainsFunc(options, func(o Option) bool { return o.Why == "" }) {
		out = append(out, Engine)
	}
	if m.CPU != nil {
		out = append(out, CPUEngine)
	}
	return out
}

// App is the whole chart of the model with the options, the copies of its engines' charts with it.
func (m *Model) App(root string, on On, options []Option, icon string) (map[string]string, error) {
	files, err := m.Files(on, options, icon)
	if err != nil {
		return nil, err
	}
	for _, engine := range m.engineCharts(options) {
		src := filepath.Join(root, "charts", engine)
		err = filepath.WalkDir(src, func(file string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(src, file)
			files[path.Join("charts", engine, filepath.ToSlash(rel))] = string(data)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

const (
	blockStart = "  # The model apps, by make models; do not edit these lines.\n"
	blockEnd   = "  # The end of the model apps.\n"
)

var block = regexp.MustCompile(`(?s)` + regexp.QuoteMeta(blockStart) + `(.*?)` + regexp.QuoteMeta(blockEnd))

// putLines puts the lines between the two comments of a file that hold those of the model apps.
func putLines(text string, lines []string) (string, error) {
	if len(block.FindAllString(text, -1)) != 1 {
		return "", fmt.Errorf("it has no one place for the model apps, between %q and %q", strings.TrimSpace(blockStart), strings.TrimSpace(blockEnd))
	}
	sort.Strings(lines)
	body := ""
	if len(lines) > 0 {
		body = strings.Join(lines, "\n") + "\n"
	}
	return block.ReplaceAllLiteralString(text, blockStart+body+blockEnd), nil
}

// OnDisk lists the charts under root that a model file made, by the annotation of a model.
func OnDisk(root string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(root, "charts", "*", "Chart.yaml"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var c struct {
			Annotations map[string]string `json:"annotations"`
		}
		if err := yaml.Unmarshal(data, &c); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if c.Annotations[constants.ModelAnnotationKey] != "" {
			out = append(out, filepath.Base(filepath.Dir(file)))
		}
	}
	return out, nil
}

func notOurs(root, name string) (bool, error) {
	if _, err := os.Stat(filepath.Join(root, "charts", name, "Chart.yaml")); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	ours, err := OnDisk(root)
	for _, o := range ours {
		if o == name {
			return false, err
		}
	}
	return true, err
}

// Lost are the charts under root that the model files make no more. A release may have had them, so
// they do not go by themselves.
func (made *Made) Lost(root string) ([]string, error) {
	have, err := OnDisk(root)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, name := range have {
		found := false
		for _, c := range made.Charts {
			found = found || c == name
		}
		if !found {
			out = append(out, name)
		}
	}
	return out, nil
}

// Stale lists the files under root that are not as the model files make them, those too many among them.
func (made *Made) Stale(root string) ([]string, error) {
	var out []string
	for _, name := range Paths(made.Files) {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if err != nil || string(data) != made.Files[name] {
			out = append(out, name)
		}
	}
	for _, name := range made.Charts {
		dir := filepath.Join(root, "charts", name)
		err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(root, file)
			if _, ok := made.Files[filepath.ToSlash(rel)]; !ok {
				out = append(out, filepath.ToSlash(rel))
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	lost, err := made.Lost(root)
	for _, name := range lost {
		out = append(out, path.Join("charts", name))
	}
	return out, err
}
