/*
Copyright 2020 The KubeSphere Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Changed for kaas-catalog (2026): taken from petasus-ai/openpitrix-jobs
// (cmd/import-app/import.go, ad585b8) and made a package. It writes through a
// controller-runtime client instead of the generated clientset, reads import-config.yaml
// without viper, leaves out the charts that need a switch that is off, puts the site's
// registry before the images of each chart's values.yaml, and returns an app version that is
// already active instead of nil. A store copy (<app ID>-store) is never taken for the app it
// copies. An app is the catalog's by a label with its chart's name, not by its own name.

// Package importer puts the catalog's charts in the App Store as built-in apps of the
// system-workspace, each with an active version, as openpitrix-jobs' import-app did on the
// hub. The App Store then copies each app into the store (<app ID>-store), where stacks find
// it. A version that is there already is left as it is, and an app but for how the App Store shows
// it (look), so the import may run again.
package importer

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chart/loader"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-catalog/internal/apis/application/v1alpha1"
	"github.com/petasus-ai/kaas-catalog/internal/constants"
	"github.com/petasus-ai/kaas-catalog/internal/descriptions"
	"github.com/petasus-ai/kaas-catalog/internal/idutils"
	"github.com/petasus-ai/kaas-catalog/internal/level"
	"github.com/petasus-ai/kaas-catalog/internal/record"
	"github.com/petasus-ai/kaas-catalog/internal/registry"
	"github.com/petasus-ai/kaas-catalog/internal/requires"
	"github.com/petasus-ai/kaas-catalog/internal/s3"
)

// BuiltinKey marks the apps the catalog imports.
const BuiltinKey = "application.kubesphere.io/builtin-app"

// creator is the user the App Store shows as an imported app's creator.
const creator = "admin"

// Config is import-config.yaml: the category of each app, by chart name, and the icon of each
// category.
type Config struct {
	// CategoryIcon maps a category name to the icon of its chip in the App Store.
	CategoryIcon map[string]string `json:"categoryIcon"`
	// AppNameReplace maps a chart name to the app's name in the App Store. A stack's Helm
	// task names an app by the latter.
	AppNameReplace map[string]string `json:"appNameReplace"`
	// AppCategory maps a chart name to its category.
	AppCategory map[string]string `json:"appCategory"`
}

// LoadConfig reads import-config.yaml, and refuses a key it does not know.
func LoadConfig(path string) (*Config, error) { return loadConfig(path, yaml.UnmarshalStrict) }

// LoadPublishedConfig reads an import-config.yaml that may be newer than this program.
func LoadPublishedConfig(path string) (*Config, error) { return loadConfig(path, yaml.Unmarshal) }

func loadConfig(path string, read func([]byte, interface{}, ...yaml.JSONOpt) error) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c := &Config{}
	if err := read(data, c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// AppName is the app's name in the App Store: import-config.yaml's, then the chart's
// app.kubesphere.io/display-name annotation, then the chart's name.
func (c *Config) AppName(chrt *chart.Chart) string {
	if name, ok := c.AppNameReplace[chrt.Name()]; ok {
		return name
	}
	if name := strings.TrimSpace(chrt.Metadata.Annotations[constants.ChartDisplayName]); name != "" {
		return name
	}
	return chrt.Name()
}

// Category is the app's category: import-config.yaml's, then the chart's
// app.kubesphere.io/category annotation; "" leaves it uncategorized.
func (c *Config) Category(chrt *chart.Chart) string {
	if cat := c.AppCategory[chrt.Name()]; cat != "" {
		return cat
	}
	return strings.TrimSpace(chrt.Metadata.Annotations[constants.CategoryKeyInChart])
}

// Icon is a category's icon, "documentation" when it has none.
func (c *Config) Icon(category string) string {
	if icon := c.CategoryIcon[category]; icon != "" {
		return icon
	}
	return "documentation"
}

// Importer imports charts.
type Importer struct {
	Client client.Client
	Store  s3.Uploader
	Config *Config
	// Descriptions are the apps' texts in the console's languages; nil leaves the apps in English.
	Descriptions descriptions.Texts
	// Filter chooses the charts of the cluster's level; nil imports every level's.
	Filter *level.Filter
	// Switches are the switches that are on (requires.GPU, ...): a chart that requires
	// another is left out.
	Switches requires.Set
	// ImageRegistry goes before the registry of each image in a chart's values.yaml, such as
	// the site Harbor's project of the catalog's images; empty leaves the images at their own
	// registries. It is written into a version when the version is made, and stays there.
	ImageRegistry string
	// Record remembers what the catalog put in, so that nothing comes back that somebody took away; nil
	// remembers nothing.
	Record *record.Store
	// FollowsUpdates: this is the import of an image, in a cluster that looks for updates by itself. Once it has read a
	// published list, how the App Store shows the apps comes from there, and the image's may be older.
	FollowsUpdates bool

	there *there
}

// there is what the App Store has of the catalog, and what the record says.
type there struct {
	record *record.Record
	// apps are the catalog's, by chart, and versions theirs, by app. A version is without its icon and
	// the like: it is read again before it is written.
	apps     map[string]*v1alpha1.HelmApplication
	versions map[string][]v1alpha1.HelmApplicationVersion
}

// page is how many objects are read at a time: an App Store of some months has thousands of versions.
const page = 200

// look reads the App Store, once.
func (im *Importer) look(ctx context.Context) (*there, error) {
	if im.there != nil {
		return im.there, nil
	}
	rec, err := im.Record.Load(ctx)
	if err != nil {
		return nil, err
	}
	t := &there{record: rec, apps: map[string]*v1alpha1.HelmApplication{}, versions: map[string][]v1alpha1.HelmApplicationVersion{}}
	ours := map[string]bool{}
	apps := &v1alpha1.HelmApplicationList{}
	for next := ""; ; next = apps.Continue {
		if err := im.Client.List(ctx, apps, client.MatchingLabels{BuiltinKey: "true"}, client.HasLabels{constants.CatalogChartLabelKey},
			client.Limit(page), client.Continue(next)); err != nil {
			return nil, fmt.Errorf("list the catalog's apps: %w", err)
		}
		for i := range apps.Items {
			app := apps.Items[i].DeepCopy()
			// A store copy has the labels of its app, the built-in one among them.
			if strings.HasSuffix(app.Name, v1alpha1.HelmApplicationAppStoreSuffix) {
				continue
			}
			name := app.Labels[constants.CatalogChartLabelKey]
			if other := t.apps[name]; other == nil || app.Name < other.Name {
				t.apps[name] = app
			}
			ours[app.GetHelmApplicationId()] = true
		}
		if apps.Continue == "" {
			break
		}
	}
	versions := &v1alpha1.HelmApplicationVersionList{}
	for next := ""; ; next = versions.Continue {
		if err := im.Client.List(ctx, versions, client.HasLabels{constants.ChartApplicationIdLabelKey}, client.Limit(page), client.Continue(next)); err != nil {
			return nil, fmt.Errorf("list the versions of the catalog's apps: %w", err)
		}
		for i := range versions.Items {
			v := &versions.Items[i]
			id := v.Labels[constants.ChartApplicationIdLabelKey]
			if !ours[id] || v.Spec.Metadata == nil || !v.DeletionTimestamp.IsZero() {
				continue
			}
			t.versions[id] = append(t.versions[id], v1alpha1.HelmApplicationVersion{
				ObjectMeta: metav1.ObjectMeta{Name: v.Name, Labels: v.Labels},
				Spec: v1alpha1.HelmApplicationVersionSpec{DataKey: v.Spec.DataKey,
					Metadata: &v1alpha1.Metadata{Name: v.Spec.Metadata.Name, Version: v.Spec.Metadata.Version, Description: v.Spec.Metadata.Description}},
				Status: v1alpha1.HelmApplicationVersionStatus{State: v.Status.State, Audit: v.Status.Audit},
			})
		}
		if versions.Continue == "" {
			break
		}
	}
	im.there = t
	return t, nil
}

// of are the versions of the chart's app.
func (t *there) of(chart string) []v1alpha1.HelmApplicationVersion {
	app := t.apps[chart]
	if app == nil {
		return nil
	}
	return t.versions[app.GetHelmApplicationId()]
}

// find is the version of the chart's app, or nil.
func (t *there) find(chart, version string) *v1alpha1.HelmApplicationVersion {
	versions := t.of(chart)
	for i := range versions {
		if versions[i].GetChartVersion() == version {
			return &versions[i]
		}
	}
	return nil
}

// wasActive says whether the version was ever offered. One that never was is of an import that stopped half way.
func wasActive(v *v1alpha1.HelmApplicationVersion) bool {
	if v.State() == v1alpha1.StateActive || v.State() == v1alpha1.StateSuspended {
		return true
	}
	for _, a := range v.Status.Audit {
		if a.State == v1alpha1.StateActive {
			return true
		}
	}
	return false
}

// Wants says what to do with a version of a chart (record.Decide), and with record.Leave why.
func (im *Importer) Wants(ctx context.Context, chart, version string) (record.Step, string, error) {
	t, err := im.look(ctx)
	if err != nil {
		return record.Leave, "", err
	}
	if v := t.find(chart, version); v != nil && !wasActive(v) {
		// It never came to be.
		return record.Make, "", nil
	}
	var have []record.Version
	for _, v := range t.of(chart) {
		offered := v.State() == v1alpha1.StateActive
		have = append(have, record.Version{Version: v.GetChartVersion(), Offered: offered,
			Retired: !offered && wasActive(&v) && !slices.Contains(t.record.Withdrawn, record.Item(record.Chart, chart, v.GetChartVersion()))})
	}
	step, why := record.Decide(version, have, t.record.Charts[chart])
	return step, why, nil
}

// Refresh gives the chart's app and its store copy the name, icon, badge, texts and category of the chart, when it has others.
func (im *Importer) Refresh(ctx context.Context, chrt *chart.Chart) error {
	t, err := im.look(ctx)
	if err != nil {
		return err
	}
	app := t.apps[chrt.Name()]
	if app == nil {
		return nil
	}
	l, err := im.lookOf(chrt)
	if err != nil {
		return err
	}
	if l.icon == "" {
		// The index of the published charts has the address of the icon, and not the icon.
		l.icon = app.Spec.Icon
	}
	copied, err := im.storeCopy(ctx, app)
	if err != nil {
		return err
	}
	for _, a := range []*v1alpha1.HelmApplication{app, copied} {
		if a == nil {
			continue
		}
		if err := im.restyle(ctx, a, l, t.of(chrt.Name())); err != nil {
			return err
		}
		if err := im.recategorize(ctx, a, im.Config.Category(chrt)); err != nil {
			return err
		}
	}
	return nil
}

// Withdraw suspends a version of the chart, once, and says whether the cluster has it: an administrator may release it again.
func (im *Importer) Withdraw(ctx context.Context, chart, version, reason string) (bool, error) {
	t, err := im.look(ctx)
	if err != nil {
		return false, err
	}
	v := t.find(chart, version)
	if v == nil || slices.Contains(t.record.Withdrawn, record.Item(record.Chart, chart, version)) {
		return false, nil
	}
	if v.State() == v1alpha1.StateActive {
		if err := im.setState(ctx, v, v1alpha1.StateSuspended, "Withdrawn by the catalog: "+reason); err != nil {
			return false, err
		}
	}
	item := record.Item(record.Chart, chart, version)
	t.record.Withdrawn = append(t.record.Withdrawn, item)
	return true, im.Record.Update(ctx, func(r *record.Record) { r.Withdraw(item) })
}

// Remember writes into the record what the App Store has of the catalog.
func (im *Importer) Remember(ctx context.Context) error {
	t, err := im.look(ctx)
	if err != nil {
		return err
	}
	return im.Record.Update(ctx, func(r *record.Record) {
		for name := range t.apps {
			for _, v := range t.of(name) {
				record.Raise(&r.Charts, name, v.GetChartVersion())
			}
		}
	})
}

// ImportDir imports every chart package (*.tgz) of dir, in the order of their names, and
// fails when one could not be imported, after trying the others.
func (im *Importer) ImportDir(ctx context.Context, dir string) error {
	files, err := filepath.Glob(filepath.Join(dir, "*.tgz"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("%s has no chart packages", dir)
	}
	sort.Strings(files)
	im.there = nil
	if _, err := im.look(ctx); err != nil {
		return err
	}
	var failed []string
	for _, file := range files {
		if err := im.ImportFile(ctx, file); err != nil {
			klog.Errorf("import %s: %v", filepath.Base(file), err)
			failed = append(failed, filepath.Base(file))
		}
	}
	// Also after a failure: the others are in.
	if err := im.Remember(ctx); err != nil {
		return err
	}
	if len(failed) > 0 {
		return fmt.Errorf("%d charts were not imported: %s", len(failed), strings.Join(failed, ", "))
	}
	return nil
}

// ImportFile imports one chart package, when the cluster takes it.
func (im *Importer) ImportFile(ctx context.Context, file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return im.Import(ctx, data)
}

// LeavesOut says why the cluster does not get the chart: its level, or a switch that is off.
func (im *Importer) LeavesOut(md *chart.Metadata) (string, error) {
	if why, err := im.Filter.Chart(md.Name); why != "" || err != nil {
		return why, err
	}
	if missing := requires.Parse(md.Annotations[requires.Annotation]).Missing(im.Switches); len(missing) > 0 {
		return "it requires " + strings.Join(missing, ", ") + ", which is off", nil
	}
	return "", nil
}

// Import imports one chart package, when the cluster takes it.
func (im *Importer) Import(ctx context.Context, data []byte) error {
	chrt, err := loader.LoadArchive(bytes.NewReader(data))
	if err != nil {
		return err
	}
	why, err := im.LeavesOut(chrt.Metadata)
	if err != nil {
		return err
	}
	if why != "" {
		klog.Infof("skip %s %s: %s", chrt.Name(), chrt.Metadata.Version, why)
		return nil
	}
	step, why, err := im.Wants(ctx, chrt.Name(), chrt.Metadata.Version)
	if err != nil {
		return err
	}
	switch step {
	case record.Leave:
		klog.Infof("leave %s %s out: %s", chrt.Name(), chrt.Metadata.Version, why)
		return nil
	case record.Refresh:
		klog.Infof("%s %s is there", chrt.Name(), chrt.Metadata.Version)
		if im.FollowsUpdates && im.there.record.Applied != nil {
			return nil
		}
		return im.Refresh(ctx, chrt)
	}
	pkg, n, err := registry.Package(data, im.ImageRegistry)
	if err != nil {
		return fmt.Errorf("put %s before the images of %s %s: %w", im.ImageRegistry, chrt.Name(), chrt.Metadata.Version, err)
	}
	if n > 0 {
		klog.V(1).Infof("%s %s: %s before %d images", chrt.Name(), chrt.Metadata.Version, im.ImageRegistry, n)
	}
	app, err := im.ensureApp(ctx, chrt)
	if err != nil {
		return err
	}
	_, err = im.ensureVersion(ctx, app, chrt, pkg)
	return err
}

// lookOf is how the App Store is to show the chart's app.
func (im *Importer) lookOf(chrt *chart.Chart) (look, error) {
	translated, err := descriptions.Annotation(im.Descriptions.Of(chrt))
	if err != nil {
		return look{}, err
	}
	summaries, err := descriptions.Annotation(im.Descriptions.Summaries(chrt))
	if err != nil {
		return look{}, err
	}
	return look{name: im.Config.AppName(chrt), icon: chrt.Metadata.Icon, badge: chrt.Metadata.Annotations[constants.BadgeAnnotationKey],
		requires:    chrt.Metadata.Annotations[requires.Annotation],
		description: im.Descriptions.English(chrt), descriptions: translated, summaries: summaries,
		ofChart: chrt.Metadata.Description}, nil
}

// ensureApp returns the catalog's app of the chart, made when there is none. It is known by the
// label catalog.petasus.io/chart, so an app of the same name that the catalog did not make, a
// user's or one openpitrix-jobs imported, is left alone. An app with another name than
// import-config.yaml gives it is renamed, and so is its store copy; both get the chart's icon, badge,
// requirement and description too.
func (im *Importer) ensureApp(ctx context.Context, chrt *chart.Chart) (*v1alpha1.HelmApplication, error) {
	t, err := im.look(ctx)
	if err != nil {
		return nil, err
	}
	if app := t.apps[chrt.Name()]; app != nil {
		klog.Infof("the app %s is there (%s)", app.Spec.Name, app.Name)
		return app, im.Refresh(ctx, chrt)
	}
	look, err := im.lookOf(chrt)
	if err != nil {
		return nil, err
	}
	name := look.name
	labels := map[string]string{
		BuiltinKey:                     "true",
		constants.CatalogChartLabelKey: chrt.Name(),
		constants.WorkspaceLabelKey:    constants.SystemWorkspace,
	}
	annotations := map[string]string{constants.CreatorAnnotationKey: creator}
	if category := im.Config.Category(chrt); category != "" {
		ctg, err := im.ensureCategory(ctx, category)
		if err != nil {
			return nil, err
		}
		labels[constants.CategoryIdLabelKey] = ctg.Name
		annotations[constants.CategoryAnnotationKey] = category
	}
	// Only when the app is made: its store copy gets the label with the others, and from then on
	// the App Store's managers may take it off, or put it on.
	if chrt.Metadata.Annotations[constants.SingleInstanceAnnotationKey] == "true" {
		labels[constants.SingleInstanceLabelKey] = "true"
	}
	if kind := chrt.Metadata.Annotations[constants.ModelAnnotationKey]; kind != "" {
		labels[constants.ModelLabelKey] = kind
	}
	if look.badge != "" {
		annotations[constants.BadgeAnnotationKey] = look.badge
	}
	if look.requires != "" {
		annotations[requires.Annotation] = look.requires
	}
	if look.descriptions != "" {
		annotations[constants.DescriptionsAnnotationKey] = look.descriptions
	}
	if look.summaries != "" {
		annotations[constants.SummariesAnnotationKey] = look.summaries
	}
	app := &v1alpha1.HelmApplication{
		ObjectMeta: metav1.ObjectMeta{
			Name:        idutils.GetUuid36(v1alpha1.HelmApplicationIdPrefix),
			Labels:      labels,
			Annotations: annotations,
		},
		Spec: v1alpha1.HelmApplicationSpec{
			Name:        name,
			Description: look.description,
			Icon:        chrt.Metadata.Icon,
			AppHome:     chrt.Metadata.Home,
		},
	}
	if err := im.Client.Create(ctx, app); err != nil {
		return nil, fmt.Errorf("create the app %s: %w", name, err)
	}
	klog.Infof("made the app %s (%s)", name, app.Name)
	t.apps[chrt.Name()] = app
	return app, nil
}

// ensureCategory returns the category of the name, made when there is none.
func (im *Importer) ensureCategory(ctx context.Context, name string) (*v1alpha1.HelmCategory, error) {
	categories := &v1alpha1.HelmCategoryList{}
	if err := im.Client.List(ctx, categories); err != nil {
		return nil, fmt.Errorf("list the categories: %w", err)
	}
	for i := range categories.Items {
		if categories.Items[i].Spec.Name == name {
			return &categories.Items[i], nil
		}
	}
	ctg := &v1alpha1.HelmCategory{
		ObjectMeta: metav1.ObjectMeta{
			Name:        idutils.GetUuid36(v1alpha1.HelmCategoryIdPrefix),
			Annotations: map[string]string{constants.CreatorAnnotationKey: creator},
		},
		Spec: v1alpha1.HelmCategorySpec{Name: name, Description: im.Config.Icon(name)},
	}
	if err := im.Client.Create(ctx, ctg); err != nil {
		return nil, fmt.Errorf("create the category %s: %w", name, err)
	}
	klog.Infof("made the category %s (%s)", name, ctg.Name)
	return ctg, nil
}

// ensureVersion returns the app's active version of the chart: the package uploaded, the
// version made and made active, whichever of these is not done yet.
func (im *Importer) ensureVersion(ctx context.Context, app *v1alpha1.HelmApplication, chrt *chart.Chart, data []byte) (*v1alpha1.HelmApplicationVersion, error) {
	t, err := im.look(ctx)
	if err != nil {
		return nil, err
	}
	ver := t.find(chrt.Name(), chrt.Metadata.Version)
	workspace := app.GetWorkspace()
	if workspace == "" {
		workspace = constants.SystemWorkspace
	}
	if ver == nil {
		id := idutils.GetUuid36(v1alpha1.HelmApplicationVersionIdPrefix)
		// The package goes first: a version names its package (dataKey) from the start.
		if err := im.Store.Upload(ctx, path.Join(workspace, id), id, data); err != nil {
			return nil, fmt.Errorf("upload %s %s: %w", chrt.Name(), chrt.Metadata.Version, err)
		}
		ver = &v1alpha1.HelmApplicationVersion{
			ObjectMeta: metav1.ObjectMeta{
				Name: id,
				Labels: map[string]string{
					constants.ChartApplicationIdLabelKey: app.GetHelmApplicationId(),
					constants.WorkspaceLabelKey:          workspace,
				},
				Annotations: map[string]string{constants.CreatorAnnotationKey: creator},
				OwnerReferences: []metav1.OwnerReference{{
					APIVersion: v1alpha1.SchemeGroupVersion.String(),
					Kind:       v1alpha1.ResourceKindHelmApplication,
					Name:       app.Name,
					UID:        app.UID,
				}},
			},
			Spec: v1alpha1.HelmApplicationVersionSpec{
				Metadata: &v1alpha1.Metadata{
					Name:        chrt.Name(),
					Version:     chrt.Metadata.Version,
					AppVersion:  chrt.Metadata.AppVersion,
					Description: chrt.Metadata.Description,
					Icon:        chrt.Metadata.Icon,
					Home:        chrt.Metadata.Home,
					Sources:     chrt.Metadata.Sources,
					Maintainers: maintainers(chrt.Metadata.Maintainers),
					Keywords:    chrt.Metadata.Keywords,
				},
				DataKey: id,
			},
		}
		if err := im.Client.Create(ctx, ver); err != nil {
			return nil, fmt.Errorf("create the version %s %s: %w", app.GetTrueName(), chrt.Metadata.Version, err)
		}
		klog.Infof("made the version %s %s (%s)", app.GetTrueName(), chrt.Metadata.Version, ver.Name)
	} else if ver.Spec.DataKey == "" {
		return nil, fmt.Errorf("the version %s %s (%s) has no package, and was not made by the catalog: delete it, and the catalog makes it again",
			app.GetTrueName(), chrt.Metadata.Version, ver.Name)
	}
	made := len(t.of(chrt.Name()))
	if t.find(chrt.Name(), chrt.Metadata.Version) == nil {
		id := app.GetHelmApplicationId()
		t.versions[id] = append(t.versions[id], *ver)
		ver = &t.versions[id][made]
	}
	// As an App Store reviewer releasing it would.
	return ver, im.setState(ctx, ver, v1alpha1.StateActive, "")
}

// setState gives the version the state, in the App Store and in ver.
func (im *Importer) setState(ctx context.Context, ver *v1alpha1.HelmApplicationVersion, state, message string) error {
	const tries = 5
	for i := 0; i < tries; i++ {
		// Whole, as ver may be without its icon and the like.
		now := &v1alpha1.HelmApplicationVersion{}
		if err := im.Client.Get(ctx, client.ObjectKey{Name: ver.Name}, now); err != nil {
			return err
		}
		if now.State() != state {
			now.Status.State = state
			now.Status.Audit = append(now.Status.Audit, v1alpha1.Audit{State: state, Time: metav1.Now(), Operator: creator, Message: message})
			err := im.Client.Status().Update(ctx, now)
			if apierrors.IsConflict(err) {
				klog.Warningf("make the version %s %s: conflict, try %d", ver.Name, state, i+1)
				continue
			}
			if err != nil {
				return fmt.Errorf("make the version %s %s: %w", ver.Name, state, err)
			}
			klog.Infof("the version %s is %s", ver.Name, state)
		}
		ver.Status = now.Status
		return nil
	}
	return fmt.Errorf("make the version %s %s: still conflicting after %d tries", ver.Name, state, tries)
}

// look is how the App Store shows an app, not what a version of it installs.
type look struct {
	name, icon, badge string
	// requires is of the app's newest chart: the App Store says it on the app's card.
	requires string
	// description is in English, and descriptions the same in the console's other languages, as the
	// annotation holds them.
	description, descriptions string
	// summaries are the same in one line each, English too, as the annotation holds them.
	summaries string
	// ofChart is the chart's own description, which an app has from an import without this one.
	ofChart string
}

// ownDescription is the summaries of an app whose description someone wrote in the App Store. The
// console shows that one, and no text of the catalog's.
const ownDescription = "{}"

// restyle gives the app the look, when it has another. A description that someone wrote in the App
// Store stays, without the translations and the summaries, which are of the chart's.
func (im *Importer) restyle(ctx context.Context, app *v1alpha1.HelmApplication, l look, versions []v1alpha1.HelmApplicationVersion) error {
	was := look{name: app.Spec.Name, icon: app.Spec.Icon, badge: app.Annotations[constants.BadgeAnnotationKey],
		requires:    app.Annotations[requires.Annotation],
		description: app.Spec.Description, descriptions: app.Annotations[constants.DescriptionsAnnotationKey],
		summaries: app.Annotations[constants.SummariesAnnotationKey], ofChart: l.ofChart}
	if !fromTheCatalog(was, l, versions) {
		l.description, l.descriptions, l.summaries = was.description, "", ownDescription
	}
	if was == l {
		return nil
	}
	klog.Infof("giving the app %s (%s) its name, icon, badge, requirement and description", l.name, app.Name)
	patch := client.MergeFrom(app.DeepCopy())
	app.Spec.Name, app.Spec.Icon, app.Spec.Description = l.name, l.icon, l.description
	for key, value := range map[string]string{constants.BadgeAnnotationKey: l.badge, requires.Annotation: l.requires,
		constants.DescriptionsAnnotationKey: l.descriptions, constants.SummariesAnnotationKey: l.summaries} {
		if value == "" {
			delete(app.Annotations, key)
		} else {
			metav1.SetMetaDataAnnotation(&app.ObjectMeta, key, value)
		}
	}
	if err := im.Client.Patch(ctx, app, patch); err != nil {
		return fmt.Errorf("give the app %s its name %s, icon, badge, requirement and description: %w", app.Name, l.name, err)
	}
	return nil
}

// fromTheCatalog says whether the description an app has came from the catalog: it has translations,
// which go with an edit, or it is the catalog's or the chart's, or that of a version imported before.
func fromTheCatalog(was, l look, versions []v1alpha1.HelmApplicationVersion) bool {
	if was.descriptions != "" || was.description == "" || descriptions.Same(was.description, l.description) || descriptions.Same(was.description, l.ofChart) {
		return true
	}
	for i := range versions {
		if md := versions[i].Spec.Metadata; md != nil && md.Description == was.description {
			return true
		}
	}
	return false
}

// storeCopy is the app's store copy, nil when there is none.
func (im *Importer) storeCopy(ctx context.Context, app *v1alpha1.HelmApplication) (*v1alpha1.HelmApplication, error) {
	copied := &v1alpha1.HelmApplication{}
	err := im.Client.Get(ctx, client.ObjectKey{Name: app.Name + v1alpha1.HelmApplicationAppStoreSuffix}, copied)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return copied, nil
}

// modelsWere is the category of the model apps before they had one of their own, from when an app did
// not say yet which one the catalog gave it.
const modelsWere = "AI/ML"

// recategorize moves the app to the category, once, when it is still in the one that the catalog gave
// it before. One that an administrator moved stays where it is.
func (im *Importer) recategorize(ctx context.Context, app *v1alpha1.HelmApplication, category string) error {
	given := app.Annotations[constants.CategoryAnnotationKey]
	if given == "" && app.Labels[constants.ModelLabelKey] != "" {
		given = modelsWere
	}
	if category == "" || given == "" || given == category {
		return nil
	}
	categories := &v1alpha1.HelmCategoryList{}
	if err := im.Client.List(ctx, categories); err != nil {
		return fmt.Errorf("list the categories: %w", err)
	}
	patch := client.MergeFrom(app.DeepCopy())
	for i := range categories.Items {
		if ctg := &categories.Items[i]; ctg.Name != app.GetHelmCategoryId() || ctg.Spec.Name != given {
			continue
		}
		to, err := im.ensureCategory(ctx, category)
		if err != nil {
			return err
		}
		klog.Infof("moving the app %s (%s) from the category %s to %s", app.Spec.Name, app.Name, given, category)
		app.Labels[constants.CategoryIdLabelKey] = to.Name
		break
	}
	metav1.SetMetaDataAnnotation(&app.ObjectMeta, constants.CategoryAnnotationKey, category)
	if err := im.Client.Patch(ctx, app, patch); err != nil {
		return fmt.Errorf("give the app %s the category %s: %w", app.Name, category, err)
	}
	return nil
}

func maintainers(in []*chart.Maintainer) []*v1alpha1.Maintainer {
	out := make([]*v1alpha1.Maintainer, 0, len(in))
	for _, m := range in {
		out = append(out, &v1alpha1.Maintainer{Name: m.Name, Email: m.Email, URL: m.URL})
	}
	return out
}
