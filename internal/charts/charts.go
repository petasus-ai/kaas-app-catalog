// Package charts packages, renders and inspects the catalog's charts (charts/): the image's
// build packages them (hack/package-charts), the image list comes from their renders
// (hack/images, release/catalog-images.yaml), and the catalog's tests check them.
package charts

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/chartutil"
	"helm.sh/helm/v3/pkg/engine"
	"sigs.k8s.io/yaml"
)

// LoadAll loads every chart directory of dir, by name.
func LoadAll(dir string) (map[string]*chart.Chart, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]*chart.Chart{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		c, err := loader.LoadDir(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		if c.Name() != e.Name() {
			return nil, fmt.Errorf("the chart in %s is named %s", e.Name(), c.Name())
		}
		out[c.Name()] = c
	}
	return out, nil
}

// Package writes the chart as <name>-<version>.tgz into dir and returns its path.
func Package(c *chart.Chart, dir string) (string, error) {
	if err := c.Validate(); err != nil {
		return "", err
	}
	return chartutil.Save(c, dir)
}

// Object is a rendered object, as a map.
type Object map[string]interface{}

// Kind, Name and Namespace of the object.
func (o Object) Kind() string { s, _ := o["kind"].(string); return s }
func (o Object) Name() string { return o.meta("name") }
func (o Object) Namespace() string {
	return o.meta("namespace")
}
func (o Object) meta(key string) string {
	m, _ := o["metadata"].(map[string]interface{})
	s, _ := m[key].(string)
	return s
}

// Render renders the chart as release name in namespace, with values over its defaults, as
// Helm installs it on a cluster where lookup finds nothing (a first install).
func Render(c *chart.Chart, name, namespace string, values map[string]interface{}) ([]Object, error) {
	opts := chartutil.ReleaseOptions{Name: name, Namespace: namespace, Revision: 1, IsInstall: true}
	vals, err := chartutil.ToRenderValues(c, values, opts, chartutil.DefaultCapabilities)
	if err != nil {
		return nil, err
	}
	files, err := engine.Render(c, vals)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(files))
	for f := range files {
		names = append(names, f)
	}
	sort.Strings(names)
	var out []Object
	for _, f := range names {
		if !strings.HasSuffix(f, ".yaml") && !strings.HasSuffix(f, ".yml") {
			continue
		}
		for _, doc := range splitYAML(files[f]) {
			obj := Object{}
			if err := yaml.Unmarshal([]byte(doc), &obj); err != nil {
				return nil, fmt.Errorf("%s: %w", f, err)
			}
			if len(obj) == 0 {
				continue
			}
			if obj.Kind() == "" {
				return nil, fmt.Errorf("%s: an object without a kind", f)
			}
			out = append(out, obj)
		}
	}
	return out, nil
}

// ParseManifest reads a manifest task's objects; one without a namespace is the project's, as
// the stack controller applies it there.
func ParseManifest(text, project string) ([]Object, error) {
	var out []Object
	for _, doc := range splitYAML(text) {
		obj := Object{}
		if err := yaml.Unmarshal([]byte(doc), &obj); err != nil {
			return nil, err
		}
		if len(obj) == 0 {
			continue
		}
		if obj.Namespace() == "" {
			m, _ := obj["metadata"].(map[string]interface{})
			if m == nil {
				m = map[string]interface{}{}
				obj["metadata"] = m
			}
			m["namespace"] = project
		}
		out = append(out, obj)
	}
	return out, nil
}

func splitYAML(s string) []string {
	var docs []string
	for _, d := range strings.Split("\n"+s, "\n---") {
		if strings.TrimSpace(d) != "" {
			docs = append(docs, d)
		}
	}
	return docs
}

// Images lists the images of the objects' pod templates, sorted, once each.
func Images(objs []Object) []string {
	seen := map[string]bool{}
	for _, o := range objs {
		spec := podSpec(o)
		for _, key := range []string{"initContainers", "containers", "ephemeralContainers"} {
			list, _ := spec[key].([]interface{})
			for _, c := range list {
				if m, ok := c.(map[string]interface{}); ok {
					if img, ok := m["image"].(string); ok && img != "" {
						seen[img] = true
					}
				}
			}
		}
	}
	out := make([]string, 0, len(seen))
	for img := range seen {
		out = append(out, img)
	}
	sort.Strings(out)
	return out
}

// podSpec is the pod spec of a pod or of a workload's pod template, or nil.
func podSpec(o Object) map[string]interface{} {
	spec, _ := o["spec"].(map[string]interface{})
	switch o.Kind() {
	case "Pod":
		return spec
	case "CronJob":
		jt, _ := spec["jobTemplate"].(map[string]interface{})
		spec, _ = jt["spec"].(map[string]interface{})
	}
	tpl, _ := spec["template"].(map[string]interface{})
	ps, _ := tpl["spec"].(map[string]interface{})
	return ps
}

// Bitnami lists what of Bitnami's the chart holds, at any depth: a subchart of one of the names
// Gitea's chart bundles, a dependency from Bitnami's repository, or a chart that names Bitnami
// in its metadata. The catalog redistributes none.
func Bitnami(c *chart.Chart) []string {
	var found []string
	var walk func(c *chart.Chart, path string)
	walk = func(c *chart.Chart, path string) {
		md := c.Metadata
		for _, s := range append([]string{md.Home, md.Icon}, md.Sources...) {
			if strings.Contains(strings.ToLower(s), "bitnami") {
				found = append(found, path+": names "+s)
			}
		}
		for _, d := range md.Dependencies {
			if strings.Contains(strings.ToLower(d.Repository), "bitnami") {
				found = append(found, path+": depends on "+d.Name+" from "+d.Repository)
			}
		}
		for _, sub := range c.Dependencies() {
			switch sub.Name() {
			case "postgresql", "postgresql-ha", "valkey", "valkey-cluster", "common":
				found = append(found, path+": the subchart "+sub.Name())
			}
			walk(sub, path+"/charts/"+sub.Name())
		}
	}
	walk(c, c.Name())
	return found
}

// ImageList is release/catalog-images.yaml: the images of the catalog's charts at their own
// registries, for a site to mirror under the prefix it gives the add-on (imageRegistry).
type ImageList struct {
	// Images maps a chart, <name>-<version>, to its images.
	Images map[string][]string `json:"images"`
	// Levels maps each key of Images to the level of its chart or template: a site mirrors
	// the images of the levels it offers.
	Levels map[string]string `json:"levels"`
}

// Marshal writes the list, with a header saying how it is made.
func (l *ImageList) Marshal() ([]byte, error) {
	data, err := yaml.Marshal(l)
	if err != nil {
		return nil, err
	}
	header := "# The images of the catalog's charts, as they are rendered with their defaults and with\n" +
		"# the values of the stack templates that install them. Made by make images (hack/images);\n" +
		"# go test checks it. A site mirrors each under one prefix, <prefix><image>, such as\n" +
		"# edgespray's Harbor project kaas-catalog, and gives the prefix to the add-on (imageRegistry).\n" +
		"# levels has the level of each (catalog/levels.yaml): a site mirrors the levels it offers,\n" +
		"# each with the ones before it.\n"
	return append([]byte(header), data...), nil
}
