package publish

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"sync"

	"golang.org/x/sync/errgroup"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-catalog/internal/charts"
	"github.com/petasus-ai/kaas-catalog/internal/feed"
	"github.com/petasus-ai/kaas-catalog/internal/templates"
)

// Unchanged fails with a ChangedError when a chart or a stack template of the repository has the version of a published one and
// another content, and with another error when catalog/withdrawn.yaml has a version that is not published. Both are to be caught
// before a change is merged: a build would stop at them.
func Unchanged(ctx context.Context, root string, c *feed.Client) error {
	there, err := read(ctx, c)
	if err != nil {
		return err
	}
	gone, err := readWithdrawn(root)
	if err != nil {
		return err
	}
	if err := unpublished(gone, there.index, there.list.Templates); err != nil {
		return err
	}
	all, err := loadCharts(root)
	if err != nil {
		return err
	}
	var (
		mu      sync.Mutex
		changed []string
	)
	group, gctx := errgroup.WithContext(ctx)
	group.SetLimit(atOnce)
	for _, ch := range all {
		v := there.index.Get(ch.Name(), ch.Metadata.Version)
		if v == nil {
			continue
		}
		group.Go(func() error {
			published, err := c.Chart(gctx, v)
			if err != nil {
				return err
			}
			data, err := charts.Pack(ch, v.Created)
			if err != nil {
				return err
			}
			files, err := charts.Differ(published, data)
			if err != nil {
				return err
			}
			if len(files) > 0 {
				mu.Lock()
				defer mu.Unlock()
				changed = append(changed, fmt.Sprintf("%s-%s (%v)", ch.Name(), ch.Metadata.Version, files))
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return err
	}
	more, err := changedTemplates(ctx, root, c, there.list)
	if err != nil {
		return err
	}
	changed = append(changed, more...)
	if len(changed) > 0 {
		sort.Strings(changed)
		return &ChangedError{What: changed}
	}
	return nil
}

// changedTemplates lists the stack templates that install something else than the published ones of their version.
func changedTemplates(ctx context.Context, root string, c *feed.Client, list *feed.List) ([]string, error) {
	published := map[string]feed.File{}
	for _, t := range list.Templates {
		published[t.Name+"-"+t.Version] = t.File
	}
	all, err := templates.Load(filepath.Join(root, "catalog", "templates"))
	if err != nil {
		return nil, err
	}
	var changed []string
	for _, t := range all {
		f, ok := published[t.Name()]
		if !ok {
			continue
		}
		data, err := c.File(ctx, f)
		if err != nil {
			return nil, err
		}
		was := map[string]interface{}{}
		if err := yaml.Unmarshal(data, &was); err != nil {
			return nil, fmt.Errorf("%s: %w", f.Path, err)
		}
		if !reflect.DeepEqual(installs(was), installs(t.Object.Object)) {
			changed = append(changed, "the stack template "+t.Name())
		}
	}
	return changed, nil
}

// installs is the spec of a stack template without what a made template gets from its file later too, which may change without a
// new version: how the App Store describes it, and what it says of backups (templates.Syncer).
func installs(template map[string]interface{}) map[string]interface{} {
	spec, _, _ := unstructured.NestedMap(runtime.DeepCopyJSON(template), "spec")
	for _, key := range []string{"description", "descriptions", "backup"} {
		delete(spec, key)
	}
	return spec
}

// Verify reads a whole site as clusters and Helm do, and says what is wrong with it.
func Verify(ctx context.Context, c *feed.Client) (*feed.List, error) {
	there, err := read(ctx, c)
	if err != nil {
		return nil, err
	}
	if _, err := c.File(ctx, there.list.Meta); err != nil {
		return nil, err
	}
	at, err := c.InCharts(indexFile)
	if err != nil {
		return nil, err
	}
	data, err := c.Get(ctx, at)
	if err != nil {
		return nil, err
	}
	var (
		mu    sync.Mutex
		wrong []error
	)
	report := func(err error) {
		if err != nil {
			mu.Lock()
			defer mu.Unlock()
			wrong = append(wrong, err)
		}
	}
	if feed.Digest(data) != there.list.Index.SHA256 {
		report(fmt.Errorf("%s is not the index of the list", at))
	}
	group := &errgroup.Group{}
	group.SetLimit(atOnce)
	try := func(f func() error) {
		group.Go(func() error {
			report(f())
			return nil
		})
	}
	icons := map[string]bool{}
	for _, versions := range there.index.Entries {
		for _, v := range versions {
			try(func() error { _, err := c.Chart(ctx, v); return err })
			name, ok := iconName(v.Icon)
			if !ok {
				report(fmt.Errorf("the icon of %s-%s is not in the site: %.80s", v.Name, v.Version, v.Icon))
			}
			if !ok || icons[name] {
				continue
			}
			icons[name] = true
			try(func() error {
				at, err := c.InCharts(path.Join(iconsDir, name))
				if err != nil {
					return err
				}
				_, err = c.Get(ctx, at)
				return err
			})
		}
	}
	for _, t := range there.list.Templates {
		try(func() error { _, err := c.File(ctx, t.File); return err })
		for _, a := range t.Apps {
			if there.index.Get(a.Chart, a.Version) == nil {
				report(fmt.Errorf("the stack template %s-%s installs %s %s, which is not in the index", t.Name, t.Version, a.Chart, a.Version))
			}
		}
	}
	// None of them returns an error.
	_ = group.Wait()
	return there.list, errors.Join(wrong...)
}
