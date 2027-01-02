package publish

import (
	"context"
	"crypto/ed25519"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/petasus-ai/kaas-catalog/internal/feed"
)

// live is a repository, and a server with what was published of it.
type live struct {
	t      *testing.T
	root   string
	key    ed25519.PrivateKey
	keys   []ed25519.PublicKey
	server *httptest.Server
	// dir is what the server gives out.
	dir string
	now time.Time
}

func start(t *testing.T) *live {
	t.Helper()
	public, private, err := feed.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	l := &live{t: t, root: t.TempDir(), now: time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)}
	if l.keys, err = feed.ParseKeys(public); err != nil {
		t.Fatal(err)
	}
	if l.key, err = feed.ParsePrivateKey(private); err != nil {
		t.Fatal(err)
	}
	l.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.FileServer(http.Dir(l.dir)).ServeHTTP(w, r)
	}))
	t.Cleanup(l.server.Close)

	l.chart("db", "1.0.0", "a")
	l.chart("web", "1.0.0", "a")
	l.template("1.0.0", "A shop.", "db", "1.0.0")
	l.file("catalog/levels.yaml", "charts: {db: minimal, web: minimal}\ntemplates: {shop: standard}\n")
	l.file("catalog/import-config.yaml", "appCategory: {db: Database}\n")
	l.file("catalog/descriptions/db.yaml", "ko: 데이터베이스\n")
	return l
}

func (l *live) file(name, text string) {
	l.t.Helper()
	file := filepath.Join(l.root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		l.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		l.t.Fatal(err)
	}
}

func (l *live) chart(name, version, text string) {
	l.file("charts/"+name+"/Chart.yaml", "apiVersion: v2\nname: "+name+"\nversion: "+version+"\nicon: data:image/svg+xml;base64,PHN2Zy8+\n")
	l.file("charts/"+name+"/values.yaml", "text: "+text+"\n")
}

func (l *live) template(version, description, chart, chartVersion string) {
	if err := os.RemoveAll(filepath.Join(l.root, "catalog", "templates")); err != nil {
		l.t.Fatal(err)
	}
	l.file("catalog/templates/shop-"+version+".yaml", `apiVersion: stacks.petasus.io/v1alpha1
kind: StackTemplate
metadata:
  name: shop-`+version+`
  annotations: {catalog.petasus.io/requires: "shared-gateway,gpu"}
spec:
  name: shop
  version: `+version+`
  description: `+description+`
  tasks:
  - name: one
    helm: {app: `+chart+`, version: `+chartVersion+`}
  - name: two
    helm: {app: `+chart+`, version: `+chartVersion+`}
`)
}

func (l *live) client() *feed.Client {
	l.t.Helper()
	c, err := feed.NewClient(l.server.URL, l.keys)
	if err != nil {
		l.t.Fatal(err)
	}
	c.Wait = time.Millisecond
	return c
}

// build builds the next site, an hour after the one before.
func (l *live) build() (*Builder, *Report, error) {
	l.t.Helper()
	l.now = l.now.Add(time.Hour)
	b := &Builder{Root: l.root, Out: l.t.TempDir(), Address: l.server.URL, Commit: "abc", CommitTime: l.now.Add(-time.Minute), Now: l.now, Key: l.key}
	if l.dir != "" {
		b.Before = l.client()
	}
	r, err := b.Build(context.Background())
	return b, r, err
}

// publish builds the next site, and puts it in the place of the one before.
func (l *live) publish() *Report {
	l.t.Helper()
	b, r, err := l.build()
	if err != nil {
		l.t.Fatal(err)
	}
	l.dir = b.Out
	if _, err := Verify(context.Background(), l.client()); err != nil {
		l.t.Fatal(err)
	}
	return r
}

func (l *live) site() *site {
	l.t.Helper()
	s, err := read(context.Background(), l.client())
	if err != nil {
		l.t.Fatal(err)
	}
	return s
}

func TestTheFirstSiteHasTheWholeCatalog(t *testing.T) {
	t.Parallel()
	l := start(t)
	r := l.publish()
	if !r.Changed || !reflect.DeepEqual(r.Charts, []string{"db-1.0.0", "web-1.0.0"}) || !reflect.DeepEqual(r.Templates, []string{"shop-1.0.0"}) {
		t.Errorf("made %+v", r)
	}
	s := l.site()
	shop := s.list.Templates[0]
	shop.File = feed.File{}
	if want := (feed.Template{Name: "shop", Version: "1.0.0", Level: "standard", Requires: []string{"gpu", "shared-gateway"},
		Apps: []feed.App{{Chart: "db", Version: "1.0.0"}}}); !reflect.DeepEqual(shop, want) {
		t.Errorf("the template is %+v", shop)
	}
	// Relative, as the address may change, but for the icon.
	db := s.index.Get("db", "1.0.0")
	if db.URLs[0] != "db-1.0.0.tgz" || !strings.HasPrefix(db.Icon, l.server.URL+"/charts/icons/") || !strings.HasSuffix(db.Icon, ".svg") {
		t.Errorf("db is at %s, its icon at %s", db.URLs[0], db.Icon)
	}
}

func TestASiteWithoutAChangeIsTheSame(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.publish()
	before := l.site()
	if r := l.publish(); r.Changed || len(r.Charts) > 0 || len(r.Templates) > 0 {
		t.Errorf("made %+v", r)
	}
	if after := l.site(); after.list.Index != before.list.Index || after.list.Meta != before.list.Meta {
		t.Errorf("the index or the meta package is another one: %+v, %+v", before.list, after.list)
	}
}

func TestOldVersionsStay(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.publish()
	first := l.site()
	l.chart("db", "1.0.1", "b")
	l.template("1.0.1", "A shop.", "db", "1.0.1")
	// A chart that the catalog drops stays in the repository, for those who have it.
	if err := os.RemoveAll(filepath.Join(l.root, "charts", "web")); err != nil {
		t.Fatal(err)
	}
	if r := l.publish(); !r.Changed || !reflect.DeepEqual(r.Charts, []string{"db-1.0.1"}) || r.Versions != 3 {
		t.Errorf("made %+v", r)
	}
	s := l.site()
	for _, v := range []*feed.ChartVersion{first.index.Get("db", "1.0.0"), first.index.Get("web", "1.0.0")} {
		if got := s.index.Get(v.Name, v.Version); !reflect.DeepEqual(got, v) {
			t.Errorf("%s is %+v, not %+v", v.Name, got, v)
		}
	}
	if s.index.Entries["db"][0].Version != "1.0.1" {
		t.Error("the newest version of db is not the first")
	}

	// A cluster may still have the list before, and not the one before that.
	old := filepath.Join(l.dir, "v1", first.list.Templates[0].Path)
	if _, err := os.Stat(old); err != nil {
		t.Errorf("the template of the list before: %v", err)
	}
	l.publish()
	if _, err := os.Stat(filepath.Join(l.dir, "v1", first.list.Templates[0].Path)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the template of two lists before: %v", err)
	}
}

func TestAPublishedVersionNeverChanges(t *testing.T) {
	t.Parallel()
	for name, try := range map[string]struct {
		change func(l *live)
		want   string
	}{
		"a chart":    {func(l *live) { l.chart("db", "1.0.0", "b") }, "db-1.0.0"},
		"a template": {func(l *live) { l.template("1.0.0", "A shop.", "web", "1.0.0") }, "shop-1.0.0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := start(t)
			l.publish()
			if err := Unchanged(context.Background(), l.root, l.client()); err != nil {
				t.Errorf("without a change: %v", err)
			}
			try.change(l)
			_, _, built := l.build()
			for what, err := range map[string]error{"a build": built, "the check": Unchanged(context.Background(), l.root, l.client())} {
				var changed *ChangedError
				if !errors.As(err, &changed) || len(changed.What) != 1 || !strings.Contains(changed.What[0], try.want) {
					t.Errorf("%s: %v", what, err)
				}
			}
		})
	}
}

func TestTheWordsOfATemplateMayChange(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.publish()
	l.template("1.0.0", "A shop for everybody.", "db", "1.0.0")
	if err := Unchanged(context.Background(), l.root, l.client()); err != nil {
		t.Error(err)
	}
	if r := l.publish(); !r.Changed || len(r.Templates) > 0 {
		t.Errorf("made %+v", r)
	}
}

func TestTheIconsFollowTheAddress(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.publish()
	was := l.site().index.Get("db", "1.0.0").Icon
	l.now = l.now.Add(time.Hour)
	b := &Builder{Root: l.root, Out: t.TempDir(), Address: "https://apps.example/", CommitTime: l.now, Now: l.now, Key: l.key, Before: l.client()}
	if r, err := b.Build(context.Background()); err != nil || !r.Changed {
		t.Fatalf("%+v, %v", r, err)
	}
	l.dir = b.Out
	if got, want := l.site().index.Get("db", "1.0.0").Icon, strings.Replace(was, l.server.URL, "https://apps.example", 1); got != want {
		t.Errorf("the icon is at %s, want %s", got, want)
	}
}

// A build that cannot read all that is there has to stop, as its site takes the place of the whole.
func TestABuildStopsWhereItCannotReadTheSite(t *testing.T) {
	t.Parallel()
	for name, harm := range map[string]func(dir string) error{
		"a chart is gone":    func(dir string) error { return os.Remove(filepath.Join(dir, "charts", "db-1.0.0.tgz")) },
		"a chart is another": func(dir string) error { return os.WriteFile(filepath.Join(dir, "charts", "db-1.0.0.tgz"), nil, 0o644) },
		"the icons are gone": func(dir string) error { return os.RemoveAll(filepath.Join(dir, "charts", "icons")) },
		"the list is gone":   func(dir string) error { return os.Remove(filepath.Join(dir, "v1", "apps.json")) },
		"the list is another": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "v1", "apps.json"), []byte("{}"), 0o644)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := start(t)
			l.publish()
			if err := harm(l.dir); err != nil {
				t.Fatal(err)
			}
			if _, _, err := l.build(); err == nil {
				t.Error("it goes on")
			}
			if _, err := Verify(context.Background(), l.client()); err == nil {
				t.Error("the site passes for whole")
			}
		})
	}
}

func TestAListIsNewerThanTheOneBefore(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.publish()
	l.now = l.now.Add(-2 * time.Hour)
	if _, _, err := l.build(); err == nil || !strings.Contains(err.Error(), "not before now") {
		t.Errorf("got %v", err)
	}
}

// What the catalog takes back goes into the list, and what cannot be right stops the build.
func TestWithdrawnVersions(t *testing.T) {
	t.Parallel()
	l := start(t)
	l.publish()
	for name, tc := range map[string]struct{ file, want string }{
		"never published":       {"- {chart: db, version: 9.0.0, reason: bad}", "db 9.0.0 was never published"},
		"no such template":      {"- {template: shopp, version: 1.0.0, reason: bad}", "no stack template shopp"},
		"without a reason":      {"- {chart: web, version: 1.0.0}", "a reason"},
		"a chart and template":  {"- {chart: web, template: shop, version: 1.0.0, reason: bad}", "a chart or a template"},
		"another key":           {"- {chart: web, version: 1.0.0, reason: bad, until: never}", "until"},
		"a template is left in": {"- {chart: db, version: 1.0.0, reason: bad}", "shop 1.0.0 installs db 1.0.0"},
	} {
		l.file("catalog/withdrawn.yaml", "withdrawn:\n"+tc.file+"\n")
		if _, _, err := l.build(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}

	l.file("catalog/withdrawn.yaml", "withdrawn:\n- {chart: db, version: 1.0.0, reason: bad}\n- {template: shop, version: 1.0.0, reason: installs it}\n")
	if r := l.publish(); !r.Changed {
		t.Error("a cluster would not hear of it")
	}
	if list := l.site().list; len(list.Withdrawn) != 2 || !list.IsWithdrawn("db", "1.0.0") || list.IsWithdrawn("db", "1.0.1") || list.IsWithdrawn("", "1.0.0") {
		t.Errorf("%+v", list.Withdrawn)
	}
	// A newer chart and template, and the old versions stay withdrawn.
	l.chart("db", "1.0.1", "b")
	l.template("1.0.1", "A shop.", "db", "1.0.1")
	l.publish()
	if list := l.site().list; len(list.Withdrawn) != 2 {
		t.Errorf("%+v", list.Withdrawn)
	}
	if err := Unchanged(context.Background(), l.root, l.client()); err != nil {
		t.Error(err)
	}
	l.file("catalog/withdrawn.yaml", "withdrawn:\n- {chart: db, version: 9.0.0, reason: bad}\n")
	if err := Unchanged(context.Background(), l.root, l.client()); err == nil {
		t.Error("make check-published takes a version that was never published")
	}
}
