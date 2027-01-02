package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	k8stesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/petasus-ai/kaas-catalog/internal/apis/application/v1alpha1"
	"github.com/petasus-ai/kaas-catalog/internal/charts"
	"github.com/petasus-ai/kaas-catalog/internal/constants"
	"github.com/petasus-ai/kaas-catalog/internal/descriptions"
	"github.com/petasus-ai/kaas-catalog/internal/feed"
	"github.com/petasus-ai/kaas-catalog/internal/importer"
	"github.com/petasus-ai/kaas-catalog/internal/level"
	"github.com/petasus-ai/kaas-catalog/internal/lock"
	"github.com/petasus-ai/kaas-catalog/internal/publish"
	"github.com/petasus-ai/kaas-catalog/internal/record"
	"github.com/petasus-ai/kaas-catalog/internal/requires"
	"github.com/petasus-ai/kaas-catalog/internal/templates"
)

// world is a repository of the catalog, the server it publishes at, and a cluster that looks there.
type world struct {
	t      *testing.T
	root   string
	dir    string
	key    ed25519.PrivateKey
	keys   []ed25519.PublicKey
	server *httptest.Server
	now    time.Time

	mu sync.Mutex
	// asked are the paths that the cluster asked for since the last look began.
	asked []string
	// broken are paths whose files come with another content, and down stops the server's answers.
	broken map[string]bool
	down   bool
	// refused is a server that says 403 of every file, as S3 does of one that it does not have.
	refused bool

	apps    client.Client
	stacks  *dynamicfake.FakeDynamicClient
	store   *memStore
	updater *Updater
}

type memStore struct{ uploads int }

func (m *memStore) Upload(context.Context, string, string, []byte) error { m.uploads++; return nil }

func start(t *testing.T) *world {
	t.Helper()
	public, private, err := feed.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, root: t.TempDir(), now: time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC), broken: map[string]bool{}, store: &memStore{}}
	if w.keys, err = feed.ParseKeys(public); err != nil {
		t.Fatal(err)
	}
	if w.key, err = feed.ParsePrivateKey(private); err != nil {
		t.Fatal(err)
	}
	w.server = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.asked = append(w.asked, r.URL.Path)
		switch {
		case w.down:
			rw.WriteHeader(http.StatusBadGateway)
		case w.refused:
			rw.WriteHeader(http.StatusForbidden)
		case w.broken[r.URL.Path]:
			_, _ = rw.Write([]byte("another content"))
		default:
			http.FileServer(http.Dir(w.dir)).ServeHTTP(rw, r)
		}
	}))
	t.Cleanup(w.server.Close)

	w.chart("db", "1.0.0")
	w.chart("web", "1.0.0")
	w.chart("big", "1.0.0")
	w.template("shop", "1.0.0", "db", "1.0.0", "")
	w.file("catalog/levels.yaml", "charts: {db: minimal, web: minimal, big: full}\ntemplates: {shop: standard}\n")
	w.file("catalog/import-config.yaml", "appCategory: {db: Database}\n")
	w.file("catalog/descriptions/db.yaml", "en: The db.\nko: 데이터베이스\n")

	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{clientgoscheme.AddToScheme, v1alpha1.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	w.apps = fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&v1alpha1.HelmApplicationVersion{}, &v1alpha1.HelmApplication{}).
		WithObjects(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "petasus-system", Name: "kaas-catalog-update"}}).Build()
	w.stacks = dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{templates.StackTemplates: "StackTemplateList", templates.Gateways: "GatewayList", templates.CRDs: "CustomResourceDefinitionList"})
	c, err := feed.NewClient(w.server.URL, w.keys)
	if err != nil {
		t.Fatal(err)
	}
	c.Wait = time.Millisecond
	rec := &record.Store{Client: w.apps, Namespace: "petasus-system", Name: "kaas-catalog-update"}
	w.updater = &Updater{
		Feed: c, URL: w.server.URL, Level: level.Standard, Version: "v1", Record: rec,
		Importer: &importer.Importer{Client: w.apps, Store: w.store, Record: rec},
		Syncer:   &templates.Syncer{Apps: w.apps, Dynamic: w.stacks, Record: rec},
		Now:      func() time.Time { return w.now },
	}
	return w
}

func (w *world) file(name, text string) {
	w.t.Helper()
	file := filepath.Join(w.root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) chart(name, version string) {
	w.file("charts/"+name+"/Chart.yaml", "apiVersion: v2\nname: "+name+"\nversion: "+version+"\ndescription: The "+name+".\nicon: data:image/svg+xml;base64,PHN2Zy8+\n")
	w.file("charts/"+name+"/values.yaml", "version: "+version+"\n")
}

func (w *world) template(name, version, chart, chartVersion, needs string) {
	w.t.Helper()
	old, err := filepath.Glob(filepath.Join(w.root, "catalog", "templates", name+"-*"))
	if err != nil {
		w.t.Fatal(err)
	}
	for _, file := range old {
		if err := os.Remove(file); err != nil {
			w.t.Fatal(err)
		}
	}
	w.file("catalog/templates/"+name+"-"+version+".yaml", `apiVersion: stacks.petasus.io/v1alpha1
kind: StackTemplate
metadata:
  name: `+name+`-`+version+`
  annotations: {catalog.petasus.io/requires: "`+needs+`"}
spec:
  name: `+name+`
  version: `+version+`
  state: Released
  description: A `+name+`.
  tasks:
  - name: one
    helm: {app: `+chart+`, version: `+chartVersion+`}
`)
}

// publish puts the repository on the server, an hour after the last time.
func (w *world) publish() {
	w.t.Helper()
	w.now = w.now.Add(time.Hour)
	b := &publish.Builder{Root: w.root, Out: w.t.TempDir(), Address: w.server.URL, Commit: "0123456789abcdef", CommitTime: w.now, Now: w.now, Key: w.key}
	if w.dir != "" {
		c, err := feed.NewClient(w.server.URL, w.keys)
		if err != nil {
			w.t.Fatal(err)
		}
		b.Before = c
	}
	if _, err := b.Build(context.Background()); err != nil {
		w.t.Fatal(err)
	}
	w.dir = b.Out
}

// look looks for updates, as the CronJob's pod does.
func (w *world) look() error {
	w.t.Helper()
	w.mu.Lock()
	w.asked = nil
	w.mu.Unlock()
	w.now = w.now.Add(time.Minute)
	// A pod of its own each time.
	im, s, u := *w.updater.Importer, *w.updater.Syncer, *w.updater
	w.updater = &u
	w.updater.Importer = &importer.Importer{Client: im.Client, Store: im.Store, Record: im.Record, Switches: im.Switches}
	w.updater.Syncer = &s
	return w.updater.Run(context.Background())
}

func (w *world) mustLook() *record.Record {
	w.t.Helper()
	if err := w.look(); err != nil {
		w.t.Fatal(err)
	}
	r := w.record()
	if r.LastError != "" {
		w.t.Fatal(r.LastError)
	}
	return r
}

func (w *world) record() *record.Record {
	w.t.Helper()
	r, err := w.updater.Record.Load(context.Background())
	if err != nil {
		w.t.Fatal(err)
	}
	return r
}

// versions are those in the App Store, <chart>@<version>, with the state of one that is not offered.
func (w *world) versions() []string {
	w.t.Helper()
	list := &v1alpha1.HelmApplicationVersionList{}
	if err := w.apps.List(context.Background(), list); err != nil {
		w.t.Fatal(err)
	}
	var out []string
	for _, v := range list.Items {
		text := v.Spec.Metadata.Name + "@" + v.GetChartVersion()
		if v.State() != v1alpha1.StateActive {
			text += " " + v.State()
		}
		out = append(out, text)
	}
	slices.Sort(out)
	return out
}

func (w *world) made() []string {
	w.t.Helper()
	list, err := w.stacks.Resource(templates.StackTemplates).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		w.t.Fatal(err)
	}
	var out []string
	for _, t := range list.Items {
		text := t.GetName()
		if state, _, _ := unstructured.NestedString(t.Object, "spec", "state"); state != "Released" {
			text += " " + state
		}
		out = append(out, text)
	}
	slices.Sort(out)
	return out
}

func (w *world) expect(what string, got []string, want ...string) {
	w.t.Helper()
	if !slices.Equal(got, want) {
		w.t.Errorf("%s: %q, want %q", what, got, want)
	}
}

// copyIntoStore does what the App Store does with an active app.
func (w *world) copyIntoStore() {
	w.t.Helper()
	list := &v1alpha1.HelmApplicationList{}
	if err := w.apps.List(context.Background(), list); err != nil {
		w.t.Fatal(err)
	}
	for _, app := range list.Items {
		if strings.HasSuffix(app.Name, v1alpha1.HelmApplicationAppStoreSuffix) {
			continue
		}
		copied := &v1alpha1.HelmApplication{ObjectMeta: metav1.ObjectMeta{Name: app.Name + v1alpha1.HelmApplicationAppStoreSuffix, Labels: app.Labels, Annotations: app.Annotations}, Spec: app.Spec}
		if err := w.apps.Create(context.Background(), copied); err != nil && !apierrors.IsAlreadyExists(err) {
			w.t.Fatal(err)
		}
	}
}

// version is one of the App Store.
func (w *world) version(chart, version string) *v1alpha1.HelmApplicationVersion {
	w.t.Helper()
	list := &v1alpha1.HelmApplicationVersionList{}
	if err := w.apps.List(context.Background(), list); err != nil {
		w.t.Fatal(err)
	}
	for i := range list.Items {
		if v := &list.Items[i]; v.Spec.Metadata.Name == chart && v.GetChartVersion() == version {
			return v
		}
	}
	w.t.Fatalf("no %s %s", chart, version)
	return nil
}

// set gives a version a state, as an administrator does in the console.
func (w *world) set(chart, version, state string) {
	w.t.Helper()
	v := w.version(chart, version)
	v.Status.State = state
	v.Status.Audit = append(v.Status.Audit, v1alpha1.Audit{State: state, Operator: "admin"})
	if err := w.apps.Status().Update(context.Background(), v); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) app(chart string) *v1alpha1.HelmApplication {
	w.t.Helper()
	list := &v1alpha1.HelmApplicationList{}
	if err := w.apps.List(context.Background(), list, client.MatchingLabels{constants.CatalogChartLabelKey: chart}); err != nil || len(list.Items) == 0 {
		w.t.Fatalf("the app %s: %v, %v", chart, list.Items, err)
	}
	return &list.Items[0]
}

func TestWhatIsPublishedComes(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.publish()
	r := w.mustLook()
	w.expect("the first look", w.versions(), "db@1.0.0", "web@1.0.0")
	w.expect("without a store copy", w.made())
	if len(r.Waiting) != 1 || r.Waiting[0].Reason != record.WaitApp || !slices.Equal(r.Waiting[0].Needs, []string{"db 1.0.0"}) {
		t.Errorf("%+v", r.Waiting)
	}
	if r.Skipped["template/shop"] == "" || r.Applied == nil || r.LastSuccess == nil || r.Commit == "" || r.URL != w.server.URL || len(r.Added) != 2 {
		t.Errorf("%+v", r)
	}

	// The App Store copies the apps, and nothing new is published: the template comes, and no chart is looked at.
	w.copyIntoStore()
	r = w.mustLook()
	w.expect("the template", w.made(), "shop-1.0.0")
	if r.Skipped["template/shop"] != "" || r.Waiting == nil || len(r.Waiting) != 0 || r.Added[0].Kind != record.Template || r.Added[0].Name != "shop" {
		t.Errorf("%+v", r)
	}
	made, err := w.stacks.Resource(templates.StackTemplates).Get(context.Background(), "shop-1.0.0", metav1.GetOptions{})
	if err != nil || made.GetLabels()[templates.LabelCatalogVersion] != "0123456789ab" || made.GetLabels()[templates.LabelBuiltin] != "true" {
		t.Errorf("%v, %v", made.GetLabels(), err)
	}
	w.mustLook()
	w.expect("a look without news asks for", w.asked, "/"+feed.ListPath)

	// New versions, and the old ones stay.
	w.chart("db", "1.0.1")
	w.template("shop", "1.0.1", "db", "1.0.1", "")
	w.publish()
	r = w.mustLook()
	w.expect("the second list", w.versions(), "db@1.0.0", "db@1.0.1", "web@1.0.0")
	w.expect("its template", w.made(), "shop-1.0.0", "shop-1.0.1")
	if r.Charts["db"] != "1.0.1" || r.Templates["shop"] != "1.0.1" {
		t.Errorf("%+v", r)
	}
	if w.store.uploads != 3 {
		t.Errorf("%d uploads", w.store.uploads)
	}

	// A higher level gets the rest of the same list.
	w.updater.Level = level.Full
	w.mustLook()
	w.expect("the level full", w.versions(), "big@1.0.0", "db@1.0.0", "db@1.0.1", "web@1.0.0")
}

// Only the newest version comes to a cluster that was off for some lists.
func TestOnlyTheNewestComes(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.publish()
	for _, v := range []string{"1.0.9", "1.0.10"} {
		w.chart("web", v)
		w.publish()
	}
	w.mustLook()
	w.expect("the App Store", w.versions(), "db@1.0.0", "web@1.0.10")
}

func TestWhatAnAdministratorTookAwayStaysAway(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := start(t)
	w.publish()
	w.mustLook()
	w.copyIntoStore()
	w.mustLook()

	// The app db goes with its versions; all versions of web are suspended; the template goes.
	for _, obj := range []client.Object{w.version("db", "1.0.0"), w.app("db")} {
		if err := w.apps.Delete(ctx, obj); err != nil {
			t.Fatal(err)
		}
	}
	w.set("web", "1.0.0", v1alpha1.StateSuspended)
	if err := w.stacks.Resource(templates.StackTemplates).Delete(ctx, "shop-1.0.0", metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	// Also db's store copy, as the console does.
	if err := w.apps.DeleteAllOf(ctx, &v1alpha1.HelmApplication{}, client.MatchingLabels{constants.CatalogChartLabelKey: "db"}); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"", "1.0.1"} {
		if v != "" {
			w.chart("db", v)
			w.chart("web", v)
			w.template("shop", v, "db", v, "")
			w.publish()
		}
		r := w.mustLook()
		w.expect("the App Store", w.versions(), "web@1.0.0 suspended")
		w.expect("the templates", w.made())
		if v != "" && (r.Skipped["chart/db"] == "" || r.Skipped["chart/web"] == "" || r.Skipped["template/shop"] == "") {
			t.Errorf("the record does not say why: %v", r.Skipped)
		}
	}

	// Once one version of web is offered again, the next new one comes.
	w.set("web", "1.0.0", v1alpha1.StateActive)
	w.chart("web", "1.0.2")
	w.publish()
	w.mustLook()
	w.expect("web is offered again", w.versions(), "web@1.0.0", "web@1.0.2")
	// A version that is suspended alone stays so, and the next one comes.
	w.set("web", "1.0.2", v1alpha1.StateSuspended)
	w.chart("web", "1.0.3")
	w.publish()
	w.mustLook()
	w.expect("one version is suspended", w.versions(), "web@1.0.0", "web@1.0.2 suspended", "web@1.0.3")
}

// The image that an upgrade brings may be older than what the cluster has from the list.
func TestAnOlderImageTakesNothingBack(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := start(t)
	w.publish()
	image := t.TempDir()
	all, err := charts.LoadAll(filepath.Join(w.root, "charts"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range all {
		if _, err := charts.Package(c, image); err != nil {
			t.Fatal(err)
		}
	}
	old, err := templates.Load(filepath.Join(w.root, "catalog", "templates"))
	if err != nil {
		t.Fatal(err)
	}
	w.chart("db", "1.0.1")
	w.template("shop", "1.0.1", "db", "1.0.1", "")
	w.file("catalog/descriptions/web.yaml", "en: The web.\nko: 새 설명\n")
	w.publish()
	w.mustLook()
	w.copyIntoStore()
	w.mustLook()
	words := w.app("web").Annotations[constants.DescriptionsAnnotationKey]
	if !strings.Contains(words, "새 설명") {
		t.Fatalf("the words of the list: %q", words)
	}

	im := &importer.Importer{Client: w.apps, Store: w.store, Config: &importer.Config{}, Descriptions: descriptions.Texts{}, Record: w.updater.Record, FollowsUpdates: true,
		Filter: &level.Filter{Level: level.Standard, Levels: &level.Levels{Charts: map[string]level.Level{"db": "minimal", "web": "minimal", "big": "full"}}}}
	if err := im.ImportDir(ctx, image); err != nil {
		t.Fatal(err)
	}
	s := &templates.Syncer{Apps: w.apps, Dynamic: w.stacks, Record: w.updater.Record, FollowsUpdates: true}
	if res, err := s.Sync(ctx, old); err != nil || len(res.Made) != 0 {
		t.Errorf("%+v, %v", res, err)
	}
	w.expect("the App Store", w.versions(), "db@1.0.1", "web@1.0.0")
	w.expect("the templates", w.made(), "shop-1.0.1")
	if got := w.app("web").Annotations[constants.DescriptionsAnnotationKey]; got != words {
		t.Errorf("the image changed the words back to %q", got)
	}
	// Without the updates the image's words are the newest.
	im.FollowsUpdates = false
	if err := im.ImportDir(ctx, image); err != nil {
		t.Fatal(err)
	}
	if got := w.app("web").Annotations[constants.DescriptionsAnnotationKey]; got == words {
		t.Error("the words of the image did not come")
	}
}

func TestTheWordsOfAnAppFollowTheList(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.publish()
	w.mustLook()
	w.file("catalog/descriptions/web.yaml", "en: The web.\nko: 새 설명\n")
	w.publish()
	w.mustLook()
	app := w.app("web")
	if got := app.Annotations[constants.DescriptionsAnnotationKey]; !strings.Contains(got, "새 설명") {
		t.Errorf("%q", got)
	}
	// The index has the address of the icon, and a cluster may not reach it.
	if !strings.HasPrefix(app.Spec.Icon, "data:") {
		t.Errorf("the icon %q", app.Spec.Icon)
	}
}

func TestAnAddressThatCannotBeReachedIsNoFailure(t *testing.T) {
	t.Parallel()
	w := start(t)
	// Nothing is published there.
	w.dir = t.TempDir()
	if err := w.look(); err != nil {
		t.Errorf("without a list: %v", err)
	}
	if r := w.record(); r.LastError == "" || r.LastReason != record.ReasonNotPublished || r.LastCheck == nil || r.LastSuccess != nil {
		t.Errorf("%+v", r)
	}
	w.refused = true
	if err := w.look(); err != nil {
		t.Errorf("refused: %v", err)
	}
	if r := w.record(); !strings.Contains(r.LastError, "403") || r.LastReason != record.ReasonNotPublished {
		t.Errorf("%+v", r)
	}
	w.refused = false
	w.dir = ""
	w.publish()
	w.down = true
	if err := w.look(); err != nil {
		t.Errorf("the server is down: %v", err)
	}
	if r := w.record(); !strings.Contains(r.LastError, "502") || r.LastReason != record.ReasonUnreachable || r.Applied != nil {
		t.Errorf("%+v", r)
	}
	w.expect("the App Store", w.versions())
	w.down = false
	if r := w.mustLook(); r.LastReason != "" {
		t.Errorf("the reason stays: %q", r.LastReason)
	}
	w.expect("the App Store", w.versions(), "db@1.0.0", "web@1.0.0")
}

func TestACertificateThatIsNotTrustedIsSaid(t *testing.T) {
	t.Parallel()
	w := start(t)
	server := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	c, err := feed.NewClient(server.URL, w.keys)
	if err != nil {
		t.Fatal(err)
	}
	c.Wait = time.Millisecond
	w.updater.Feed = c
	if err := w.look(); err != nil {
		t.Error(err)
	}
	if r := w.record(); r.LastReason != record.ReasonCertificate {
		t.Errorf("%q: %s", r.LastReason, r.LastError)
	}
}

func TestAListThatIsNotRightChangesNothing(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.publish()
	first := w.dir
	// Another's key.
	public, _, err := feed.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	own := w.updater.Feed.Keys
	if w.updater.Feed.Keys, err = feed.ParseKeys(public); err != nil {
		t.Fatal(err)
	}
	if err := w.look(); err == nil || !strings.Contains(err.Error(), "not signed") {
		t.Errorf("another's signature: %v", err)
	}
	if r := w.record(); r.LastReason != record.ReasonSignature {
		t.Errorf("the reason %q", r.LastReason)
	}
	w.expect("the App Store", w.versions())
	w.updater.Feed.Keys = own

	w.chart("web", "1.0.1")
	w.publish()
	w.mustLook()
	// A list from before, which somebody in between may keep.
	w.dir = first
	if err := w.look(); err == nil || !strings.Contains(err.Error(), "older") {
		t.Errorf("an older list: %v", err)
	}
	if r := w.record(); r.LastReason != record.ReasonOlder {
		t.Errorf("the reason %q", r.LastReason)
	}
	w.expect("the App Store", w.versions(), "db@1.0.0", "web@1.0.1")
}

// A file that is not what the list says stops that chart alone, and the next look tries again.
func TestOneBrokenChartDoesNotStopTheOthers(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.publish()
	w.broken["/charts/db-1.0.0.tgz"] = true
	if err := w.look(); err == nil || !strings.Contains(err.Error(), "db-1.0.0.tgz") {
		t.Errorf("%v", err)
	}
	w.expect("the App Store", w.versions(), "web@1.0.0")
	if r := w.record(); r.Skipped["chart/db"] == "" || r.Applied != nil || r.LastError == "" || r.LastReason != record.ReasonFailed || len(r.Added) != 1 {
		t.Errorf("%+v", r)
	}
	delete(w.broken, "/charts/db-1.0.0.tgz")
	r := w.mustLook()
	w.expect("the App Store", w.versions(), "db@1.0.0", "web@1.0.0")
	if r.Skipped["chart/db"] != "" || r.Applied == nil {
		t.Errorf("%+v", r)
	}
}

func TestWithdrawnVersionsAreSuspendedOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := start(t)
	w.publish()
	w.mustLook()
	w.copyIntoStore()
	w.mustLook()
	w.file("catalog/withdrawn.yaml", "withdrawn:\n- {chart: db, version: 1.0.0, reason: It loses data.}\n- {template: shop, version: 1.0.0, reason: It installs db 1.0.0.}\n")
	w.publish()
	r := w.mustLook()
	w.expect("the App Store", w.versions(), "db@1.0.0 suspended", "web@1.0.0")
	w.expect("the templates", w.made(), "shop-1.0.0 Suspended")
	if len(r.Withdrawn) != 2 {
		t.Errorf("%v", r.Withdrawn)
	}
	audit := w.version("db", "1.0.0").Status.Audit
	if last := audit[len(audit)-1]; !strings.Contains(last.Message, "It loses data.") {
		t.Errorf("%+v", last)
	}

	// An administrator releases them again, and they stay, also with the next list.
	w.set("db", "1.0.0", v1alpha1.StateActive)
	if _, err := w.stacks.Resource(templates.StackTemplates).Patch(ctx, "shop-1.0.0", types.MergePatchType, []byte(`{"spec":{"state":"Released"}}`), metav1.PatchOptions{}); err != nil {
		t.Fatal(err)
	}
	w.chart("web", "1.0.1")
	w.publish()
	w.mustLook()
	w.expect("the App Store", w.versions(), "db@1.0.0", "web@1.0.0", "web@1.0.1")
	w.expect("the templates", w.made(), "shop-1.0.0")
}

// The right version comes after the catalog took the only one back: it is not an administrator who wants the app gone.
func TestTheNextVersionComesAfterAWithdrawnOne(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.publish()
	w.mustLook()
	w.copyIntoStore()
	w.mustLook()
	w.file("catalog/withdrawn.yaml", "withdrawn:\n- {chart: db, version: 1.0.0, reason: bad}\n- {template: shop, version: 1.0.0, reason: bad}\n")
	w.publish()
	w.mustLook()
	w.chart("db", "1.0.1")
	w.template("shop", "1.0.1", "db", "1.0.1", "")
	w.publish()
	w.mustLook()
	w.expect("the App Store", w.versions(), "db@1.0.0 suspended", "db@1.0.1", "web@1.0.0")
	w.expect("the templates", w.made(), "shop-1.0.0 Suspended", "shop-1.0.1")

	// A cluster that comes later never gets the withdrawn ones.
	late := start(t)
	late.dir, late.keys, late.updater.Feed.Keys, late.now = w.dir, w.keys, w.keys, w.now
	late.mustLook()
	late.expect("a later cluster", late.versions(), "db@1.0.1", "web@1.0.0")
}

// What a template needs beyond this program or this console is said, and is no failure.
func TestATemplateThatTheClusterCannotTake(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.publish()
	w.mustLook()
	w.copyIntoStore()
	w.stacks.PrependReactor("create", "stacktemplates", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if opts := action.(k8stesting.CreateActionImpl).CreateOptions; opts.FieldValidation != metav1.FieldValidationStrict {
			t.Errorf("the field validation %q", opts.FieldValidation)
		}
		return true, nil, apierrors.NewBadRequest(`strict decoding error: unknown field "spec.later"`)
	})
	r := w.mustLook()
	w.expect("the templates", w.made())
	if !strings.Contains(r.Skipped["template/shop"], "spec.later") {
		t.Errorf("%v", r.Skipped)
	}
	if len(r.Waiting) != 1 || r.Waiting[0].Reason != record.WaitConsole {
		t.Errorf("%+v", r.Waiting)
	}
}

func TestTheGPUSwitchAndTheRequirements(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.template("gpu", "1.0.0", "db", "1.0.0", "gpu")
	w.template("routed", "1.0.0", "db", "1.0.0", "shared-gateway")
	w.template("stream", "1.0.0", "db", "1.0.0", "crd:kafkas.kafka.strimzi.io,crd:flinkdeployments.flink.apache.org,crd:new.example.io")
	w.template("big-shop", "1.0.0", "big", "1.0.0", "")
	w.file("catalog/levels.yaml", "charts: {db: minimal, web: minimal, big: full}\ntemplates: {shop: standard, gpu: standard, routed: standard, stream: standard, big-shop: full}\n")
	w.publish()
	w.mustLook()
	w.copyIntoStore()
	r := w.mustLook()
	w.expect("the switch is off", w.made(), "shop-1.0.0")
	if _, ok := r.Skipped["template/gpu"]; ok || !strings.Contains(r.Skipped["template/routed"], "Gateway") {
		t.Errorf("%v", r.Skipped)
	}
	// Neither what the switch nor what the level leaves out waits.
	want := []record.Waiting{
		{Name: "routed", Version: "1.0.0", Title: "routed", Reason: record.WaitGateway},
		{Name: "stream", Version: "1.0.0", Title: "stream", Reason: record.WaitOperator, Needs: []string{"Flink", "Strimzi Kafka", "new.example.io"}},
	}
	if !reflect.DeepEqual(r.Waiting, want) {
		t.Errorf("%+v, want %+v", r.Waiting, want)
	}
	w.updater.Importer.Switches = requires.Set{requires.GPU: true}
	w.mustLook()
	w.expect("the switch is on", w.made(), "gpu-1.0.0", "shop-1.0.0")
}

func TestAnImportAtWorkIsNoFailure(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.publish()
	w.updater.Hold = func(context.Context, func(context.Context) error) error {
		if w.record().Looking == nil {
			t.Error("the record does not say that it looks")
		}
		return lock.ErrBusy
	}
	if err := w.look(); err != nil {
		t.Error(err)
	}
	if r := w.record(); r.LastError == "" || r.LastReason != record.ReasonBusy || r.Applied != nil || r.Looking != nil {
		t.Errorf("%+v", r)
	}
	w.updater.Hold = nil
	w.updater.Ready = func(context.Context) error { return errors.New("no bucket") }
	if err := w.look(); err == nil {
		t.Error("an App Store that is not ready is a failure")
	}
	w.updater.Ready = nil
	w.mustLook()
}

func TestAConsoleWithoutStacks(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.publish()
	w.stacks.PrependReactor("list", "stacktemplates", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(schema.GroupResource{Resource: "stacktemplates"}, "")
	})
	w.mustLook()
	w.expect("the App Store", w.versions(), "db@1.0.0", "web@1.0.0")
	if slices.ContainsFunc(w.asked, func(p string) bool { return path.Base(path.Dir(p)) == "templates" }) {
		t.Errorf("it read templates: %v", w.asked)
	}
}

func TestUnpackTakesOnlyFilesInside(t *testing.T) {
	t.Parallel()
	for name, head := range map[string]tar.Header{
		"outside": {Name: "../levels.yaml", Typeflag: tar.TypeReg},
		"at root": {Name: "/etc/levels.yaml", Typeflag: tar.TypeReg},
		"a link":  {Name: "levels.yaml", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"},
	} {
		var out bytes.Buffer
		zipper := gzip.NewWriter(&out)
		tape := tar.NewWriter(zipper)
		if err := tape.WriteHeader(&head); err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(tape.Close(), zipper.Close()); err != nil {
			t.Fatal(err)
		}
		if err := unpack(out.Bytes(), t.TempDir()); err == nil {
			t.Errorf("%s: it was unpacked", name)
		}
	}
}

func TestSettings(t *testing.T) {
	t.Parallel()
	at := types.NamespacedName{Namespace: "ns", Name: "settings"}
	for name, tc := range map[string]struct {
		data map[string]string
		want Settings
	}{
		"none":         {nil, Settings{Enabled: true}},
		"an address":   {map[string]string{"url": " https://mirror.example/catalog\n"}, Settings{Enabled: true, URL: "https://mirror.example/catalog"}},
		"off":          {map[string]string{"enabled": "false"}, Settings{}},
		"on":           {map[string]string{"enabled": "true"}, Settings{Enabled: true}},
		"neither":      {map[string]string{"enabled": "nope"}, Settings{}},
		"another item": {map[string]string{"later": "x"}, Settings{Enabled: true}},
	} {
		b := fake.NewClientBuilder()
		if tc.data != nil {
			b = b.WithObjects(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: at.Namespace, Name: at.Name}, Data: tc.data})
		}
		if got, err := ReadSettings(context.Background(), b.Build(), at); err != nil || got != tc.want {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}
