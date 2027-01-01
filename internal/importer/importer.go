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

// Changed for kaas-app-catalog (2026): taken from petasus-ai/openpitrix-jobs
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
	"sort"
	"strings"

	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chart/loader"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-app-catalog/internal/apis/application/v1alpha1"
	"github.com/petasus-ai/kaas-app-catalog/internal/constants"
	"github.com/petasus-ai/kaas-app-catalog/internal/descriptions"
	"github.com/petasus-ai/kaas-app-catalog/internal/idutils"
	"github.com/petasus-ai/kaas-app-catalog/internal/level"
	"github.com/petasus-ai/kaas-app-catalog/internal/registry"
	"github.com/petasus-ai/kaas-app-catalog/internal/requires"
	"github.com/petasus-ai/kaas-app-catalog/internal/s3"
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

// LoadConfig reads import-config.yaml.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c := &Config{}
	if err := yaml.UnmarshalStrict(data, c); err != nil {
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
	var failed []string
	for _, file := range files {
		if err := im.ImportFile(ctx, file); err != nil {
			klog.Errorf("import %s: %v", filepath.Base(file), err)
			failed = append(failed, filepath.Base(file))
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("%d charts were not imported: %s", len(failed), strings.Join(failed, ", "))
	}
	return nil
}

// ImportFile imports one chart package.
func (im *Importer) ImportFile(ctx context.Context, file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	chrt, err := loader.LoadArchive(bytes.NewReader(data))
	if err != nil {
		return err
	}
	why, err := im.Filter.Chart(chrt.Name())
	if err != nil {
		return err
	}
	if why != "" {
		klog.Infof("skip %s %s: %s", chrt.Name(), chrt.Metadata.Version, why)
		return nil
	}
	if missing := requires.Parse(chrt.Metadata.Annotations[requires.Annotation]).Missing(im.Switches); len(missing) > 0 {
		klog.Infof("skip %s %s: it requires %s, which is off", chrt.Name(), chrt.Metadata.Version, strings.Join(missing, ", "))
		return nil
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

// ensureApp returns the catalog's app of the chart, made when there is none. It is known by the
// label catalog.petasus.io/chart, so an app of the same name that the catalog did not make, a
// user's or one openpitrix-jobs imported, is left alone. An app with another name than
// import-config.yaml gives it is renamed, and so is its store copy; both get the chart's icon, badge,
// requirement and description too.
func (im *Importer) ensureApp(ctx context.Context, chrt *chart.Chart) (*v1alpha1.HelmApplication, error) {
	name := im.Config.AppName(chrt)
	translated, err := descriptions.Annotation(im.Descriptions.Of(chrt))
	if err != nil {
		return nil, err
	}
	summaries, err := descriptions.Annotation(im.Descriptions.Summaries(chrt))
	if err != nil {
		return nil, err
	}
	look := look{name: name, icon: chrt.Metadata.Icon, badge: chrt.Metadata.Annotations[constants.BadgeAnnotationKey],
		requires:    chrt.Metadata.Annotations[requires.Annotation],
		description: im.Descriptions.English(chrt), descriptions: translated, summaries: summaries,
		ofChart: chrt.Metadata.Description}
	apps := &v1alpha1.HelmApplicationList{}
	if err := im.Client.List(ctx, apps, client.MatchingLabels{BuiltinKey: "true", constants.CatalogChartLabelKey: chrt.Name()}); err != nil {
		return nil, fmt.Errorf("list the catalog's apps: %w", err)
	}
	sort.Slice(apps.Items, func(i, j int) bool { return apps.Items[i].Name < apps.Items[j].Name })
	for i := range apps.Items {
		app := &apps.Items[i]
		// A store copy has the labels of its app, the built-in one among them.
		if strings.HasSuffix(app.Name, v1alpha1.HelmApplicationAppStoreSuffix) {
			continue
		}
		klog.Infof("the app %s is there (%s)", name, app.Name)
		versions, err := im.versions(ctx, app)
		if err != nil {
			return nil, err
		}
		if err := im.restyle(ctx, app, look, versions); err != nil {
			return nil, err
		}
		if err := im.restyleStoreCopy(ctx, app, look, versions); err != nil {
			return nil, err
		}
		return app, nil
	}

	labels := map[string]string{
		BuiltinKey:                     "true",
		constants.CatalogChartLabelKey: chrt.Name(),
		constants.WorkspaceLabelKey:    constants.SystemWorkspace,
	}
	if category := im.Config.Category(chrt); category != "" {
		ctg, err := im.ensureCategory(ctx, category)
		if err != nil {
			return nil, err
		}
		labels[constants.CategoryIdLabelKey] = ctg.Name
	}
	// Only when the app is made: its store copy gets the label with the others, and from then on
	// the App Store's managers may take it off, or put it on.
	if chrt.Metadata.Annotations[constants.SingleInstanceAnnotationKey] == "true" {
		labels[constants.SingleInstanceLabelKey] = "true"
	}
	if kind := chrt.Metadata.Annotations[constants.ModelAnnotationKey]; kind != "" {
		labels[constants.ModelLabelKey] = kind
	}
	annotations := map[string]string{constants.CreatorAnnotationKey: creator}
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

// versions are the app's.
func (im *Importer) versions(ctx context.Context, app *v1alpha1.HelmApplication) ([]v1alpha1.HelmApplicationVersion, error) {
	list := &v1alpha1.HelmApplicationVersionList{}
	if err := im.Client.List(ctx, list, client.MatchingLabels{constants.ChartApplicationIdLabelKey: app.GetHelmApplicationId()}); err != nil {
		return nil, fmt.Errorf("list the versions of %s: %w", app.Name, err)
	}
	return list.Items, nil
}

// ensureVersion returns the app's active version of the chart: the package uploaded, the
// version made and made active, whichever of these is not done yet.
func (im *Importer) ensureVersion(ctx context.Context, app *v1alpha1.HelmApplication, chrt *chart.Chart, data []byte) (*v1alpha1.HelmApplicationVersion, error) {
	versions, err := im.versions(ctx, app)
	if err != nil {
		return nil, err
	}
	var ver *v1alpha1.HelmApplicationVersion
	for i := range versions {
		if v := &versions[i]; v.GetChartVersion() == chrt.Metadata.Version {
			ver = v
			break
		}
	}
	if ver != nil && ver.Spec.DataKey != "" && ver.State() == v1alpha1.StateActive {
		klog.Infof("the version %s %s is there and active (%s)", app.GetTrueName(), chrt.Metadata.Version, ver.Name)
		return ver, nil
	}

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
	return im.activate(ctx, ver)
}

// activate makes the version active, as an App Store reviewer releasing it would.
func (im *Importer) activate(ctx context.Context, ver *v1alpha1.HelmApplicationVersion) (*v1alpha1.HelmApplicationVersion, error) {
	const tries = 5
	name := ver.Name
	for i := 0; i < tries; i++ {
		if ver.State() == v1alpha1.StateActive {
			return ver, nil
		}
		ver.Status.State = v1alpha1.StateActive
		ver.Status.Audit = append(ver.Status.Audit, v1alpha1.Audit{State: v1alpha1.StateActive, Time: metav1.Now(), Operator: creator})
		err := im.Client.Status().Update(ctx, ver)
		if err == nil {
			klog.Infof("the version %s is active", name)
			return ver, nil
		}
		if !apierrors.IsConflict(err) {
			return nil, fmt.Errorf("activate the version %s: %w", name, err)
		}
		klog.Warningf("activate the version %s: conflict, try %d", name, i+1)
		ver = &v1alpha1.HelmApplicationVersion{}
		if err := im.Client.Get(ctx, client.ObjectKey{Name: name}, ver); err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("activate the version %s: still conflicting after %d tries", name, tries)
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

// restyleStoreCopy does the same to the app's store copy, when there is one.
func (im *Importer) restyleStoreCopy(ctx context.Context, app *v1alpha1.HelmApplication, l look, versions []v1alpha1.HelmApplicationVersion) error {
	copied := &v1alpha1.HelmApplication{}
	err := im.Client.Get(ctx, client.ObjectKey{Name: app.Name + v1alpha1.HelmApplicationAppStoreSuffix}, copied)
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return im.restyle(ctx, copied, l, versions)
}

func maintainers(in []*chart.Maintainer) []*v1alpha1.Maintainer {
	out := make([]*v1alpha1.Maintainer, 0, len(in))
	for _, m := range in {
		out = append(out, &v1alpha1.Maintainer{Name: m.Name, Email: m.Email, URL: m.URL})
	}
	return out
}
