// Package publish makes what the catalog publishes of itself (internal/feed): a directory that a web server can give out as
// it is, which the workflow Publish puts on GitHub Pages.
//
//	charts/index.yaml                the Helm repository, with every version that was ever published
//	charts/<chart>-<version>.tgz
//	charts/icons/<digest>.<type>     the charts' icons
//	v1/apps.json                     the signed list (feed.List)
//	v1/index-<digest>.yaml           the index.yaml of the list
//	v1/meta-<digest>.tgz             the levels, the import's settings and the descriptions
//	v1/templates/<name>-<version>-<digest>.yaml
//
// Pages replaces the whole site each time, so each build begins with the charts of the site that is there. A cache may give
// out an old list for some minutes, so the files of the list before stay for one more build.
package publish

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"
	"helm.sh/helm/v3/pkg/chart"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/petasus-ai/kaas-catalog/internal/charts"
	"github.com/petasus-ai/kaas-catalog/internal/feed"
	"github.com/petasus-ai/kaas-catalog/internal/level"
	"github.com/petasus-ai/kaas-catalog/internal/templates"
)

// MaxSite is the most that GitHub Pages publishes.
const MaxSite = 1 << 30

// MaxIndex is how large the index may get, packed: a console that has the repository registered keeps it so, in base64, in
// one object, and etcd takes 1.5 MB.
const MaxIndex = 1 << 20

// atOnce is how many files are read at a time.
const atOnce = 8

const (
	indexFile = "index.yaml"
	iconsDir  = "icons"
)

// Builder builds the site.
type Builder struct {
	// Root is the top of the repository.
	Root string
	// Out is the directory to fill.
	Out string
	// Address is where the site will be. Only the icons in the index need it, as Helm wants whole addresses there.
	Address string
	// Commit is the commit of Root, and CommitTime its time, which the new packages have.
	Commit     string
	CommitTime time.Time
	// Now is the time of the list.
	Now time.Time
	// Key signs the list.
	Key ed25519.PrivateKey
	// Before reads the site that is there; nil for the first one.
	Before *feed.Client
}

// Report is what a build made.
type Report struct {
	// Changed is false when a cluster would find nothing new in the site.
	Changed bool
	// Charts are the new versions, <name>-<version>, and Templates those of the stack templates.
	Charts, Templates []string
	// Versions counts the versions of the Helm repository.
	Versions int
	// Size is that of all files, and IndexSize that of the index, packed.
	Size, IndexSize int64
}

// site is a site that is there.
type site struct {
	list  *feed.List
	index *feed.Index
}

func read(ctx context.Context, c *feed.Client) (*site, error) {
	list, err := c.List(ctx)
	if err != nil {
		return nil, err
	}
	index, err := c.Index(ctx, list)
	if err != nil {
		return nil, err
	}
	return &site{list: list, index: index}, nil
}

// Build fills Out. It fails when a version that is published has another content now.
func (b *Builder) Build(ctx context.Context) (*Report, error) {
	all, err := loadCharts(b.Root)
	if err != nil {
		return nil, err
	}
	before := &site{list: &feed.List{}, index: feed.NewIndex()}
	if b.Before != nil {
		if before, err = read(ctx, b.Before); err != nil {
			return nil, fmt.Errorf("the site that is there: %w", err)
		}
		if !b.Now.After(before.list.GeneratedAt) {
			return nil, fmt.Errorf("the list that is there is of %s, which is not before now", before.list.GeneratedAt)
		}
		changed, err := changedTemplates(ctx, b.Root, b.Before, before.list)
		if err != nil {
			return nil, err
		}
		if len(changed) > 0 {
			return nil, &ChangedError{What: changed}
		}
		// A version is withdrawn after it was published, so it is in the site that is there.
		gone, err := readWithdrawn(b.Root)
		if err != nil {
			return nil, err
		}
		if err := unpublished(gone, before.index, before.list.Templates); err != nil {
			return nil, err
		}
		if err := b.carryCharts(ctx, before.index); err != nil {
			return nil, err
		}
	}

	report := &Report{}
	index, err := b.charts(all, before.index, report)
	if err != nil {
		return nil, err
	}
	list := &feed.List{SchemaVersion: feed.SchemaVersion, GeneratedAt: b.Now.UTC().Truncate(time.Second), Commit: b.Commit}
	if list.Index, err = b.put("index", ".yaml", index); err != nil {
		return nil, err
	}
	meta, err := packMeta(b.Root)
	if err != nil {
		return nil, err
	}
	if list.Meta, err = b.put("meta", ".tgz", meta); err != nil {
		return nil, err
	}
	if list.Templates, err = b.templates(before.list, report); err != nil {
		return nil, err
	}
	if list.Withdrawn, err = withdrawn(b.Root, list.Templates); err != nil {
		return nil, err
	}
	if b.Before != nil {
		if err := b.carryList(ctx, before.list); err != nil {
			return nil, err
		}
	}
	signed, err := list.Sign(b.Key)
	if err != nil {
		return nil, err
	}
	if err := b.write(feed.ListPath, signed); err != nil {
		return nil, err
	}

	report.Changed = list.Index != before.list.Index || list.Meta != before.list.Meta || !reflect.DeepEqual(list.Templates, before.list.Templates) ||
		!slices.Equal(list.Withdrawn, before.list.Withdrawn)
	if report.IndexSize, err = packedSize(index); err != nil {
		return nil, err
	}
	if report.Size, err = sizeOf(b.Out); err != nil {
		return nil, err
	}
	if report.Size > MaxSite {
		return nil, fmt.Errorf("the site has %d bytes, and GitHub Pages takes %d", report.Size, MaxSite)
	}
	return report, nil
}

// loadCharts loads the charts, and refuses one that the catalog may not give out.
func loadCharts(root string) ([]*chart.Chart, error) {
	byName, err := charts.LoadAll(filepath.Join(root, "charts"))
	if err != nil {
		return nil, err
	}
	out := make([]*chart.Chart, 0, len(byName))
	for name, c := range byName {
		if found := charts.Bitnami(c); len(found) > 0 {
			return nil, fmt.Errorf("%s holds Bitnami's: %v", name, found)
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	return out, nil
}

// carryCharts puts the charts of the index into the new site, with their icons.
func (b *Builder) carryCharts(ctx context.Context, index *feed.Index) error {
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(atOnce)
	icons := map[string]bool{}
	for _, versions := range index.Entries {
		for _, v := range versions {
			if name, ok := iconName(v.Icon); ok {
				icons[name] = true
			}
			group.Go(func() error {
				name := packageName(v.Name, v.Version)
				if v.URLs[0] != name {
					return fmt.Errorf("the index has %s at %s, not at %s", v.Name, v.URLs[0], name)
				}
				data, err := b.Before.Chart(ctx, v)
				if err != nil {
					return err
				}
				return b.write(path.Join(feed.ChartsPath, name), data)
			})
		}
	}
	for name := range icons {
		group.Go(func() error {
			at, err := b.Before.InCharts(path.Join(iconsDir, name))
			if err != nil {
				return err
			}
			data, err := b.Before.Get(ctx, at)
			if err != nil {
				return err
			}
			if !strings.HasPrefix(name, short(feed.Digest(data))+".") {
				return fmt.Errorf("the icon %s is not the one of its name", at)
			}
			return b.write(path.Join(feed.ChartsPath, iconsDir, name), data)
		})
	}
	return group.Wait()
}

// charts puts the new versions of the charts beside those of the index before, and returns the new index.
func (b *Builder) charts(all []*chart.Chart, before *feed.Index, report *Report) ([]byte, error) {
	index := feed.NewIndex()
	index.Generated = before.Generated
	for name, versions := range before.Entries {
		for _, v := range versions {
			if icon, ok := iconName(v.Icon); ok {
				v.Icon = b.iconAddress(icon)
			}
			index.Entries[name] = append(index.Entries[name], v)
		}
	}
	var changed []string
	for _, c := range all {
		name := packageName(c.Name(), c.Metadata.Version)
		data, err := charts.Pack(c, b.CommitTime)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		at := path.Join(feed.ChartsPath, name)
		if published, err := os.ReadFile(filepath.Join(b.Out, filepath.FromSlash(at))); err == nil {
			files, err := charts.Differ(published, data)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if len(files) > 0 {
				changed = append(changed, fmt.Sprintf("%s (%s)", name, strings.Join(files, ", ")))
			}
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err := b.write(at, data); err != nil {
			return nil, err
		}
		md := *c.Metadata
		if md.Icon, err = b.icon(md.Icon); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		index.Entries[c.Name()] = append(index.Entries[c.Name()],
			&feed.ChartVersion{Metadata: &md, URLs: []string{name}, Created: b.CommitTime.UTC(), Digest: feed.Digest(data)})
		index.Generated = b.CommitTime.UTC()
		report.Charts = append(report.Charts, strings.TrimSuffix(name, ".tgz"))
	}
	if len(changed) > 0 {
		return nil, &ChangedError{What: changed}
	}
	for _, versions := range index.Entries {
		report.Versions += len(versions)
	}
	data, err := index.Write()
	if err != nil {
		return nil, err
	}
	return data, b.write(path.Join(feed.ChartsPath, indexFile), data)
}

// ChangedError says which published versions have another content now.
type ChangedError struct{ What []string }

func (e *ChangedError) Error() string {
	return "these versions are published, and a published version never changes: raise the version of each (make bump for the templates that install it)\n  " +
		strings.Join(e.What, "\n  ")
}

// templates puts the stack templates into the site.
func (b *Builder) templates(before *feed.List, report *Report) ([]feed.Template, error) {
	all, err := templates.Load(filepath.Join(b.Root, "catalog", "templates"))
	if err != nil {
		return nil, err
	}
	levels, err := level.Load(filepath.Join(b.Root, "catalog", "levels.yaml"))
	if err != nil {
		return nil, err
	}
	published := map[string]bool{}
	for _, t := range before.Templates {
		published[t.Name+"-"+t.Version] = true
	}
	var out []feed.Template
	for _, t := range all {
		data, err := os.ReadFile(t.File)
		if err != nil {
			return nil, err
		}
		l, ok := levels.Templates[t.SpecName()]
		if !ok {
			return nil, fmt.Errorf("the stack template %s has no level in levels.yaml", t.SpecName())
		}
		version, _, _ := unstructured.NestedString(t.Object.Object, "spec", "version")
		item := feed.Template{Name: t.SpecName(), Version: version, Level: string(l), Requires: []string{}, Apps: []feed.App{}}
		for r := range t.Requires {
			item.Requires = append(item.Requires, r)
		}
		sort.Strings(item.Requires)
		for _, a := range t.Apps {
			if app := (feed.App{Chart: a.App, Version: a.Version}); !slices.Contains(item.Apps, app) {
				item.Apps = append(item.Apps, app)
			}
		}
		if item.File, err = b.put("templates/"+t.Name(), ".yaml", data); err != nil {
			return nil, err
		}
		if !published[t.Name()] {
			report.Templates = append(report.Templates, t.Name())
		}
		out = append(out, item)
	}
	return out, nil
}

// carryList keeps the files of the list before, for a cluster that got that list from a cache. Those of the lists before it go.
func (b *Builder) carryList(ctx context.Context, before *feed.List) error {
	files := []feed.File{before.Index, before.Meta}
	for _, t := range before.Templates {
		files = append(files, t.File)
	}
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(atOnce)
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(b.Out, filepath.FromSlash(path.Join(path.Dir(feed.ListPath), f.Path)))); err == nil {
			continue
		}
		group.Go(func() error {
			data, err := b.Before.File(ctx, f)
			if err != nil {
				return err
			}
			return b.write(path.Join(path.Dir(feed.ListPath), f.Path), data)
		})
	}
	return group.Wait()
}

// put writes a file of the list, with its digest in its name.
func (b *Builder) put(name, ext string, data []byte) (feed.File, error) {
	f := feed.FileOf(name+"-"+short(feed.Digest(data))+ext, data)
	return f, b.write(path.Join(path.Dir(feed.ListPath), f.Path), data)
}

func (b *Builder) write(name string, data []byte) error {
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return fmt.Errorf("%s is outside the site", name)
	}
	file := filepath.Join(b.Out, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o644)
}

// iconTypes are the types of the icons (internal/icons), with the ends of their files' names.
var iconTypes = map[string]string{"image/svg+xml": ".svg", "image/png": ".png", "image/webp": ".webp"}

// icon puts the icon of a chart into the site, and returns its address. In the package it stays a data URI.
func (b *Builder) icon(uri string) (string, error) {
	typ, text, ok := strings.Cut(strings.TrimPrefix(uri, "data:"), ";base64,")
	ext := iconTypes[typ]
	if !ok || ext == "" {
		return "", errors.New("its icon is not a data URI of a type that the catalog takes")
	}
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return "", fmt.Errorf("its icon: %w", err)
	}
	name := short(feed.Digest(data)) + ext
	return b.iconAddress(name), b.write(path.Join(feed.ChartsPath, iconsDir, name), data)
}

func (b *Builder) iconAddress(name string) string {
	return strings.TrimRight(b.Address, "/") + "/" + path.Join(feed.ChartsPath, iconsDir, name)
}

// iconName is the file's name in the address of an icon of the site, whatever address the site had.
func iconName(address string) (string, bool) {
	u, err := url.Parse(address)
	if err != nil {
		return "", false
	}
	dir, name := path.Split(u.Path)
	return name, name != "" && strings.HasSuffix(dir, "/"+path.Join(feed.ChartsPath, iconsDir)+"/")
}

func packageName(name, version string) string { return name + "-" + version + ".tgz" }

func short(digest string) string { return digest[:12] }

// packMeta packs what the import reads beside the charts. The same files always make the same package.
func packMeta(root string) ([]byte, error) {
	dir := filepath.Join(root, "catalog")
	files, err := filepath.Glob(filepath.Join(dir, "descriptions", "*.yaml"))
	if err != nil {
		return nil, err
	}
	files = append(files, filepath.Join(dir, "import-config.yaml"), filepath.Join(dir, "levels.yaml"))
	sort.Strings(files)
	var out bytes.Buffer
	zipper := gzip.NewWriter(&out)
	tape := tar.NewWriter(zipper)
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		name, err := filepath.Rel(dir, file)
		if err != nil {
			return nil, err
		}
		if err := tape.WriteHeader(&tar.Header{Name: filepath.ToSlash(name), Mode: 0o644, Size: int64(len(data)), ModTime: time.Unix(0, 0)}); err != nil {
			return nil, err
		}
		if _, err := tape.Write(data); err != nil {
			return nil, err
		}
	}
	if err := tape.Close(); err != nil {
		return nil, err
	}
	if err := zipper.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func packedSize(data []byte) (int64, error) {
	var out bytes.Buffer
	zipper := gzip.NewWriter(&out)
	if _, err := zipper.Write(data); err != nil {
		return 0, err
	}
	if err := zipper.Close(); err != nil {
		return 0, err
	}
	return int64(out.Len()), nil
}

func sizeOf(dir string) (int64, error) {
	var size int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		size += info.Size()
		return nil
	})
	return size, err
}
