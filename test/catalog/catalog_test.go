// Package catalog checks the catalog as the image will carry it: every chart lints, packages
// without Bitnami's charts and names each image's registry, which the import's prefix goes
// before; every stack template's tasks install on paper (each Helm task's chart renders with
// the values the task passes, each output reads a field the task makes, each route has its
// Service); and release/catalog-images.yaml is the charts' images.
package catalog

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"

	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/lint"
	"helm.sh/helm/v3/pkg/lint/support"
	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-catalog/internal/catalog"
	"github.com/petasus-ai/kaas-catalog/internal/charts"
	"github.com/petasus-ai/kaas-catalog/internal/constants"
	"github.com/petasus-ai/kaas-catalog/internal/descriptions"
	"github.com/petasus-ai/kaas-catalog/internal/digests"
	"github.com/petasus-ai/kaas-catalog/internal/dockerhub"
	"github.com/petasus-ai/kaas-catalog/internal/icons"
	"github.com/petasus-ai/kaas-catalog/internal/level"
	"github.com/petasus-ai/kaas-catalog/internal/models"
	"github.com/petasus-ai/kaas-catalog/internal/registry"
	"github.com/petasus-ai/kaas-catalog/internal/requires"
	"github.com/petasus-ai/kaas-catalog/internal/templates"
	"github.com/petasus-ai/kaas-catalog/internal/vendored"
)

const root = "../.."

// mirror is a site's prefix for the catalog's images.
const mirror = "harbor.example:32443/kaas-catalog/"

func load(t *testing.T) *catalog.Catalog {
	t.Helper()
	c, err := catalog.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestChartsLint(t *testing.T) {
	t.Parallel()
	for name := range load(t).Charts {
		t.Run(name, func(t *testing.T) {
			res := lint.All(filepath.Join(root, "charts", name), nil, "default", false)
			for _, m := range res.Messages {
				if m.Severity >= support.WarningSev {
					t.Errorf("%s", m)
				}
			}
		})
	}
}

func TestChartsPackageWithoutBitnami(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, ch := range load(t).Charts {
		t.Run(name, func(t *testing.T) {
			file, err := charts.Package(ch, dir)
			if err != nil {
				t.Fatal(err)
			}
			// The package, as the import reads it.
			packaged, err := loader.Load(file)
			if err != nil {
				t.Fatal(err)
			}
			if found := charts.Bitnami(packaged); len(found) > 0 {
				t.Fatalf("the package holds Bitnami's: %s", strings.Join(found, "; "))
			}
			if !strings.HasPrefix(packaged.Metadata.Icon, "data:image/") {
				t.Errorf("the icon is not a data URI: a closed site's browser may not reach %q", packaged.Metadata.Icon)
			}
			if packaged.Metadata.Annotations[requires.Annotation] != "" {
				if missing := requires.Parse(packaged.Metadata.Annotations[requires.Annotation]).Missing(requires.Set{requires.GPU: true}); len(missing) > 0 {
					t.Errorf("a chart may require only gpu, not %v", missing)
				}
			}
		})
	}
}

// Each image names its registry, which a site's prefix goes before: docker.io/library/x, not x.
func TestChartImagesNameTheirRegistry(t *testing.T) {
	t.Parallel()
	list, err := load(t).ImageList("")
	if err != nil {
		t.Fatal(err)
	}
	for key, images := range list.Images {
		for _, img := range images {
			host, _, ok := strings.Cut(img, "/")
			if !ok || (!strings.ContainsAny(host, ".:") && host != "localhost") {
				t.Errorf("%s: %s does not name its registry", key, img)
			}
		}
	}
}

// The import's prefix reaches every image and changes nothing else: the charts packaged as the
// image carries them, with the prefix put in as the import does, render the image list's
// images, each behind the prefix but those that stay at their registry (registry.Kept), with their own
// values and with the templates'.
func TestTheImportsPrefixReachesEveryImage(t *testing.T) {
	t.Parallel()
	c := load(t)
	plain, err := c.ImageList("")
	if err != nil {
		t.Fatal(err)
	}
	prefixed := *c
	prefixed.Charts = map[string]*chart.Chart{}
	dir := t.TempDir()
	for name, ch := range c.Charts {
		file, err := charts.Package(ch, dir)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		pkg, _, err := registry.Package(data, mirror)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if prefixed.Charts[name], err = loader.LoadArchive(bytes.NewReader(pkg)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	got, err := prefixed.ImageList(mirror)
	if err != nil {
		t.Fatal(err)
	}
	for key, images := range plain.Images {
		want := make([]string, len(images))
		for i, img := range images {
			want[i] = mirror + img
			if registry.Kept(img) {
				want[i] = img
			}
		}
		sort.Strings(want)
		if strings.Join(got.Images[key], " ") != strings.Join(want, " ") {
			t.Errorf("%s: %v with the prefix, want %v", key, got.Images[key], want)
		}
	}
}

// Each image of Docker Hub is in release/docker-hub-images.yaml, and named where the file says: at
// quay.io/petasus-ai/catalog when its license lets the catalog keep a copy, at docker.io when not. Parts
// of an app that are off by default count too, and what the file has the catalog uses.
func TestImagesOfDockerHubAreCopied(t *testing.T) {
	t.Parallel()
	c := load(t)
	hub, err := dockerhub.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	list, err := c.ImageList("")
	if err != nil {
		t.Fatal(err)
	}
	where := map[string][]string{}
	for key, images := range list.Images {
		for _, img := range images {
			where[img] = append(where[img], key)
		}
	}
	for name, ch := range c.Charts {
		for _, img := range valuesImages(ch.Values) {
			where[img] = append(where[img], name+"'s values.yaml")
		}
	}
	all := make([]string, 0, len(where))
	for img := range where {
		all = append(all, img)
	}
	copies, err := hub.Copies(all)
	if err != nil {
		t.Fatal(err)
	}
	// Those hack/mirror makes: it does not see the images of parts that are off.
	var rendered []string
	for _, images := range list.Images {
		rendered = append(rendered, images...)
	}
	made, err := hub.Copies(rendered)
	if err != nil {
		t.Fatal(err)
	}
	makes := map[string]bool{}
	for _, m := range made {
		makes[m.To] = true
	}
	for _, m := range copies {
		if !makes[m.To] {
			t.Errorf("%s, of %v, is off by default: give its tag in %s", m.To, where[m.To], dockerhub.File)
		}
	}

	used := map[string]bool{}
	for img, users := range where {
		name, original := strings.CutPrefix(img, dockerhub.Host)
		if !original {
			var ok bool
			if name, ok = strings.CutPrefix(img, dockerhub.Home); !ok {
				continue
			}
		}
		repository, tag, _ := strings.Cut(name, ":")
		key, entry, ok := hub.For(repository, tag)
		switch {
		case !ok:
			t.Errorf("%s, of %v, is not in %s: read its license and add it", img, users, dockerhub.File)
		case entry.Copy == original:
			t.Errorf("%s, of %v: %s has copy: %v", img, users, dockerhub.File, entry.Copy)
		}
		used[key] = true
	}
	for key := range hub.Images {
		if !used[key] {
			t.Errorf("%s has %s, which the catalog does not use", dockerhub.File, key)
		}
	}
}

// valuesImages are the images a chart's values.yaml names, whether the chart uses them by default or not:
// maps of registry, repository and tag, a repository or name with its registry in it beside a tag, and
// whole images.
func valuesImages(v interface{}) []string {
	var out []string
	switch x := v.(type) {
	case map[string]interface{}:
		str := func(key string) string { s, _ := x[key].(string); return s }
		repository := str("repository")
		if repository == "" {
			repository = str("name")
		}
		if r := str("registry"); r != "" {
			repository = r + "/" + repository
		}
		if tag := str("tag"); tag != "" && strings.Contains(repository, "/") {
			out = append(out, repository+":"+tag)
		}
		for _, item := range x {
			out = append(out, valuesImages(item)...)
		}
	case []interface{}:
		for _, item := range x {
			out = append(out, valuesImages(item)...)
		}
	case string:
		if wholeImage.MatchString(x) {
			out = append(out, x)
		}
	}
	return out
}

var wholeImage = regexp.MustCompile(`^(docker|quay)\.io/[a-z0-9._/-]+:[A-Za-z0-9._-]+$`)

// The images of kept (images.yaml) are those release/docker-hub-images.yaml has not copied, and a
// template does not put the prefix before one: sync-templates fills it in whatever comes after it.
func TestImagesThatStayAreNotMirrored(t *testing.T) {
	t.Parallel()
	c := load(t)
	hub, err := dockerhub.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	list, err := c.MirrorList()
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Images) == 0 || len(list.Kept) == 0 {
		t.Fatalf("%d images and %d kept", len(list.Images), len(list.Kept))
	}
	for _, m := range list.Images {
		if strings.HasPrefix(m.Image, dockerhub.Host) {
			t.Errorf("%s is of Docker Hub and to be mirrored", m.Image)
		}
	}
	for _, m := range list.Kept {
		name, ok := strings.CutPrefix(m.Image, dockerhub.Host)
		repository, tag, _ := strings.Cut(name, ":")
		if _, entry, known := hub.For(repository, tag); !ok || !known || entry.Copy {
			t.Errorf("%s is not mirrored, and %s does not say copy: false", m.Image, dockerhub.File)
		}
	}
	for _, tpl := range c.Templates {
		data, err := yaml.Marshal(tpl.Object.Object)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "${IMAGE_REGISTRY}"+dockerhub.Host) {
			t.Errorf("%s has ${IMAGE_REGISTRY} before an image of %s, which no site mirrors", tpl.Name(), dockerhub.Host)
		}
	}
}

// A site that mirrors the list's images of its level and GPU switch has every image the charts and
// templates it takes need, and no more than they need.
func TestTheMirrorListHasWhatEachLevelNeeds(t *testing.T) {
	t.Parallel()
	c := load(t)
	list, err := c.MirrorList()
	if err != nil {
		t.Fatal(err)
	}
	all, err := c.ImageList("")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []level.Level{level.Minimal, level.Standard, level.Full} {
		for _, gpu := range []bool{false, true} {
			got := map[string]bool{}
			for _, m := range append(append([]charts.MirrorImage(nil), list.Images...), list.Kept...) {
				if l.Holds(level.Level(m.Level)) && (gpu || !m.GPU) {
					got[m.Image] = true
				}
			}
			// The charts of the level, with their defaults, need theirs.
			for name, ch := range c.Charts {
				if !l.Holds(c.Levels.Charts[name]) || !gpu && requires.Parse(ch.Metadata.Annotations[requires.Annotation]).Has(requires.GPU) {
					continue
				}
				objs, err := charts.Render(ch, name, "default", nil)
				if err != nil {
					t.Fatal(err)
				}
				for _, img := range charts.AllImages(ch, objs, "") {
					if !got[img] {
						t.Errorf("%s, gpu %v: %s of the chart %s is not in the list", l, gpu, img, name)
					}
				}
			}
			if l == level.Full && gpu {
				every := map[string]bool{}
				for _, images := range all.Images {
					for _, img := range images {
						every[img] = true
					}
				}
				if len(got) != len(every) {
					t.Errorf("the whole catalog has %d images, and the list %d", len(every), len(got))
				}
			}
			for img := range got {
				if !gpu && strings.HasPrefix(img, "nvcr.io/") {
					t.Errorf("%s without GPU apps has %s", l, img)
				}
			}
		}
	}
}

func TestTheImageListIsUpToDate(t *testing.T) {
	t.Parallel()
	c := load(t)
	mirrored, err := c.MirrorList()
	if err != nil {
		t.Fatal(err)
	}
	want, err := mirrored.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(charts.MirrorFile))); err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s is not the catalog's images: run make images (%v)", charts.MirrorFile, err)
	}
	list, err := c.ImageList("")
	if err != nil {
		t.Fatal(err)
	}
	want, err = list.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "release", "catalog-images.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("release/catalog-images.yaml is not the charts' images: run make images\n%s", want)
	}
}

// Each image has its digest in release/image-digests.yaml, and no other image is there. One of ours may
// come later: its workflow publishes it once the branch is pushed. A release has none such
// (make verify-digests, in the Image workflow). Those of release/rebuilt-images.yaml have none.
func TestEachImageHasItsDigest(t *testing.T) {
	t.Parallel()
	c := load(t)
	list, err := c.ImageList("")
	if err != nil {
		t.Fatal(err)
	}
	named, rebuilt := map[string]bool{}, map[string]bool{}
	for _, img := range list.All() {
		named[img] = true
		if c.Rebuilt.Has(img) {
			rebuilt[img[:strings.LastIndex(img, ":")]] = true
			if c.Digests[img] != "" {
				t.Errorf("%s has a digest in %s and is in %s: run make images", img, digests.File, digests.RebuiltFile)
			}
			continue
		}
		if c.Digests[img] != "" {
			continue
		}
		if strings.HasPrefix(img, digests.Own) {
			t.Logf("%s has no digest yet: run make images once it is published", img)
		} else {
			t.Errorf("%s has no digest in %s: run make images", img, digests.File)
		}
	}
	for img := range c.Digests {
		if !named[img] {
			t.Errorf("%s has %s, which nothing names: run make images", digests.File, img)
		}
	}
	for repository := range c.Rebuilt {
		if !rebuilt[repository] {
			t.Errorf("%s has %s, which the catalog does not use", digests.RebuiltFile, repository)
		}
	}
}

// Each template installs on paper, on a cluster with a domain and HTTPS and on one without a
// domain, where the user gives the host.
func TestTemplatesInstallOnPaper(t *testing.T) {
	t.Parallel()
	c := load(t)
	clusters := map[string]struct {
		values  templates.Values
		samples map[string]interface{}
	}{
		"with a domain":    {catalog.SampleValues, nil},
		"without a domain": {templates.Values{RouteScheme: "http"}, map[string]interface{}{"host": "git.given.example"}},
	}
	for _, tpl := range c.Templates {
		for name, cl := range clusters {
			t.Run(tpl.Name()+"/"+name, func(t *testing.T) {
				rendered, err := c.RenderTemplate(tpl, cl.values, cl.samples)
				if err != nil {
					t.Fatal(err)
				}
				checkRoutes(t, rendered)
				for _, r := range rendered {
					for _, o := range r.Objects {
						if ns := o.Namespace(); ns != "" && ns != r.Project {
							t.Errorf("task %s: %s %s is in %s, not the task's project %s", r.Task.Name, o.Kind(), o.Name(), ns, r.Project)
						}
					}
				}
			})
		}
	}
}

// checkRoutes checks that each HTTPRoute's backends are Services the tasks make, with the port.
func checkRoutes(t *testing.T, rendered []catalog.TaskRender) {
	t.Helper()
	services := map[string][]interface{}{}
	for _, r := range rendered {
		for _, o := range r.Objects {
			if o.Kind() == "Service" {
				spec, _ := o["spec"].(map[string]interface{})
				ports, _ := spec["ports"].([]interface{})
				services[o.Namespace()+"/"+o.Name()] = ports
			}
		}
	}
	for _, r := range rendered {
		for _, o := range r.Objects {
			if o.Kind() != "HTTPRoute" {
				continue
			}
			spec, _ := o["spec"].(map[string]interface{})
			if hosts, _ := spec["hostnames"].([]interface{}); len(hosts) == 0 {
				t.Errorf("the route %s has no hostname: the cluster's route policy refuses it", o.Name())
			}
			parents, _ := spec["parentRefs"].([]interface{})
			for _, p := range parents {
				pm, _ := p.(map[string]interface{})
				if pm["name"] != templates.GatewayName || pm["namespace"] != templates.GatewayNamespace {
					t.Errorf("the route %s's parent is %v, not the shared Gateway", o.Name(), pm)
				}
			}
			rules, _ := spec["rules"].([]interface{})
			for _, rule := range rules {
				rm, _ := rule.(map[string]interface{})
				refs, _ := rm["backendRefs"].([]interface{})
				for _, ref := range refs {
					bm, _ := ref.(map[string]interface{})
					key := o.Namespace() + "/" + bm["name"].(string)
					ports, ok := services[key]
					if !ok {
						t.Errorf("the route %s sends to %s, which no task makes", o.Name(), key)
						continue
					}
					found := false
					for _, p := range ports {
						if pm, _ := p.(map[string]interface{}); pm["port"] == bm["port"] {
							found = true
						}
					}
					if !found {
						t.Errorf("the route %s sends to %s:%v, a port the Service does not have", o.Name(), key, bm["port"])
					}
				}
			}
		}
	}
}

func TestTemplatesNameAppsTheCatalogHas(t *testing.T) {
	t.Parallel()
	c := load(t)
	for _, tpl := range c.Templates {
		for _, a := range tpl.Apps {
			ch, err := c.ChartFor(a.App, a.Version)
			if err != nil {
				t.Errorf("%s: %v", tpl.Name(), err)
				continue
			}
			// A GPU template may install GPU charts; any other may not, or the import
			// leaves the chart out while the template is made.
			chartNeeds := requires.Parse(ch.Metadata.Annotations[requires.Annotation])
			if missing := chartNeeds.Missing(tpl.Requires); len(missing) > 0 {
				t.Errorf("%s installs %s, which requires %v that the template does not", tpl.Name(), ch.Name(), missing)
			}
		}
	}
}

// levels.yaml has the level of every chart and template of the catalog and of nothing else, and
// no template is at a lower level than a chart it installs: a cluster of the template's level
// would never get the app.
func TestLevels(t *testing.T) {
	t.Parallel()
	c := load(t)
	for name := range c.Charts {
		if c.Levels.Charts[name] == "" {
			t.Errorf("the chart %s has no level", name)
		}
	}
	for name := range c.Levels.Charts {
		if c.Charts[name] == nil {
			t.Errorf("levels.yaml has the chart %s, which the catalog does not", name)
		}
	}
	names := map[string]bool{}
	for _, tpl := range c.Templates {
		names[tpl.SpecName()] = true
		l := c.Levels.Templates[tpl.SpecName()]
		if l == "" {
			t.Errorf("the template %s has no level", tpl.SpecName())
			continue
		}
		for _, a := range tpl.Apps {
			ch, err := c.ChartFor(a.App, a.Version)
			if err != nil {
				t.Errorf("%s: %v", tpl.Name(), err)
				continue
			}
			if cl := c.Levels.Charts[ch.Name()]; !l.Holds(cl) {
				t.Errorf("%s is of the level %s, and installs %s of the level %s", tpl.Name(), l, ch.Name(), cl)
			}
		}
	}
	// The console's page Backup is on a cluster of any level, and installs this chart.
	if l := c.Levels.Charts["velero"]; l != level.Minimal {
		t.Errorf("velero is of the level %s: a cluster below it has a page Backup that cannot install it", l)
	}
	for name := range c.Levels.Templates {
		if !names[name] {
			t.Errorf("levels.yaml has the template %s, which the catalog does not", name)
		}
	}
}

// The hook job's two commands and those of the two CronJobs get the level the site gives the chart, and the
// chart refuses one there is not.
func TestTheCommandsGetTheLevel(t *testing.T) {
	t.Parallel()
	job, err := loader.LoadDir(filepath.Join(root, "deploy", "petasus-kaas-catalog"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		values map[string]interface{}
		want   string
	}{{nil, "--level=standard"}, {map[string]interface{}{"level": "full"}, "--level=full"}} {
		objs, err := charts.Render(job, "kaas-catalog", "petasus-system", tc.values)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, o := range objs {
			data, err := yaml.Marshal(o)
			if err != nil {
				t.Fatal(err)
			}
			n += strings.Count(string(data), tc.want)
		}
		if n != 4 {
			t.Errorf("%d commands get %s, want 4", n, tc.want)
		}
	}
	if _, err := charts.Render(job, "kaas-catalog", "petasus-system", map[string]interface{}{"level": "medium"}); err == nil {
		t.Error("the chart took the level medium")
	}
}

// A cluster looks for updates unless the site turns it off or mirrors the images, which the mirror does not have of what comes
// later. Then the commands know that the image's words are the newest.
func TestWhenTheClusterLooksForUpdates(t *testing.T) {
	t.Parallel()
	job, err := loader.LoadDir(filepath.Join(root, "deploy", "petasus-kaas-catalog"))
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		values map[string]interface{}
		want   bool
	}{
		"as it is":       {nil, true},
		"turned off":     {map[string]interface{}{"updates": map[string]interface{}{"enabled": false}}, false},
		"with a mirror":  {map[string]interface{}{"imageRegistry": "harbor.example/kaas-catalog/"}, false},
		"with GPU nodes": {map[string]interface{}{"gpu": map[string]interface{}{"enabled": true}}, true},
	} {
		objs, err := charts.Render(job, "kaas-catalog", "petasus-system", tc.values)
		if err != nil {
			t.Fatal(err)
		}
		looks, told := false, 0
		for _, o := range objs {
			looks = looks || o.Kind() == "CronJob" && o.Name() == "kaas-catalog-update"
			data, err := yaml.Marshal(o)
			if err != nil {
				t.Fatal(err)
			}
			told += strings.Count(string(data), fmt.Sprintf("--updates=%t", tc.want))
		}
		if want := map[bool]int{true: 4, false: 3}[tc.want]; looks != tc.want || told != want {
			t.Errorf("%s: the CronJob is there: %t; %d commands know, want %d", name, looks, told, want)
		}
	}
}

// Each chart holds the subcharts of its list (hack/vendor/charts) and no others, at the versions
// the list and its own Chart.yaml name: a Renovate PR that moves a list's version fails here until
// the subchart is vendored again. A copy of a chart of the catalog's own is that chart as it is.
func TestTheVendoredChartsAreTheListsVersions(t *testing.T) {
	t.Parallel()
	lists, err := vendored.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	cs := load(t).Charts
	for name := range lists {
		if cs[name] == nil {
			t.Errorf("%s/%s.yaml is for a chart the catalog does not have", vendored.Dir, name)
		}
	}
	for name, ch := range cs {
		held, wanted := map[string]string{}, map[string]string{}
		for _, d := range ch.Dependencies() {
			held[d.Name()] = d.Metadata.Version
		}
		for _, d := range ch.Metadata.Dependencies {
			wanted[d.Name] = d.Version
			if d.Repository != "" {
				t.Errorf("%s: the dependency %s names a repository; it comes from charts/", name, d.Name)
			}
		}
		for _, s := range lists[name] {
			version := s.Version
			if s.Local != "" {
				own := cs[s.Local]
				if own == nil {
					t.Errorf("%s copies %s, which the catalog does not have", name, s.Local)
					continue
				}
				version = own.Metadata.Version
				if diff := differ(t, filepath.Join(root, "charts", s.Local), filepath.Join(root, "charts", name, "charts", s.Local)); diff != "" {
					t.Errorf("%s: %s: go run ./hack/vendor %s", name, diff, name)
				}
			}
			if held[s.Is()] != version || wanted[s.Is()] != version {
				t.Errorf("%s: the list has %s %q, charts/ %q, Chart.yaml %q: go run ./hack/vendor %s", name, s.Is(), version, held[s.Is()], wanted[s.Is()], name)
			}
			delete(held, s.Is())
			delete(wanted, s.Is())
		}
		if len(held)+len(wanted) > 0 {
			t.Errorf("%s: %s/%s.yaml does not have %v, %v", name, vendored.Dir, name, held, wanted)
		}
	}
}

// NOTICE names each chart of others that the catalog holds, with its version. One under a license that asks for its text in
// every copy, as the MIT License does, has the text beside it.
func TestTheNoticeNamesTheChartsOfOthers(t *testing.T) {
	t.Parallel()
	lists, err := vendored.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "NOTICE"))
	if err != nil {
		t.Fatal(err)
	}
	entries := regexp.MustCompile(`(?m)^- .*(?:\n  .*)*`).FindAllString(string(data), -1)
	for chart, list := range lists {
		for _, s := range list {
			if s.URL == "" {
				continue
			}
			version := regexp.MustCompile(`(^|[^0-9A-Za-z.])v?` + regexp.QuoteMeta(strings.TrimPrefix(s.Version, "v")) + `([^0-9A-Za-z.]|\.?\s|\.?$)`)
			named := false
			for _, entry := range entries {
				if !strings.Contains(entry, "charts/"+chart+"/charts/") || !version.MatchString(entry) {
					continue
				}
				named = true
				if !regexp.MustCompile(`MIT\s+License|BSD 3-Clause|Universal\s+Permissive`).MatchString(entry) {
					continue
				}
				var texts []string
				for _, dir := range []string{"charts/" + chart, "charts/" + chart + "/charts/" + s.Is()} {
					found, err := filepath.Glob(filepath.Join(root, dir, "LICENSE*"))
					if err != nil {
						t.Fatal(err)
					}
					texts = append(texts, found...)
				}
				if len(texts) == 0 {
					t.Errorf("charts/%s has no file LICENSE for the chart %s, whose license asks for its text in every copy", chart, s.Is())
				}
			}
			if !named {
				t.Errorf("NOTICE does not name %s %s of charts/%s", s.Is(), s.Version, chart)
			}
		}
	}
}

// differ says how the files of two directories differ, "" when they do not.
func differ(t *testing.T, a, b string) string {
	t.Helper()
	read := func(dir string) map[string]string {
		out := map[string]string{}
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := os.ReadFile(path)
			rel, _ := filepath.Rel(dir, path)
			out[rel] = string(data)
			return err
		})
		if err != nil {
			t.Error(err)
		}
		return out
	}
	x, y := read(a), read(b)
	for name, text := range x {
		if y[name] != text {
			return name + " is not that of " + a
		}
	}
	if len(x) != len(y) {
		return b + " has other files than " + a
	}
	return ""
}

// The charts and the templates have the icons of catalog/icons, each template an area the console
// has a color for, and a chart's badge fits on an icon.
func TestIcons(t *testing.T) {
	t.Parallel()
	files, err := icons.Files(root)
	if err != nil {
		t.Fatal(err)
	}
	for file, want := range files {
		got, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s does not have its icon of %s: run make icons", file, icons.Dir)
		}
	}
	c := load(t)
	for _, tpl := range c.Templates {
		if area := tpl.Object.GetAnnotations()[constants.AreaAnnotationKey]; !icons.Areas[area] {
			t.Errorf("%s: the area %q is none of the console's", tpl.Name(), area)
		}
	}
	badge := regexp.MustCompile("^[A-Za-z0-9]{1,4}$")
	for name, ch := range c.Charts {
		if b, ok := ch.Metadata.Annotations[constants.BadgeAnnotationKey]; ok && !badge.MatchString(b) {
			t.Errorf("%s: the badge %q is not one to four letters and digits", name, b)
		}
	}
}

// A chart with custom resource definitions, which are the cluster's, is an app a cluster has once.
func TestChartsWithCRDsAreOnePerCluster(t *testing.T) {
	t.Parallel()
	for name, ch := range load(t).Charts {
		mark, marked := ch.Metadata.Annotations[constants.SingleInstanceAnnotationKey]
		if marked && mark != "true" {
			t.Errorf("%s: %s is %q: true, or leave it out", name, constants.SingleInstanceAnnotationKey, mark)
		}
		objs, err := charts.Render(ch, name, "default", nil)
		if err != nil {
			t.Fatal(err)
		}
		crds := len(ch.CRDObjects())
		for _, o := range objs {
			if o.Kind() == "CustomResourceDefinition" {
				crds++
			}
		}
		if crds > 0 && !marked {
			t.Errorf("%s has %d custom resource definitions, and no annotation %s", name, crds, constants.SingleInstanceAnnotationKey)
		}
	}
}

// Helm keeps a release, its chart and values, in a Secret, which holds 1 MiB.
func TestTheChartsFitInARelease(t *testing.T) {
	t.Parallel()
	for name, ch := range load(t).Charts {
		objs, err := charts.Render(ch, name, "default", nil)
		if err != nil {
			t.Fatal(err)
		}
		// A release has the chart's templates, its subcharts' too, and what they render.
		var parts []interface{}
		var walk func(c *chart.Chart)
		walk = func(c *chart.Chart) {
			parts = append(parts, c.Metadata, c.Templates, c.Values, c.Schema, c.Files)
			for _, sub := range c.Dependencies() {
				walk(sub)
			}
		}
		walk(ch)
		rel := append(parts, objs)
		data, err := json.Marshal(rel)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		_, _ = zw.Write(data)
		_ = zw.Close()
		// Helm encodes the release in base64.
		if n := buf.Len() * 4 / 3; n > 1000<<10 {
			t.Errorf("%s: a release of it takes about %d KiB, over a Secret's 1024: remove files its subcharts do not need", name, n>>10)
		}
	}
}

func TestTheAppListIsUpToDate(t *testing.T) {
	t.Parallel()
	texts, err := descriptions.Load(filepath.Join(root, "catalog", "descriptions"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := load(t).AppsDoc(texts)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "docs", "apps.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatal("docs/apps.md is not the charts': run make apps")
	}
}

// Every app, and every stack template with its outputs, has its description in each of the
// console's languages, translated from the English it has now, with the English's paragraphs. Every
// app and stack template has a summary of one line too.
func TestDescriptionsAreInTheConsolesLanguages(t *testing.T) {
	t.Parallel()
	c := load(t)
	texts, err := descriptions.Load(filepath.Join(root, "catalog", "descriptions"))
	if err != nil {
		t.Fatal(err)
	}
	// An empty line begins the second paragraph, and no other break is in a text.
	paragraphs := func(text string) int {
		parts := strings.Split(text, "\n\n")
		for _, part := range parts {
			if part == "" || part != strings.TrimSpace(part) || strings.Contains(part, "\n") {
				return 0
			}
		}
		return len(parts)
	}
	check := func(what, english string, others map[string]string, most int) {
		want := paragraphs(english)
		if want < 1 || want > most {
			t.Errorf("%s: the English has lines that are no paragraphs, or more than %d of them", what, most)
		}
		for _, language := range descriptions.Languages {
			if text := others[language]; paragraphs(text) != want {
				t.Errorf("%s has no description of %d paragraphs in %s", what, want, language)
			} else if n := utf8.RuneCountInString(text); n > 1024 {
				t.Errorf("%s: the description in %s has %d characters, over 1024", what, language, n)
			}
		}
		if len(others) > len(descriptions.Languages) {
			t.Errorf("%s has descriptions beside %v", what, descriptions.Languages)
		}
	}
	summary := func(what string, texts map[string]string) {
		all := append([]string{descriptions.English}, descriptions.Languages...)
		for _, language := range all {
			if text := texts[language]; text == "" || text != strings.TrimSpace(text) || strings.Contains(text, "\n") {
				t.Errorf("%s has no summary of one line in %s", what, language)
			} else if n := utf8.RuneCountInString(text); n > 160 {
				t.Errorf("%s: the summary in %s has %d characters, over 160", what, language, n)
			}
		}
		if len(texts) > len(all) {
			t.Errorf("%s has summaries beside %v", what, all)
		}
	}
	for name, ch := range c.Charts {
		if ch.Metadata.Annotations[constants.ModelAnnotationKey] != "" {
			if _, has := texts[name]; has {
				t.Errorf("catalog/descriptions/%s.yaml: a model's descriptions are in its model file", name)
			}
		} else if !texts.Describe(ch) {
			t.Errorf("catalog/descriptions/%s.yaml: neither its chart nor its en is the description of the chart", name)
		} else if n := utf8.RuneCountInString(texts.English(ch)); n > 1024 {
			t.Errorf("catalog/descriptions/%s.yaml: the English has %d characters, over 1024", name, n)
		}
		check("the app "+name, texts.English(ch), texts.Of(ch), 2)
		summary("the app "+name, texts.Summaries(ch))
	}
	for name := range texts {
		if c.Charts[name] == nil {
			t.Errorf("catalog/descriptions/%s.yaml: there is no such chart", name)
		}
	}
	type described struct {
		Name         string            `json:"name"`
		Description  string            `json:"description"`
		Descriptions map[string]string `json:"descriptions"`
	}
	for _, tpl := range c.Templates {
		data, err := json.Marshal(tpl.Object.Object["spec"])
		if err != nil {
			t.Fatal(err)
		}
		spec := struct {
			described
			Outputs []described `json:"outputs"`
		}{}
		if err := json.Unmarshal(data, &spec); err != nil {
			t.Fatal(err)
		}
		check("the template "+tpl.Name(), spec.Description, spec.Descriptions, 2)
		short := map[string]string{}
		if err := json.Unmarshal([]byte(tpl.Object.GetAnnotations()[constants.SummariesAnnotationKey]), &short); err != nil {
			t.Errorf("the template %s: the summaries: %v", tpl.Name(), err)
		}
		summary("the template "+tpl.Name(), short)
		for _, output := range spec.Outputs {
			if output.Description != "" {
				check("the output "+output.Name+" of "+tpl.Name(), output.Description, output.Descriptions, 1)
			}
		}
	}
}

// The console's NetworkPolicy closes the App Store's S3 store to its own pods; the chart's
// policy lets the hook job's pod in, on the S3 port, and no other pod of the chart.
func TestTheImportMayReachTheAppStore(t *testing.T) {
	t.Parallel()
	job, err := loader.LoadDir(filepath.Join(root, "deploy", "petasus-kaas-catalog"))
	if err != nil {
		t.Fatal(err)
	}
	objs, err := charts.Render(job, "kaas-catalog", "petasus-system", nil)
	if err != nil {
		t.Fatal(err)
	}
	podLabels := map[string]map[string]interface{}{}
	var policy charts.Object
	for _, o := range objs {
		spec, _ := o["spec"].(map[string]interface{})
		switch o.Kind() {
		case "NetworkPolicy":
			policy = o
		case "CronJob":
			jt, _ := spec["jobTemplate"].(map[string]interface{})
			spec, _ = jt["spec"].(map[string]interface{})
			fallthrough
		case "Job":
			tpl, _ := spec["template"].(map[string]interface{})
			meta, _ := tpl["metadata"].(map[string]interface{})
			podLabels[o.Name()], _ = meta["labels"].(map[string]interface{})
		}
	}
	if policy == nil {
		t.Fatal("the chart has no NetworkPolicy for the App Store's S3 store")
	}
	spec := policy["spec"].(map[string]interface{})
	target := spec["podSelector"].(map[string]interface{})["matchLabels"].(map[string]interface{})
	if target["app"] != "seaweedfs" || target["tier"] != "storage" {
		t.Errorf("the policy selects %v, not the S3 store's pods", target)
	}
	rule := spec["ingress"].([]interface{})[0].(map[string]interface{})
	from := rule["from"].([]interface{})[0].(map[string]interface{})["podSelector"].(map[string]interface{})["matchLabels"].(map[string]interface{})
	matches := func(labels map[string]interface{}) bool {
		for k, v := range from {
			if labels[k] != v {
				return false
			}
		}
		return true
	}
	if !matches(podLabels["kaas-catalog-import"]) {
		t.Errorf("the policy lets in %v, which the hook job's pod (%v) is not", from, podLabels["kaas-catalog-import"])
	}
	if !matches(podLabels["kaas-catalog-update"]) {
		t.Errorf("the policy does not let in the look for updates (%v)", podLabels["kaas-catalog-update"])
	}
	if matches(podLabels["kaas-catalog-templates"]) {
		t.Errorf("the policy lets the CronJob's pod in too, which reads no S3")
	}
	if port := rule["ports"].([]interface{})[0].(map[string]interface{})["port"]; port != float64(8333) {
		t.Errorf("the policy opens port %v, not the S3 port 8333", port)
	}
}

// The model apps are what the model files make, and vLLM runs every model that a file offers: a test
// of another vLLM or chart, a model it does not know, or a file changed by hand shows here.
func TestTheModelAppsAreTheModelFiles(t *testing.T) {
	t.Parallel()
	made, err := models.Make(root)
	if err != nil {
		t.Fatal(err)
	}
	stale, err := made.Stale(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) > 0 {
		t.Errorf("not as catalog/models makes them, run make models: %s", strings.Join(stale, ", "))
	}
}
