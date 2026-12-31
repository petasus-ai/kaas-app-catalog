// Package charts packages, renders and inspects the catalog's charts (charts/): the image's
// build packages them (hack/package-charts), the image list comes from their renders
// (hack/images, release/catalog-images.yaml), and the catalog's tests check them.
package charts

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
// Helm installs it on a cluster where lookup finds nothing (a first install). An object without a
// namespace has the release's.
func Render(c *chart.Chart, name, namespace string, values map[string]interface{}) ([]Object, error) {
	// It takes the subcharts out that the values turn off, of the chart itself.
	c = clone(c)
	if err := chartutil.ProcessDependenciesWithMerge(c, values); err != nil {
		return nil, err
	}
	return RenderWhole(c, name, namespace, values)
}

// RenderWhole is Render with every subchart, also those the values turn off: for the list of the images that
// a site mirrors, as its users may turn them on.
func RenderWhole(c *chart.Chart, name, namespace string, values map[string]interface{}) ([]Object, error) {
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
			inProject(obj, namespace)
			out = append(out, obj)
		}
	}
	return out, nil
}

// clone copies what the work on a chart's dependencies changes: the lists of them, at every depth.
func clone(c *chart.Chart) *chart.Chart {
	out := *c
	if c.Metadata != nil {
		meta := *c.Metadata
		meta.Dependencies = nil
		for _, d := range c.Metadata.Dependencies {
			dep := *d
			meta.Dependencies = append(meta.Dependencies, &dep)
		}
		out.Metadata = &meta
	}
	var subcharts []*chart.Chart
	for _, d := range c.Dependencies() {
		subcharts = append(subcharts, clone(d))
	}
	out.SetDependencies(subcharts...)
	return &out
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
		inProject(obj, project)
		out = append(out, obj)
	}
	return out, nil
}

// inProject gives an object that names no namespace the project's, where Helm and the stack
// controller put it. One of the whole cluster gets it too, which here changes nothing.
func inProject(obj Object, project string) {
	if obj.Namespace() != "" {
		return
	}
	m, _ := obj["metadata"].(map[string]interface{})
	if m == nil {
		m = map[string]interface{}{}
		obj["metadata"] = m
	}
	m["namespace"] = project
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

// named matches an image with its registry and its tag or digest, anywhere in a text: what an
// operator is told to start, in its environment, its arguments, its settings or a resource of
// its own.
var named = regexp.MustCompile(`(?:^|[\s=,"'\[{(])((?:[a-z0-9-]+\.)+[a-z]{2,}(?::[0-9]+)?(?:/[a-z0-9]+(?:[._-]+[a-z0-9]+)*)+(?::[A-Za-z0-9_][A-Za-z0-9_.-]*(?:@sha256:[a-f0-9]{64})?|@sha256:[a-f0-9]{64}))`)

// NotImages, an annotation of a chart, lists what Named takes for an image and is none.
const NotImages = "catalog.petasus.io/not-images"

// Named lists the images the objects name outside their pod templates' image fields, sorted, once
// each, without those of not. A CustomResourceDefinition is left out: its texts give examples.
func Named(objs []Object, not ...string) []string {
	seen := map[string]bool{}
	var walk func(v interface{})
	walk = func(v interface{}) {
		switch x := v.(type) {
		case string:
			for _, m := range named.FindAllStringSubmatch(x, -1) {
				seen[strings.TrimRight(m[1], ".")] = true
			}
		case map[string]interface{}:
			for k, item := range x {
				if k != "description" {
					walk(item)
				}
			}
		case []interface{}:
			for _, item := range x {
				walk(item)
			}
		}
	}
	for _, o := range objs {
		if o.Kind() != "CustomResourceDefinition" {
			walk(map[string]interface{}(o))
		}
	}
	for _, n := range not {
		delete(seen, n)
	}
	for _, img := range Images(objs) {
		delete(seen, img)
	}
	out := make([]string, 0, len(seen))
	for img := range seen {
		out = append(out, img)
	}
	sort.Strings(out)
	return out
}

// AllImages lists the images of the chart's objects: those they run, and those they tell an
// operator to start. registry is what the images have before them, if anything.
func AllImages(c *chart.Chart, objs []Object, registry string) []string {
	var not []string
	for _, n := range strings.Fields(c.Metadata.Annotations[NotImages]) {
		not = append(not, n, registry+n)
	}
	return append(Images(objs), Named(objs, not...)...)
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

// ours says whether the chart is one the catalog wrote (charts/).
func ours(c *chart.Chart) bool {
	for _, s := range c.Metadata.Sources {
		if s == Repository {
			return true
		}
	}
	return false
}

// Repository is the source each chart of the catalog names first.
const Repository = "https://github.com/petasus-ai/kaas-app-catalog"

// Bitnami lists what of Bitnami's the chart holds, at any depth: a subchart of one of the names
// published charts take from Bitnami, unless it is the catalog's own, a dependency from
// Bitnami's repository, or a chart that names Bitnami in its metadata. The catalog redistributes none.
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
			case "postgresql", "postgresql-ha", "mysql", "mariadb", "mongodb", "redis", "redis-cluster",
				"valkey", "valkey-cluster", "elasticsearch", "kafka", "zookeeper", "minio", "rabbitmq", "common":
				if !ours(sub) {
					found = append(found, path+": the subchart "+sub.Name())
				}
			}
			walk(sub, path+"/charts/"+sub.Name())
		}
	}
	walk(c, c.Name())
	return found
}

// ImageList is release/catalog-images.yaml: the images of the catalog's charts at their own
// registries, by chart.
type ImageList struct {
	// Images maps a chart, <name>-<version>, to its images.
	Images map[string][]string `json:"images"`
	// Levels maps each key of Images to the level of its chart or template.
	Levels map[string]string `json:"levels"`
}

// All are the images of all charts, sorted, once each.
func (l *ImageList) All() []string {
	seen := map[string]bool{}
	var out []string
	for _, images := range l.Images {
		for _, img := range images {
			if !seen[img] {
				seen[img] = true
				out = append(out, img)
			}
		}
	}
	sort.Strings(out)
	return out
}

// Marshal writes the list, with a header saying how it is made.
func (l *ImageList) Marshal() ([]byte, error) {
	data, err := yaml.Marshal(l)
	if err != nil {
		return nil, err
	}
	header := "# The images of the catalog's charts, as they are rendered with their defaults and with\n" +
		"# the values of the stack templates that install them. Made by make images (hack/images);\n" +
		"# go test checks it. levels has the level of each (catalog/levels.yaml). What a site mirrors\n" +
		"# of them is in deploy/petasus-kaas-catalog/images.yaml.\n"
	return append([]byte(header), data...), nil
}

// MirrorFile is where the add-on's chart has the MirrorList, from the repository's top.
const MirrorFile = "deploy/petasus-kaas-catalog/images.yaml"

// MirrorList is images.yaml of the add-on's chart: what a site mirrors under the prefix it gives the
// add-on (imageRegistry). It goes with the chart, so a site that has the chart of a release has the
// list of its images: edgespray reads it there.
type MirrorList struct {
	Images []MirrorImage `json:"images"`
	// Kept are those no site gets mirrored, as their licenses do not let others give them away: they
	// stay at docker.io, whatever the prefix (internal/registry, Kept).
	Kept []MirrorImage `json:"kept"`
}

// MirrorImage is an image and what a cluster takes to need it. An image has two when a lower level
// needs it only with the GPU apps.
type MirrorImage struct {
	Image string `json:"image"`
	// Digest is what the tag has to be (release/image-digests.yaml), to copy the image by.
	Digest string `json:"digest,omitempty"`
	// Rebuilt: its maker moves the tag all the time (release/rebuilt-images.yaml), so there is no digest.
	Rebuilt bool `json:"rebuilt,omitempty"`
	Need    `json:",inline"`
}

// Need is the least a cluster takes: a level, and whether it is with the GPU apps alone.
type Need struct {
	Level string `json:"level"`
	GPU   bool   `json:"gpu,omitempty"`
}

// Sort puts the images in order.
func (l *MirrorList) Sort() {
	for _, list := range [][]MirrorImage{l.Images, l.Kept} {
		sort.Slice(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if a.Image != b.Image {
				return a.Image < b.Image
			}
			return !a.GPU && b.GPU
		})
	}
}

// Marshal writes the list, with a header saying how it is made.
func (l *MirrorList) Marshal() ([]byte, error) {
	data, err := yaml.Marshal(l)
	if err != nil {
		return nil, err
	}
	header := "# The images of the catalog's apps and templates, for a site to mirror each under one prefix,\n" +
		"# <prefix><image>, such as edgespray's Harbor project kaas-catalog; the site gives the prefix to\n" +
		"# this chart (imageRegistry). Made by make images (hack/images); go test checks it.\n" +
		"# A site needs an image when its level (the value level) is the image's or a later one, of\n" +
		"# minimal, standard and full, and, with gpu, when gpu.enabled is on. Those of kept stay at their\n" +
		"# registry, whatever the prefix: their licenses do not let a site be given a copy. digest is\n" +
		"# what the tag has to be (release/image-digests.yaml): copy the image by it, under its tag.\n" +
		"# One that is rebuilt has none, as its maker moves the tag all the time: copy it by its tag.\n"
	return append([]byte(header), data...), nil
}
