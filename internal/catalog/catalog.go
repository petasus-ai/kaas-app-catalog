// Package catalog is the catalog as this repository holds it: the charts (charts/), the stack
// templates (catalog/templates), the import's settings (catalog/import-config.yaml) and the
// level of each item (catalog/levels.yaml). It installs a template's tasks on paper, without a
// cluster, for the catalog's checks (test/catalog) and its image list (hack/images).
package catalog

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"helm.sh/helm/v3/pkg/chart"

	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
	"github.com/petasus-ai/kaas-app-catalog/internal/importer"
	"github.com/petasus-ai/kaas-app-catalog/internal/level"
	"github.com/petasus-ai/kaas-app-catalog/internal/templates"
)

// SampleValues fill the placeholders of a cluster with a domain and HTTPS, whose images come
// from their own registries.
var SampleValues = templates.Values{
	RouteDomain: "c1.example.org",
	RouteScheme: "https",
}

// Catalog is the repository's catalog.
type Catalog struct {
	Charts    map[string]*chart.Chart
	Templates []*templates.Template
	Config    *importer.Config
	Levels    *level.Levels
}

// Load reads the catalog under root, the repository's top.
func Load(root string) (*Catalog, error) {
	cs, err := charts.LoadAll(filepath.Join(root, "charts"))
	if err != nil {
		return nil, err
	}
	ts, err := templates.Load(filepath.Join(root, "catalog", "templates"))
	if err != nil {
		return nil, err
	}
	cfg, err := importer.LoadConfig(filepath.Join(root, "catalog", "import-config.yaml"))
	if err != nil {
		return nil, err
	}
	ls, err := level.Load(filepath.Join(root, "catalog", "levels.yaml"))
	if err != nil {
		return nil, err
	}
	return &Catalog{Charts: cs, Templates: ts, Config: cfg, Levels: ls}, nil
}

// ChartFor is the chart the App Store has as the app of the name, at the version.
func (c *Catalog) ChartFor(app, version string) (*chart.Chart, error) {
	for _, ch := range c.Charts {
		if c.Config.AppName(ch) == app {
			if ch.Metadata.Version != version {
				return nil, fmt.Errorf("the app %s is at version %s in charts/, not %s: a template names a version the catalog no longer has",
					app, ch.Metadata.Version, version)
			}
			return ch, nil
		}
	}
	return nil, fmt.Errorf("the catalog has no app %s", app)
}

// TaskRender is a task as it would install.
type TaskRender struct {
	Task    templates.Task
	Project string
	// Objects are the chart's objects (a Helm task) or the manifest's (a manifest task).
	Objects []charts.Object
}

// RenderTemplate installs the template's tasks on paper, in their order: the placeholders
// filled with v, the parameters their defaults or samples, each Helm task's chart rendered
// with its values, and each task's outputs read from the objects it would make.
func (c *Catalog) RenderTemplate(t *templates.Template, v templates.Values, samples map[string]interface{}) ([]TaskRender, error) {
	obj, err := templates.Fill(t.Object, v)
	if err != nil {
		return nil, err
	}
	params, err := templates.Parameters(obj, samples)
	if err != nil {
		return nil, err
	}
	tasks, err := templates.Tasks(obj)
	if err != nil {
		return nil, err
	}
	outputs := map[string]map[string]interface{}{}
	var out []TaskRender
	for _, task := range tasks {
		// A task sees the outputs of the tasks it depends on, and no others.
		up := templates.Upstream(tasks, task)
		visible := map[string]map[string]interface{}{}
		for name := range up {
			visible[name] = outputs[name]
		}
		data := templates.Data{Values: params, Outputs: visible}
		r := TaskRender{Task: task}
		switch {
		case task.Helm != nil:
			r.Project = task.Helm.Project
			ch, err := c.ChartFor(task.Helm.App, task.Helm.Version)
			if err != nil {
				return nil, fmt.Errorf("task %s: %w", task.Name, err)
			}
			values, err := templates.RenderValues(task.Helm.Values, data)
			if err != nil {
				return nil, fmt.Errorf("task %s: %w", task.Name, err)
			}
			r.Objects, err = charts.Render(ch, task.Helm.ReleaseName, task.Helm.Project, values)
			if err != nil {
				return nil, fmt.Errorf("task %s: %s with its values: %w", task.Name, ch.Name(), err)
			}
		case task.Manifest != nil:
			r.Project = task.Manifest.Project
			text, err := templates.RenderManifest(task.Manifest.Manifest, data)
			if err != nil {
				return nil, fmt.Errorf("task %s: %w", task.Name, err)
			}
			r.Objects, err = charts.ParseManifest(text, task.Manifest.Project)
			if err != nil {
				return nil, fmt.Errorf("task %s: %w", task.Name, err)
			}
		default:
			return nil, fmt.Errorf("task %s: neither a Helm nor a manifest task", task.Name)
		}
		outputs[task.Name] = map[string]interface{}{}
		for _, o := range task.Outputs {
			val, err := readOutput(r.Objects, o)
			if err != nil {
				return nil, fmt.Errorf("task %s, output %s: %w", task.Name, o.Name, err)
			}
			outputs[task.Name][o.Name] = val
		}
		out = append(out, r)
	}
	return out, nil
}

// readOutput reads the output from the task's objects: the object of its kind, name and
// namespace, and the field at its path (.a.b).
func readOutput(objs []charts.Object, o templates.Output) (interface{}, error) {
	for _, obj := range objs {
		if obj.Kind() != o.Kind || obj.Name() != o.ObjectName || obj.Namespace() != o.Namespace {
			continue
		}
		var cur interface{} = map[string]interface{}(obj)
		path := strings.Trim(o.JSONPath, "{}")
		for _, key := range strings.Split(strings.TrimPrefix(path, "."), ".") {
			m, ok := cur.(map[string]interface{})
			if !ok {
				return nil, fmt.Errorf("%s %s/%s has nothing at %s", o.Kind, o.Namespace, o.ObjectName, o.JSONPath)
			}
			if cur, ok = m[key]; !ok {
				return nil, fmt.Errorf("%s %s/%s has nothing at %s", o.Kind, o.Namespace, o.ObjectName, o.JSONPath)
			}
		}
		if cur == nil || cur == "" {
			return nil, fmt.Errorf("%s %s/%s has an empty %s", o.Kind, o.Namespace, o.ObjectName, o.JSONPath)
		}
		return cur, nil
	}
	return nil, fmt.Errorf("the task makes no %s %s/%s", o.Kind, o.Namespace, o.ObjectName)
}

// ImageList renders each chart with its defaults, and with the values of each template task
// that installs it, and lists the images, those an operator is told to start too; registry is
// ${IMAGE_REGISTRY} in the templates.
func (c *Catalog) ImageList(registry string) (*charts.ImageList, error) {
	values := SampleValues
	values.ImageRegistry = registry
	images, levels := map[string]map[string]bool{}, map[string]string{}
	addKey := func(key string, l level.Level, objs []charts.Object, not ...string) {
		for _, img := range append(charts.Images(objs), charts.Named(objs, not...)...) {
			if images[key] == nil {
				images[key] = map[string]bool{}
				levels[key] = string(l)
			}
			images[key][img] = true
		}
	}
	add := func(ch *chart.Chart, objs []charts.Object) {
		var not []string
		for _, n := range strings.Fields(ch.Metadata.Annotations[charts.NotImages]) {
			not = append(not, n, registry+n)
		}
		addKey(ch.Name()+"-"+ch.Metadata.Version, c.Levels.Charts[ch.Name()], objs, not...)
	}
	for _, ch := range c.Charts {
		objs, err := charts.Render(ch, ch.Name(), "default", nil)
		if err != nil {
			return nil, fmt.Errorf("%s with its defaults: %w", ch.Name(), err)
		}
		add(ch, objs)
	}
	for _, t := range c.Templates {
		rendered, err := c.RenderTemplate(t, values, nil)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t.Name(), err)
		}
		for _, r := range rendered {
			if r.Task.Helm == nil {
				// A manifest task's images are the template's own.
				addKey(t.Name(), c.Levels.Templates[t.SpecName()], r.Objects)
				continue
			}
			ch, _ := c.ChartFor(r.Task.Helm.App, r.Task.Helm.Version)
			add(ch, r.Objects)
		}
	}
	list := &charts.ImageList{Images: map[string][]string{}, Levels: levels}
	for key, set := range images {
		for img := range set {
			list.Images[key] = append(list.Images[key], img)
		}
		sort.Strings(list.Images[key])
	}
	return list, nil
}
