package importer

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/chartutil"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/petasus-ai/kaas-catalog/internal/apis/application/v1alpha1"
	"github.com/petasus-ai/kaas-catalog/internal/constants"
	"github.com/petasus-ai/kaas-catalog/internal/descriptions"
	"github.com/petasus-ai/kaas-catalog/internal/level"
	"github.com/petasus-ai/kaas-catalog/internal/requires"
)

// memStore is an S3 store in memory.
type memStore struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func (m *memStore) Upload(_ context.Context, key, _ string, body []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.objects == nil {
		m.objects = map[string][]byte{}
	}
	m.objects[key] = append([]byte(nil), body...)
	return nil
}

func newScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	if err := v1alpha1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	return s
}

func newClient(t *testing.T, objs ...client.Object) client.Client {
	return fake.NewClientBuilder().WithScheme(newScheme(t)).
		WithStatusSubresource(&v1alpha1.HelmApplicationVersion{}, &v1alpha1.HelmApplication{}).
		WithObjects(objs...).Build()
}

// writeChart packages a chart of the name and version into dir.
func writeChart(t *testing.T, dir, name, version string, annotations map[string]string) string {
	t.Helper()
	c := &chart.Chart{
		Metadata: &chart.Metadata{
			APIVersion: "v2", Name: name, Version: version, AppVersion: "1.0", Description: name + " for tests",
			Icon: "data:image/svg+xml;base64,PHN2Zy8+", Home: "https://example.org/" + name, Annotations: annotations,
			Maintainers: []*chart.Maintainer{{Name: "Petasus"}},
		},
		Templates: []*chart.File{{Name: "templates/cm.yaml", Data: []byte("apiVersion: v1\nkind: ConfigMap\nmetadata: {name: x}\n")}},
	}
	file, err := chartutil.Save(c, dir)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

var testConfig = &Config{
	CategoryIcon: map[string]string{"Database & Cache": "database"},
	AppCategory:  map[string]string{"postgresql": "Database & Cache"},
}

func TestImportDirMakesBuiltinAppsWithActiveVersions(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	pgFile := writeChart(t, dir, "postgresql", "1.0.0", nil)
	writeChart(t, dir, "gitea", "1.0.0", nil)
	c := newClient(t)
	store := &memStore{}
	im := &Importer{Client: c, Store: store, Config: testConfig}
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}

	apps := &v1alpha1.HelmApplicationList{}
	if err := c.List(ctx, apps); err != nil {
		t.Fatal(err)
	}
	if len(apps.Items) != 2 {
		t.Fatalf("%d apps, want 2", len(apps.Items))
	}
	byName := map[string]v1alpha1.HelmApplication{}
	for _, a := range apps.Items {
		byName[a.Spec.Name] = a
		if a.Labels[BuiltinKey] != "true" || a.Labels[constants.WorkspaceLabelKey] != constants.SystemWorkspace {
			t.Errorf("%s: labels %v", a.Spec.Name, a.Labels)
		}
	}
	pg := byName["postgresql"]
	if pg.Labels[constants.CategoryIdLabelKey] == "" {
		t.Errorf("postgresql has no category")
	}
	if pg.Spec.Icon == "" || pg.Spec.Description != "postgresql for tests" {
		t.Errorf("postgresql spec %+v", pg.Spec)
	}
	if _, ok := byName["gitea"].Labels[constants.CategoryIdLabelKey]; ok {
		t.Errorf("gitea has a category; import-config.yaml gives it none")
	}

	cats := &v1alpha1.HelmCategoryList{}
	if err := c.List(ctx, cats); err != nil {
		t.Fatal(err)
	}
	if len(cats.Items) != 1 || cats.Items[0].Spec.Name != "Database & Cache" || cats.Items[0].Spec.Description != "database" {
		t.Fatalf("categories %+v", cats.Items)
	}

	versions := &v1alpha1.HelmApplicationVersionList{}
	if err := c.List(ctx, versions, client.MatchingLabels{constants.ChartApplicationIdLabelKey: pg.Name}); err != nil {
		t.Fatal(err)
	}
	if len(versions.Items) != 1 {
		t.Fatalf("%d versions of postgresql", len(versions.Items))
	}
	v := versions.Items[0]
	if v.State() != v1alpha1.StateActive || v.Spec.DataKey != v.Name || v.GetChartVersion() != "1.0.0" {
		t.Fatalf("version state %s, dataKey %s, chart version %s", v.State(), v.Spec.DataKey, v.GetChartVersion())
	}
	if len(v.OwnerReferences) != 1 || v.OwnerReferences[0].Name != pg.Name {
		t.Fatalf("owner references %+v", v.OwnerReferences)
	}
	want, _ := os.ReadFile(pgFile)
	if got := store.objects[constants.SystemWorkspace+"/"+v.Name]; !bytes.Equal(got, want) {
		t.Fatalf("the store has %d bytes at %s/%s, want the package's %d", len(got), constants.SystemWorkspace, v.Name, len(want))
	}
}

func TestImportDirAgainChangesNothing(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeChart(t, dir, "postgresql", "1.0.0", nil)
	c := newClient(t)
	store := &memStore{}
	im := &Importer{Client: c, Store: store, Config: testConfig}
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	// The App Store copies the active app into the store, labels and all.
	apps := &v1alpha1.HelmApplicationList{}
	_ = c.List(ctx, apps)
	orig := apps.Items[0]
	copied := orig.DeepCopy()
	copied.ObjectMeta = metav1.ObjectMeta{Name: orig.Name + "-store", Labels: orig.Labels}
	if err := c.Create(ctx, copied); err != nil {
		t.Fatal(err)
	}

	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	_ = c.List(ctx, apps)
	if len(apps.Items) != 2 {
		t.Fatalf("%d apps after the second run, want the app and its store copy", len(apps.Items))
	}
	versions := &v1alpha1.HelmApplicationVersionList{}
	_ = c.List(ctx, versions)
	if len(versions.Items) != 1 {
		t.Fatalf("%d versions after the second run", len(versions.Items))
	}
	if len(store.objects) != 1 {
		t.Fatalf("%d packages uploaded", len(store.objects))
	}

	// A new chart version is a new version of the same app.
	writeChart(t, dir, "postgresql", "1.0.1", nil)
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	_ = c.List(ctx, versions)
	if len(versions.Items) != 2 {
		t.Fatalf("%d versions after a new chart version", len(versions.Items))
	}
}

func TestImportActivatesAVersionLeftInactive(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeChart(t, dir, "postgresql", "1.0.0", nil)
	app := &v1alpha1.HelmApplication{
		ObjectMeta: metav1.ObjectMeta{Name: "app-1", Labels: map[string]string{BuiltinKey: "true", constants.CatalogChartLabelKey: "postgresql", constants.WorkspaceLabelKey: constants.SystemWorkspace}},
		Spec:       v1alpha1.HelmApplicationSpec{Name: "postgresql"},
	}
	ver := &v1alpha1.HelmApplicationVersion{
		ObjectMeta: metav1.ObjectMeta{Name: "appv-1", Labels: map[string]string{constants.ChartApplicationIdLabelKey: "app-1"}},
		Spec:       v1alpha1.HelmApplicationVersionSpec{Metadata: &v1alpha1.Metadata{Name: "postgresql", Version: "1.0.0"}, DataKey: "appv-1"},
	}
	c := newClient(t, app, ver)
	store := &memStore{}
	im := &Importer{Client: c, Store: store, Config: testConfig}
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	got := &v1alpha1.HelmApplicationVersion{}
	_ = c.Get(ctx, client.ObjectKey{Name: "appv-1"}, got)
	if got.State() != v1alpha1.StateActive {
		t.Fatalf("state %s", got.State())
	}
	if len(store.objects) != 0 {
		t.Fatalf("uploaded %d packages for a version that has one", len(store.objects))
	}
}

func TestImportRenamesAnAppAndItsStoreCopy(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeChart(t, dir, "postgresql", "1.0.0", nil)
	labels := map[string]string{BuiltinKey: "true", constants.CatalogChartLabelKey: "postgresql"}
	app := &v1alpha1.HelmApplication{ObjectMeta: metav1.ObjectMeta{Name: "app-1", Labels: labels}, Spec: v1alpha1.HelmApplicationSpec{Name: "postgresql"}}
	copied := &v1alpha1.HelmApplication{ObjectMeta: metav1.ObjectMeta{Name: "app-1-store", Labels: labels}, Spec: v1alpha1.HelmApplicationSpec{Name: "postgresql"}}
	c := newClient(t, app, copied)
	cfg := &Config{AppNameReplace: map[string]string{"postgresql": "PostgreSQL"}}
	im := &Importer{Client: c, Store: &memStore{}, Config: cfg}
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"app-1", "app-1-store"} {
		got := &v1alpha1.HelmApplication{}
		_ = c.Get(ctx, client.ObjectKey{Name: name}, got)
		if got.Spec.Name != "PostgreSQL" {
			t.Errorf("%s is named %q", name, got.Spec.Name)
		}
	}
	apps := &v1alpha1.HelmApplicationList{}
	_ = c.List(ctx, apps)
	if len(apps.Items) != 2 {
		t.Fatalf("%d apps: the store copy was taken for the app", len(apps.Items))
	}
}

// An app of the chart's name and version that the catalog did not make, a user's or a built-in one
// of openpitrix-jobs, is neither taken over nor in the way.
func TestImportLeavesAnotherAppOfTheNameAlone(t *testing.T) {
	ctx := context.Background()
	for what, labels := range map[string]map[string]string{
		"a user's":          {constants.WorkspaceLabelKey: "team-a"},
		"openpitrix-jobs's": {BuiltinKey: "true", constants.WorkspaceLabelKey: constants.SystemWorkspace},
	} {
		for _, version := range []string{"1.0.0", "16.7.27"} {
			t.Run(what+" "+version, func(t *testing.T) {
				dir := t.TempDir()
				writeChart(t, dir, "postgresql", "1.0.0", nil)
				other := &v1alpha1.HelmApplication{
					ObjectMeta: metav1.ObjectMeta{Name: "app-1", Labels: labels},
					Spec:       v1alpha1.HelmApplicationSpec{Name: "postgresql", Description: "another"},
				}
				copied := other.DeepCopy()
				copied.Name = "app-1-store"
				ver := &v1alpha1.HelmApplicationVersion{
					ObjectMeta: metav1.ObjectMeta{Name: "appv-1", Labels: map[string]string{constants.ChartApplicationIdLabelKey: "app-1"}},
					Spec:       v1alpha1.HelmApplicationVersionSpec{Metadata: &v1alpha1.Metadata{Name: "postgresql", Version: version}, DataKey: "appv-1"},
					Status:     v1alpha1.HelmApplicationVersionStatus{State: v1alpha1.StateActive},
				}
				c := newClient(t, other, copied, ver)
				im := &Importer{Client: c, Store: &memStore{}, Config: testConfig}
				for run := 1; run <= 2; run++ {
					if err := im.ImportDir(ctx, dir); err != nil {
						t.Fatal(err)
					}
					apps, versions := &v1alpha1.HelmApplicationList{}, &v1alpha1.HelmApplicationVersionList{}
					_, _ = c.List(ctx, apps), c.List(ctx, versions)
					if len(apps.Items) != 3 || len(versions.Items) != 2 {
						t.Fatalf("run %d: %d apps and %d versions, want the other, its copy and the catalog's, and a version each",
							run, len(apps.Items), len(versions.Items))
					}
					for _, v := range versions.Items {
						if v.Name != "appv-1" && (v.Labels[constants.ChartApplicationIdLabelKey] == "app-1" || v.State() != v1alpha1.StateActive) {
							t.Fatalf("run %d: the catalog's version %+v", run, v)
						}
					}
				}
			})
		}
	}
}

func TestImportLeavesOutWhatASwitchTurnsOff(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeChart(t, dir, "vllm", "1.0.0", map[string]string{requires.Annotation: requires.GPU})
	c := newClient(t)
	im := &Importer{Client: c, Store: &memStore{}, Config: testConfig}
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	apps := &v1alpha1.HelmApplicationList{}
	_ = c.List(ctx, apps)
	if len(apps.Items) != 0 {
		t.Fatalf("imported a GPU chart with gpu off")
	}
	im.Switches = requires.Set{requires.GPU: true}
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	_ = c.List(ctx, apps)
	if len(apps.Items) != 1 {
		t.Fatalf("did not import the GPU chart with gpu on")
	}
}

func TestImportTakesTheChartsOfTheLevel(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeChart(t, dir, "postgresql", "1.0.0", nil)
	writeChart(t, dir, "kafka", "1.0.0", nil)
	writeChart(t, dir, "pulsar", "1.0.0", nil)
	c := newClient(t)
	filter := &level.Filter{Levels: &level.Levels{Charts: map[string]level.Level{
		"postgresql": level.Minimal, "kafka": level.Standard, "pulsar": level.Full,
	}}}
	im := &Importer{Client: c, Store: &memStore{}, Config: testConfig, Filter: filter}
	// Up, the level adds what is missing; down again, it takes nothing away.
	for _, step := range []struct {
		level level.Level
		apps  int
	}{{level.Minimal, 1}, {level.Standard, 2}, {level.Full, 3}, {level.Minimal, 3}} {
		filter.Level = step.level
		if err := im.ImportDir(ctx, dir); err != nil {
			t.Fatal(err)
		}
		apps := &v1alpha1.HelmApplicationList{}
		_ = c.List(ctx, apps)
		if len(apps.Items) != step.apps {
			t.Fatalf("%d apps at the level %s, want %d", len(apps.Items), step.level, step.apps)
		}
	}

	delete(filter.Levels.Charts, "kafka")
	if err := im.ImportDir(ctx, dir); err == nil {
		t.Fatal("no error for a chart without a level")
	}
}

func TestImportDirFailsAfterTryingEveryChart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a-broken.tgz"), []byte("not a chart"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeChart(t, dir, "postgresql", "1.0.0", nil)
	c := newClient(t)
	im := &Importer{Client: c, Store: &memStore{}, Config: testConfig}
	if err := im.ImportDir(ctx, dir); err == nil {
		t.Fatal("no error for a broken package")
	}
	apps := &v1alpha1.HelmApplicationList{}
	_ = c.List(ctx, apps)
	if len(apps.Items) != 1 {
		t.Fatalf("the chart after the broken one was not imported")
	}
	if err := im.ImportDir(ctx, t.TempDir()); err == nil {
		t.Fatal("no error for an empty directory")
	}
}

func TestLoadConfigRefusesUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "import-config.yaml")
	if err := os.WriteFile(path, []byte("appCategories: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); err == nil {
		t.Fatal("a misspelt key passed")
	}
}

// The registry goes into the package the App Store keeps, before the image's own registry.
func TestImportPutsTheRegistryBeforeTheImages(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	values := "# The image.\nimage:\n  registry: quay.io\n  repository: edgestack/postgres\n  tag: 18-alpine\n"
	c := &chart.Chart{
		Metadata: &chart.Metadata{APIVersion: "v2", Name: "postgresql", Version: "1.0.0", AppVersion: "18"},
		Raw:      []*chart.File{{Name: chartutil.ValuesfileName, Data: []byte(values)}},
		Templates: []*chart.File{{Name: "templates/pod.yaml",
			Data: []byte("apiVersion: v1\nkind: Pod\nmetadata: {name: x}\nspec: {containers: [{name: x, image: '{{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}'}]}\n")}},
	}
	if _, err := chartutil.Save(c, dir); err != nil {
		t.Fatal(err)
	}
	store := &memStore{}
	im := &Importer{Client: newClient(t), Store: store, Config: testConfig, ImageRegistry: "harbor.example:32443/kaas-catalog"}
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if len(store.objects) != 1 {
		t.Fatalf("%d packages", len(store.objects))
	}
	for key, pkg := range store.objects {
		got, err := loader.LoadArchive(bytes.NewReader(pkg))
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		var raw string
		for _, f := range got.Raw {
			if f.Name == chartutil.ValuesfileName {
				raw = string(f.Data)
			}
		}
		if want := strings.Replace(values, "quay.io", "harbor.example:32443/kaas-catalog/quay.io", 1); raw != want {
			t.Fatalf("values.yaml\n%s\nwant\n%s", raw, want)
		}
		if reg := got.Values["image"].(map[string]interface{})["registry"]; reg != "harbor.example:32443/kaas-catalog/quay.io" {
			t.Fatalf("the values' registry is %v", reg)
		}
	}
}

// An app that is there gets its chart's icon and badge, and so does its store copy: they are how
// the App Store shows the app, whatever version made it.
func TestImportGivesAnAppItsIconAndBadge(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeChart(t, dir, "mysql-operator", "1.0.0", map[string]string{constants.BadgeAnnotationKey: "OP"})
	labels := map[string]string{BuiltinKey: "true", constants.CatalogChartLabelKey: "mysql-operator"}
	app := &v1alpha1.HelmApplication{
		ObjectMeta: metav1.ObjectMeta{Name: "app-1", Labels: labels, Annotations: map[string]string{constants.CreatorAnnotationKey: "admin"}},
		Spec:       v1alpha1.HelmApplicationSpec{Name: "mysql-operator", Icon: "old", Description: "kept"},
	}
	copied := app.DeepCopy()
	copied.Name = "app-1-store"
	look := func(c client.Client, name string) (string, string, string) {
		got := &v1alpha1.HelmApplication{}
		if err := c.Get(ctx, client.ObjectKey{Name: name}, got); err != nil {
			t.Fatal(err)
		}
		return got.Spec.Icon, got.Annotations[constants.BadgeAnnotationKey], got.Annotations[constants.CreatorAnnotationKey]
	}
	c := newClient(t, app, copied)
	im := &Importer{Client: c, Store: &memStore{}, Config: testConfig}
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"app-1", "app-1-store"} {
		if icon, badge, by := look(c, name); icon != "data:image/svg+xml;base64,PHN2Zy8+" || badge != "OP" || by != "admin" {
			t.Errorf("%s: icon %q, badge %q, made by %q", name, icon, badge, by)
		}
	}
	// The chart's badge goes: so does the app's.
	writeChart(t, dir, "mysql-operator", "1.0.0", nil)
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if _, badge, _ := look(c, "app-1-store"); badge != "" {
		t.Errorf("the badge %q stays", badge)
	}
	// An app the import makes has the badge from the start.
	c = newClient(t)
	im.Client = c
	writeChart(t, dir, "mysql-operator", "1.0.0", map[string]string{constants.BadgeAnnotationKey: "OP"})
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	apps := &v1alpha1.HelmApplicationList{}
	_ = c.List(ctx, apps)
	if len(apps.Items) != 1 || apps.Items[0].Annotations[constants.BadgeAnnotationKey] != "OP" {
		t.Fatalf("apps %+v", apps.Items)
	}
}

// An app that is there gets the catalog's description of its chart and the translations of it, and so does its
// store copy, whatever version's description it had. One that someone wrote in the App Store
// stays, without translations, and its summaries are empty, which says so.
func TestImportGivesAnAppItsDescriptions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	writeChart(t, dir, "gitea", "1.1.0", nil)
	const english, korean = "Gitea is a Git server.", `{"ko":"Git 서버입니다."}`
	texts := descriptions.Texts{"gitea": {OfChart: "gitea for tests", Descriptions: map[string]string{"en": english, "ko": "Git 서버입니다."},
		Summaries: map[string]string{"en": "Keeps code.", "ko": "코드를 둡니다."}}}
	const short = `{"en":"Keeps code.","ko":"코드를 둡니다."}`
	labels := map[string]string{BuiltinKey: "true", constants.CatalogChartLabelKey: "gitea"}
	before := &v1alpha1.HelmApplicationVersion{
		ObjectMeta: metav1.ObjectMeta{Name: "appv-1", Labels: map[string]string{constants.ChartApplicationIdLabelKey: "app-1"}},
		Spec:       v1alpha1.HelmApplicationVersionSpec{Metadata: &v1alpha1.Metadata{Name: "gitea", Version: "1.0.0", Description: "gitea as it was"}},
	}
	for name, tc := range map[string]struct {
		has, translated      string
		wantText, wantOthers string
	}{
		"the chart's":                     {"gitea for tests", "", english, korean},
		"the catalog's":                   {english, korean, english, korean},
		"a version's before":              {"gitea as it was", "", english, korean},
		"none":                            {"", "", english, korean},
		"the catalog's, in one line":      {"Gitea is  a Git server.", "", english, korean},
		"a deleted version's, translated": {"gitea long ago", `{"ko":"옛 설명"}`, english, korean},
		"someone's":                       {"Ours, for the team.", "", "Ours, for the team.", ""},
	} {
		app := &v1alpha1.HelmApplication{
			ObjectMeta: metav1.ObjectMeta{Name: "app-1", Labels: labels, Annotations: map[string]string{constants.CreatorAnnotationKey: "admin"}},
			Spec:       v1alpha1.HelmApplicationSpec{Name: "gitea", Description: tc.has},
		}
		if tc.translated != "" {
			app.Annotations[constants.DescriptionsAnnotationKey] = tc.translated
		}
		copied := app.DeepCopy()
		copied.Name = "app-1-store"
		c := newClient(t, app, copied, before.DeepCopy())
		im := &Importer{Client: c, Store: &memStore{}, Config: testConfig, Descriptions: texts}
		// The second import finds the first one's work, and keeps it.
		for range 2 {
			if err := im.ImportDir(ctx, dir); err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"app-1", "app-1-store"} {
				got := &v1alpha1.HelmApplication{}
				if err := c.Get(ctx, client.ObjectKey{Name: id}, got); err != nil {
					t.Fatal(err)
				}
				summaries := short
				if tc.wantOthers == "" {
					summaries = "{}"
				}
				if has := got.Annotations[constants.SummariesAnnotationKey]; has != summaries {
					t.Errorf("%s, %s: the summaries %q, want %q", name, id, has, summaries)
				}
				if others := got.Annotations[constants.DescriptionsAnnotationKey]; got.Spec.Description != tc.wantText || others != tc.wantOthers {
					t.Errorf("%s, %s: %q and %q, want %q and %q", name, id, got.Spec.Description, others, tc.wantText, tc.wantOthers)
				}
			}
		}
	}

	// An app the import makes has them from the start.
	c := newClient(t)
	im := &Importer{Client: c, Store: &memStore{}, Config: testConfig, Descriptions: texts}
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	apps := &v1alpha1.HelmApplicationList{}
	_ = c.List(ctx, apps)
	if len(apps.Items) != 1 || apps.Items[0].Spec.Description != english || apps.Items[0].Annotations[constants.DescriptionsAnnotationKey] != korean ||
		apps.Items[0].Annotations[constants.SummariesAnnotationKey] != short {
		t.Fatalf("apps %+v", apps.Items)
	}
}

// An app a cluster takes one release of has the platform's label for it from the start. One that is
// there keeps what the App Store's managers chose.
func TestImportMarksAnAppAsOnePerCluster(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeChart(t, dir, "mysql-operator", "1.0.0", map[string]string{constants.SingleInstanceAnnotationKey: "true"})
	writeChart(t, dir, "valkey", "1.0.0", nil)
	c := newClient(t)
	im := &Importer{Client: c, Store: &memStore{}, Config: testConfig}
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	find := func(chart string) *v1alpha1.HelmApplication {
		apps := &v1alpha1.HelmApplicationList{}
		if err := c.List(ctx, apps, client.MatchingLabels{constants.CatalogChartLabelKey: chart}); err != nil {
			t.Fatal(err)
		}
		if len(apps.Items) != 1 {
			t.Fatalf("%d apps of %s", len(apps.Items), chart)
		}
		return &apps.Items[0]
	}
	if got := find("mysql-operator").Labels[constants.SingleInstanceLabelKey]; got != "true" {
		t.Errorf("mysql-operator: the label is %q", got)
	}
	if got, ok := find("valkey").Labels[constants.SingleInstanceLabelKey]; ok {
		t.Errorf("valkey: the label is %q", got)
	}
	app := find("mysql-operator")
	delete(app.Labels, constants.SingleInstanceLabelKey)
	if err := c.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if got, ok := find("mysql-operator").Labels[constants.SingleInstanceLabelKey]; ok {
		t.Errorf("the import put the label %q back", got)
	}
}

// The console tells a model from the other apps by the label, which says what kind of model it is.
func TestImportTellsAModelFromTheOtherApps(t *testing.T) {
	dir := t.TempDir()
	writeChart(t, dir, "qwen3.8-27b", "1.0.0", map[string]string{constants.ModelAnnotationKey: "chat"})
	writeChart(t, dir, "valkey", "1.0.0", nil)
	c := newClient(t)
	im := &Importer{Client: c, Store: &memStore{}, Config: testConfig}
	if err := im.ImportDir(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	for chart, want := range map[string]string{"qwen3.8-27b": "chat", "valkey": ""} {
		apps := &v1alpha1.HelmApplicationList{}
		if err := c.List(context.Background(), apps, client.MatchingLabels{constants.CatalogChartLabelKey: chart}); err != nil {
			t.Fatal(err)
		}
		if len(apps.Items) != 1 {
			t.Fatalf("%s: %d apps, want 1", chart, len(apps.Items))
		}
		if got := apps.Items[0].Labels[constants.ModelLabelKey]; got != want {
			t.Errorf("%s: the label is %q, want %q", chart, got, want)
		}
	}
}

// The App Store says on an app's card what the app requires, a GPU say: as its chart has it, on a new app, on one that
// is there, and on its store copy.
func TestImportSaysWhatAnAppRequires(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	needs := func(c client.Client, name string) string {
		app := &v1alpha1.HelmApplication{}
		if err := c.Get(ctx, client.ObjectKey{Name: name}, app); err != nil {
			t.Fatal(err)
		}
		return app.Annotations[requires.Annotation]
	}
	gpu := map[string]string{requires.Annotation: "gpu"}
	app := &v1alpha1.HelmApplication{
		ObjectMeta: metav1.ObjectMeta{Name: "app-1", Labels: map[string]string{BuiltinKey: "true", constants.CatalogChartLabelKey: "vllm"}},
		Spec:       v1alpha1.HelmApplicationSpec{Name: "vllm"},
	}
	copied := app.DeepCopy()
	copied.Name = "app-1-store"
	c := newClient(t, app, copied)
	im := &Importer{Client: c, Store: &memStore{}, Config: testConfig, Switches: requires.Parse("gpu")}
	writeChart(t, dir, "vllm", "1.0.0", gpu)
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"app-1", "app-1-store"} {
		if got := needs(c, name); got != "gpu" {
			t.Errorf("%s requires %q", name, got)
		}
	}
	// What the chart no longer requires goes.
	writeChart(t, dir, "vllm", "1.0.0", nil)
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if got := needs(c, "app-1-store"); got != "" {
		t.Errorf("it still requires %q", got)
	}
	im.Client = newClient(t)
	writeChart(t, dir, "vllm", "1.0.0", gpu)
	if err := im.ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	apps := &v1alpha1.HelmApplicationList{}
	if err := im.Client.List(ctx, apps); err != nil {
		t.Fatal(err)
	}
	if len(apps.Items) != 1 || apps.Items[0].Annotations[requires.Annotation] != "gpu" {
		t.Fatalf("apps %+v", apps.Items)
	}
}

// The model apps were in AI/ML before they had a category of their own. Those still there move, with
// their store copies, once: an administrator's choice stays, before and after.
func TestImportMovesAnAppToItsNewCategory(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	writeChart(t, dir, "m-1b", "1.0.0", map[string]string{constants.ModelAnnotationKey: "chat"})
	writeChart(t, dir, "slurm", "1.0.0", nil)
	config := &Config{CategoryIcon: map[string]string{"AI Models": "duotone"}, AppCategory: map[string]string{"m-1b": "AI Models", "slurm": "AI/ML"}}
	ctg := func(id, name string) *v1alpha1.HelmCategory {
		return &v1alpha1.HelmCategory{ObjectMeta: metav1.ObjectMeta{Name: id}, Spec: v1alpha1.HelmCategorySpec{Name: name}}
	}
	app := func(id, chart, category string, more map[string]string) *v1alpha1.HelmApplication {
		labels := map[string]string{BuiltinKey: "true", constants.CatalogChartLabelKey: chart, constants.CategoryIdLabelKey: category}
		maps.Copy(labels, more)
		return &v1alpha1.HelmApplication{ObjectMeta: metav1.ObjectMeta{Name: id, Labels: labels}, Spec: v1alpha1.HelmApplicationSpec{Name: chart}}
	}
	model := map[string]string{constants.ModelLabelKey: "chat"}
	for name, tc := range map[string]struct{ copyIn, want string }{
		"as the catalog left it":     {"ctg-ai", "AI Models"},
		"an administrator's":         {"ctg-ours", "Ours"},
		"uncategorized by a person":  {v1alpha1.UncategorizedId, "uncategorized"},
		"in the new one by a person": {"ctg-models", "AI Models"},
	} {
		c := newClient(t, ctg("ctg-ai", "AI/ML"), ctg("ctg-ours", "Ours"), ctg("ctg-models", "AI Models"), ctg(v1alpha1.UncategorizedId, "uncategorized"),
			app("app-1", "m-1b", "ctg-ai", model), app("app-1-store", "m-1b", tc.copyIn, model),
			app("app-2", "slurm", "ctg-ai", nil), app("app-2-store", "slurm", "ctg-ai", nil))
		im := &Importer{Client: c, Store: &memStore{}, Config: config}
		categoryOf := func(id string) string {
			t.Helper()
			got, in := &v1alpha1.HelmApplication{}, &v1alpha1.HelmCategory{}
			if err := c.Get(ctx, client.ObjectKey{Name: id}, got); err != nil {
				t.Fatal(err)
			}
			if err := c.Get(ctx, client.ObjectKey{Name: got.GetHelmCategoryId()}, in); err != nil {
				t.Fatal(err)
			}
			return in.Spec.Name
		}
		for range 2 {
			if err := im.ImportDir(ctx, dir); err != nil {
				t.Fatal(err)
			}
			for id, want := range map[string]string{"app-1": "AI Models", "app-1-store": tc.want, "app-2": "AI/ML", "app-2-store": "AI/ML"} {
				if got := categoryOf(id); got != want {
					t.Errorf("%s: %s is in %q, want %q", name, id, got, want)
				}
			}
		}
		// Someone moves it back: the next import leaves it there.
		back := &v1alpha1.HelmApplication{}
		if err := c.Get(ctx, client.ObjectKey{Name: "app-1-store"}, back); err != nil {
			t.Fatal(err)
		}
		back.Labels[constants.CategoryIdLabelKey] = "ctg-ai"
		if err := c.Update(ctx, back); err != nil {
			t.Fatal(err)
		}
		if err := im.ImportDir(ctx, dir); err != nil {
			t.Fatal(err)
		}
		if got := categoryOf("app-1-store"); got != "AI/ML" {
			t.Errorf("%s: moved back by a person, it is in %q", name, got)
		}
	}
}
