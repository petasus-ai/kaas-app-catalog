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
	"github.com/petasus-ai/kaas-app-catalog/internal/digests"
	"github.com/petasus-ai/kaas-app-catalog/internal/importer"
	"github.com/petasus-ai/kaas-app-catalog/internal/level"
	"github.com/petasus-ai/kaas-app-catalog/internal/registry"
	"github.com/petasus-ai/kaas-app-catalog/internal/requires"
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
	// Digests are those of the images the charts and templates name.
	Digests digests.List
	// Rebuilt are the repositories of the images that have none.
	Rebuilt digests.Rebuilt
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
	ds, err := digests.Load(root)
	if err != nil {
		return nil, err
	}
	rb, err := digests.LoadRebuilt(root)
	if err != nil {
		return nil, err
	}
	return &Catalog{Charts: cs, Templates: ts, Config: cfg, Levels: ls, Digests: ds, Rebuilt: rb}, nil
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
		// The cluster gives a Service its address: on paper, one of the addresses for documentation.
		if o.Kind == "Service" && path == ".spec.clusterIP" {
			return "192.0.2.1", nil
		}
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
// that installs it, and lists the images, those an operator is told to start too; prefix is
// ${IMAGE_REGISTRY} in the templates.
func (c *Catalog) ImageList(prefix string) (*charts.ImageList, error) {
	images, levels := map[string]map[string]bool{}, map[string]string{}
	err := c.eachUse(prefix, func(u use) {
		for _, img := range u.images {
			if images[u.key] == nil {
				images[u.key] = map[string]bool{}
				levels[u.key] = string(u.owner)
			}
			images[u.key][img] = true
		}
	})
	if err != nil {
		return nil, err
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

// MirrorList is what a site mirrors: each image of the catalog with the least a cluster has to take
// for an app or a template to need it.
func (c *Catalog) MirrorList() (*charts.MirrorList, error) {
	needs := map[string]map[charts.Need]bool{}
	err := c.eachUse("", func(u use) {
		for _, img := range u.images {
			if needs[img] == nil {
				needs[img] = map[charts.Need]bool{}
			}
			needs[img][charts.Need{Level: string(u.level), GPU: u.gpu}] = true
		}
	})
	if err != nil {
		return nil, err
	}
	list := &charts.MirrorList{}
	for img, all := range needs {
		for n := range all {
			// One that another covers says nothing: a cluster that needs the image for n has it.
			covered := false
			for o := range all {
				covered = covered || o != n && level.Level(n.Level).Holds(level.Level(o.Level)) && (n.GPU || !o.GPU)
			}
			if covered {
				continue
			}
			m := charts.MirrorImage{Image: img, Digest: c.Digests[img], Rebuilt: c.Rebuilt.Has(img), Need: n}
			if registry.Kept(img) {
				list.Kept = append(list.Kept, m)
			} else {
				list.Images = append(list.Images, m)
			}
		}
	}
	list.Sort()
	return list, nil
}

// use is the images one render of a chart, or a template's manifest task, needs.
type use struct {
	// key names the chart, <name>-<version>, or the template, and owner is its level.
	key   string
	owner level.Level
	// level and gpu are what a cluster takes to need the images: the chart's own, or those of the
	// template that installs the chart, which may set a larger image.
	level  level.Level
	gpu    bool
	images []string
}

// eachUse renders each chart with its defaults, and with the values of each template task that
// installs it, and gives f the images of each; prefix is ${IMAGE_REGISTRY} in the templates.
func (c *Catalog) eachUse(prefix string, f func(use)) error {
	values := SampleValues
	values.ImageRegistry = prefix
	gpu := func(annotations map[string]string) bool {
		return requires.Parse(annotations[requires.Annotation]).Has(requires.GPU)
	}
	of := func(ch *chart.Chart, objs []charts.Object) use {
		l := c.Levels.Charts[ch.Name()]
		return use{key: ch.Name() + "-" + ch.Metadata.Version, owner: l, level: l, gpu: gpu(ch.Metadata.Annotations),
			images: charts.AllImages(ch, objs, prefix)}
	}
	for _, ch := range c.Charts {
		objs, err := charts.RenderWhole(ch, ch.Name(), "default", nil)
		if err != nil {
			return fmt.Errorf("%s with its defaults: %w", ch.Name(), err)
		}
		f(of(ch, objs))
	}
	for _, t := range c.Templates {
		rendered, err := c.RenderTemplate(t, values, nil)
		if err != nil {
			return fmt.Errorf("%s: %w", t.Name(), err)
		}
		l, g := c.Levels.Templates[t.SpecName()], gpu(t.Object.GetAnnotations())
		for _, r := range rendered {
			if r.Task.Helm == nil {
				// A manifest task's images are the template's own.
				f(use{key: t.Name(), owner: l, level: l, gpu: g, images: append(charts.Images(r.Objects), charts.Named(r.Objects)...)})
				continue
			}
			ch, _ := c.ChartFor(r.Task.Helm.App, r.Task.Helm.Version)
			u := of(ch, r.Objects)
			u.level, u.gpu = l, u.gpu || g
			f(u)
		}
	}
	return nil
}
