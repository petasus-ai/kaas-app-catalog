// Package update is the cluster's look for updates, which the CronJob kaas-catalog-update runs: it reads the signed list that
// the catalog publishes (internal/feed), and puts what is new in it into the App Store and among the stack templates. An
// image of the catalog is not needed for that, and nothing that users installed changes: the console shows them the new versions.
//
// What comes is chosen as the import and sync-templates choose it: by the cluster's level, the GPU switch, what the cluster has,
// and the record of what it once had (internal/record). Of each chart and template only the newest version comes.
//
// A cluster that cannot reach the address goes on with what it has: that is in the record, and no failure. A list whose
// signature or files are not right is one, and changes nothing.
package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"helm.sh/helm/v3/pkg/chart"
	"k8s.io/klog/v2"

	"github.com/petasus-ai/kaas-catalog/internal/descriptions"
	"github.com/petasus-ai/kaas-catalog/internal/feed"
	"github.com/petasus-ai/kaas-catalog/internal/importer"
	"github.com/petasus-ai/kaas-catalog/internal/level"
	"github.com/petasus-ai/kaas-catalog/internal/lock"
	"github.com/petasus-ai/kaas-catalog/internal/record"
	"github.com/petasus-ai/kaas-catalog/internal/requires"
	"github.com/petasus-ai/kaas-catalog/internal/templates"
)

// Updater looks for updates.
type Updater struct {
	// Feed reads what is published, at URL.
	Feed *feed.Client
	URL  string
	// Level is the cluster's.
	Level level.Level
	// Version is that of this program.
	Version string
	// Record remembers how it ended, and what came.
	Record *record.Store
	// Importer puts the charts in. Its settings come from the published list, and its switches are for the templates too.
	Importer *importer.Importer
	// Syncer makes the templates. Its Wait is for the store copies of charts that came in the same run.
	Syncer *templates.Syncer
	// Ready checks the App Store, and sets the Importer's Store. It runs before charts are put in.
	Ready func(context.Context) error
	// Hold runs a function while no other program of the catalog writes into the App Store; nil just runs it.
	Hold func(context.Context, func(context.Context) error) error
	// Now is the time; nil is time.Now.
	Now func() time.Time
}

// run is one look.
type run struct {
	*Updater
	before *record.Record
	// list is the published one, nil when it could not be read.
	list *feed.List
	// by is what the record says of who applied a list.
	by string
	// changed: the list, this program or what the cluster takes is not what it was when all was last put in.
	changed bool
	added   []record.Added
	// charts and templates have the reason for each that did not come; nil when they were not looked at.
	charts, templates map[string]string
	// waiting are those of templates that come once the cluster has what they need.
	waiting []record.Waiting
	errs    []error
}

// Run looks once, and writes into the record how it ended.
func (u *Updater) Run(ctx context.Context) error {
	now := time.Now
	if u.Now != nil {
		now = u.Now
	}
	began := now().UTC().Truncate(time.Second)
	if err := u.Record.Update(ctx, func(rec *record.Record) { rec.Looking = &began }); err != nil {
		// Only the console does not show it.
		klog.Warningf("%v", err)
	}
	r := &run{Updater: u}
	r.look(ctx)
	// An address that cannot be reached is no failure of the job, which would only tell an administrator to look at it again
	// and again in a cluster without the internet. Nor is an import at work, such as that of an upgrade: the next look comes.
	quiet := true
	var texts []string
	for _, err := range r.errs {
		quiet = quiet && (errors.Is(err, feed.ErrUnreachable) || errors.Is(err, lock.ErrBusy))
		texts = append(texts, err.Error())
		klog.Errorf("%v", err)
	}
	// Also when the pod is told to stop.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	at := now().UTC().Truncate(time.Second)
	if err := u.Record.Update(ctx, func(rec *record.Record) { r.write(rec, at, strings.Join(texts, "; ")) }); err != nil {
		return fmt.Errorf("write the record: %w", err)
	}
	if quiet {
		return nil
	}
	return errors.New(strings.Join(texts, "; "))
}

// maxError is how much of the errors goes into the record. The log has all.
const maxError = 2000

// errOlder says that the list is older than the one that the cluster has read.
var errOlder = errors.New("an older list")

// reasonOf is what kind of failure it is (record.LastReason). Of several the first tells it: the others mostly follow from it.
func reasonOf(errs []error) string {
	if len(errs) == 0 {
		return ""
	}
	var certificate *tls.CertificateVerificationError
	if errors.As(errs[0], &certificate) {
		return record.ReasonCertificate
	}
	for _, known := range []struct {
		err    error
		reason string
	}{
		// Before ErrUnreachable, which look gives it too.
		{feed.ErrNotThere, record.ReasonNotPublished}, {feed.ErrRefused, record.ReasonNotPublished}, {feed.ErrNoList, record.ReasonNotPublished},
		{feed.ErrUnreachable, record.ReasonUnreachable}, {feed.ErrSignature, record.ReasonSignature}, {feed.ErrSchema, record.ReasonSchema},
		{errOlder, record.ReasonOlder}, {lock.ErrBusy, record.ReasonBusy},
	} {
		if errors.Is(errs[0], known.err) {
			return known.reason
		}
	}
	return record.ReasonFailed
}

func (r *run) write(rec *record.Record, at time.Time, failure string) {
	if len(failure) > maxError {
		failure = strings.ToValidUTF8(failure[:maxError], "") + "…"
	}
	rec.Looking, rec.LastCheck, rec.LastError, rec.LastReason, rec.URL = nil, &at, failure, reasonOf(r.errs), r.URL
	for _, a := range r.added {
		a.At = at
		rec.Add(a)
	}
	if r.list == nil {
		return
	}
	rec.GeneratedAt, rec.Commit = &r.list.GeneratedAt, r.list.Commit
	for kind, reasons := range map[string]map[string]string{record.Chart: r.charts, record.Template: r.templates} {
		if reasons == nil {
			continue
		}
		if rec.Skipped == nil {
			rec.Skipped = map[string]string{}
		}
		maps.DeleteFunc(rec.Skipped, func(key, _ string) bool { return strings.HasPrefix(key, kind+"/") })
		for name, why := range reasons {
			rec.Skipped[kind+"/"+name] = why
		}
	}
	if r.templates != nil {
		rec.Waiting = append([]record.Waiting{}, r.waiting...)
	}
	if len(r.errs) == 0 {
		rec.LastSuccess, rec.Applied, rec.AppliedBy = &at, &r.list.GeneratedAt, r.by
	}
}

func (r *run) fail(err error) { r.errs = append(r.errs, err) }

func (r *run) look(ctx context.Context) {
	var err error
	if r.before, err = r.Record.Load(ctx); err != nil {
		r.fail(err)
		return
	}
	list, err := r.Feed.List(ctx)
	if errors.Is(err, feed.ErrNotThere) {
		// Such as an address with a mistake, which the record tells.
		err = fmt.Errorf("%w: no catalog is published there: %w", feed.ErrUnreachable, err)
	}
	if err != nil {
		r.fail(err)
		return
	}
	if seen := r.before.GeneratedAt; seen != nil && list.GeneratedAt.Before(*seen) {
		r.fail(fmt.Errorf("%w: the list at %s is of %s, and the cluster has read the one of %s", errOlder, r.URL, list.GeneratedAt.Format(time.RFC3339), seen.Format(time.RFC3339)))
		return
	}
	r.list = list
	r.by = fmt.Sprintf("%s, level %s, gpu %t", r.Version, r.Level, r.Importer.Switches.Has(requires.GPU))
	r.changed = r.before.Applied == nil || !r.before.Applied.Equal(list.GeneratedAt) || r.before.AppliedBy != r.by
	klog.Infof("the list of %s, the commit %.12s", list.GeneratedAt.Format(time.RFC3339), list.Commit)

	if r.changed {
		if err := r.putCharts(ctx); errors.Is(err, lock.ErrBusy) {
			// The templates wait for the charts.
			r.fail(err)
			return
		} else if err != nil {
			r.fail(err)
		}
	}
	if err := r.putTemplates(ctx); err != nil {
		r.fail(err)
	}
}

// putCharts suspends what was withdrawn, and puts the newest version of each chart into the App Store.
func (r *run) putCharts(ctx context.Context) error {
	index, err := r.Feed.Index(ctx, r.list)
	if err != nil {
		return err
	}
	levels, err := r.readMeta(ctx)
	if err != nil {
		return err
	}
	r.Importer.Filter, r.Importer.Record = &level.Filter{Level: r.Level, Levels: levels}, r.Record
	hold := r.Hold
	if hold == nil {
		hold = func(ctx context.Context, f func(context.Context) error) error { return f(ctx) }
	}
	return hold(ctx, func(ctx context.Context) error {
		if r.Ready != nil {
			if err := r.Ready(ctx); err != nil {
				return err
			}
		}
		// Before the new ones: a stack template may not wait for what goes.
		for _, w := range r.list.Withdrawn {
			if w.Chart == "" {
				continue
			}
			if did, err := r.Importer.Withdraw(ctx, w.Chart, w.Version, w.Reason); err != nil {
				r.fail(err)
			} else if did {
				klog.Infof("withdrew %s %s: %s", w.Chart, w.Version, w.Reason)
			}
		}
		r.charts = map[string]string{}
		for _, name := range slices.Sorted(maps.Keys(levels.Charts)) {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := r.putChart(ctx, index, name); err != nil {
				r.charts[name] = err.Error()
				r.fail(fmt.Errorf("%s: %w", name, err))
			}
		}
		return r.Importer.Remember(ctx)
	})
}

func (r *run) putChart(ctx context.Context, index *feed.Index, name string) error {
	newest := r.newest(index.Entries[name])
	if newest == nil {
		return nil
	}
	if why, err := r.Importer.LeavesOut(newest.Metadata); why != "" || err != nil {
		return err
	}
	step, why, err := r.Importer.Wants(ctx, name, newest.Version)
	if err != nil {
		return err
	}
	switch step {
	case record.Leave:
		r.charts[name] = why
		klog.Infof("leave %s %s out: %s", name, newest.Version, why)
		return nil
	case record.Refresh:
		md := *newest.Metadata
		// An address, where the App Store has the icon itself. An icon that changed comes with a new version.
		md.Icon = ""
		return r.Importer.Refresh(ctx, &chart.Chart{Metadata: &md})
	}
	data, err := r.Feed.Chart(ctx, newest)
	if err != nil {
		return err
	}
	if err := r.Importer.Import(ctx, data); err != nil {
		return err
	}
	r.added = append(r.added, record.Added{Kind: record.Chart, Name: name, Version: newest.Version})
	return nil
}

// newest is the highest version that was not withdrawn, or nil.
func (r *run) newest(versions []*feed.ChartVersion) *feed.ChartVersion {
	var newest *feed.ChartVersion
	for _, v := range versions {
		if !r.list.IsWithdrawn(v.Name, v.Version) && (newest == nil || record.Highest(newest.Version, v.Version) == v.Version) {
			newest = v
		}
	}
	return newest
}

// readMeta reads the levels, and gives the Importer its settings and texts.
func (r *run) readMeta(ctx context.Context) (*level.Levels, error) {
	data, err := r.Feed.File(ctx, r.list.Meta)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "meta-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := unpack(data, dir); err != nil {
		return nil, fmt.Errorf("%s: %w", r.list.Meta.Path, err)
	}
	if r.Importer.Config, err = importer.LoadPublishedConfig(filepath.Join(dir, "import-config.yaml")); err != nil {
		return nil, err
	}
	if r.Importer.Descriptions, err = descriptions.LoadPublished(filepath.Join(dir, "descriptions")); err != nil {
		return nil, err
	}
	return level.LoadPublished(filepath.Join(dir, "levels.yaml"))
}

// maxMeta is the most that is unpacked, into the memory of the pod (its /tmp).
const maxMeta = 8 << 20

// unpack unpacks the files of a package into dir.
func unpack(data []byte, dir string) error {
	zipper, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	all, err := io.ReadAll(io.LimitReader(zipper, maxMeta+1))
	if err != nil {
		return err
	}
	if len(all) > maxMeta {
		return fmt.Errorf("it has more than %d bytes", maxMeta)
	}
	tape := tar.NewReader(bytes.NewReader(all))
	for {
		head, err := tape.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.FromSlash(path.Clean(head.Name))
		if head.Typeflag != tar.TypeReg || !filepath.IsLocal(name) {
			return fmt.Errorf("%q is not a file inside it", head.Name)
		}
		text, err := io.ReadAll(tape)
		if err != nil {
			return err
		}
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(file, text, 0o600); err != nil {
			return err
		}
	}
}

// putTemplates suspends what was withdrawn, and makes the templates that the cluster can take. It runs each time: a template
// may wait for an operator or for the shared Gateway.
func (r *run) putTemplates(ctx context.Context) error {
	there, err := r.Syncer.Look(ctx)
	if err != nil || there.NoAPI {
		return err
	}
	withdrawn := map[string]bool{}
	for _, w := range r.list.Withdrawn {
		if w.Template == "" {
			continue
		}
		withdrawn[w.Template+"-"+w.Version] = true
		if did, err := r.Syncer.Withdraw(ctx, there, w.Template, w.Version); err != nil {
			r.fail(err)
		} else if did {
			klog.Infof("withdrew the stack template %s %s: %s", w.Template, w.Version, w.Reason)
		}
	}
	r.templates = map[string]string{}
	var list []*templates.Template
	wanted := map[string]feed.Template{}
	for _, t := range r.list.Templates {
		if withdrawn[t.Name+"-"+t.Version] || !r.Level.Holds(level.Level(t.Level)) ||
			slices.Contains(t.Requires, requires.GPU) && !r.Importer.Switches.Has(requires.GPU) {
			continue
		}
		step, why := there.Wants(t.Name, t.Version)
		if step == record.Leave {
			r.templates[t.Name] = why
			continue
		}
		if step == record.Refresh && !r.changed {
			continue
		}
		read, err := r.readTemplate(ctx, t)
		if err != nil {
			r.templates[t.Name] = err.Error()
			r.fail(fmt.Errorf("the stack template %s: %w", t.Name, err))
			continue
		}
		list = append(list, read)
		if step == record.Make {
			wanted[t.Name+"-"+t.Version] = t
		}
	}
	if len(list) == 0 {
		return nil
	}
	s := *r.Syncer
	s.Switches, s.Published, s.CatalogVersion = r.Importer.Switches, true, fmt.Sprintf("%.12s", r.list.Commit)
	res, err := s.Sync(ctx, list)
	if err != nil {
		return err
	}
	for _, name := range res.Made {
		r.added = append(r.added, record.Added{Kind: record.Template, Name: wanted[name].Name, Version: wanted[name].Version})
	}
	for name, why := range res.Skipped {
		if t, ok := wanted[name]; ok {
			r.templates[t.Name] = why
		}
	}
	for _, name := range slices.Sorted(maps.Keys(res.Waiting)) {
		if _, ok := wanted[name]; ok {
			r.waiting = append(r.waiting, res.Waiting[name])
		}
	}
	return nil
}

func (r *run) readTemplate(ctx context.Context, t feed.Template) (*templates.Template, error) {
	data, err := r.Feed.File(ctx, t.File)
	if err != nil {
		return nil, err
	}
	read, err := templates.Read(t.Path, data)
	if err != nil {
		return nil, err
	}
	if read.SpecName() != t.Name || read.Version() != t.Version {
		return nil, fmt.Errorf("%s has the template %s", t.Path, read.Name())
	}
	return read, nil
}
