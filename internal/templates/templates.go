// Package templates makes the catalog's stack templates in the cluster (sync-templates). The
// chart's hook job runs it after the import, and its CronJob every few minutes after that:
// a template is made in the first run in which the cluster can take it, and never changed
// after, as a released version cannot change.
//
// For each template, in this order, the first of these that holds skips it in this run, and
// none fails the run:
//
//  1. a StackTemplate of its name is there (made before, by this job or another), or a newer version of it is or
//     was, or somebody took the template away (record.Decide);
//  2. it is of a level above the cluster's (level.Filter);
//  3. it requires a switch that is off (requires.GPU);
//  4. an app version one of its Helm tasks installs is not active in the App Store yet (no
//     store copy, <app ID>-store, of the catalog's app with it);
//  5. it requires the shared Gateway kubelb/kubelb, and the cluster has none yet;
//  6. it requires an operator's CustomResourceDefinition, and the cluster has none yet.
//
// A template the catalog made before, in its newest version, gets the icon, the area, the summaries and the paragraphs of
// the description its file has now: they are how the App Store shows it, not what it installs.
//
// The look for updates (internal/update) makes templates of the published list in the same way.
//
// A template that is made has its placeholders filled (Fill), the label
// stacks.petasus.io/builtin, and the catalog's version as a label.
package templates

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/dynamic"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-catalog/internal/apis/application/v1alpha1"
	"github.com/petasus-ai/kaas-catalog/internal/constants"
	"github.com/petasus-ai/kaas-catalog/internal/descriptions"
	"github.com/petasus-ai/kaas-catalog/internal/level"
	"github.com/petasus-ai/kaas-catalog/internal/record"
	"github.com/petasus-ai/kaas-catalog/internal/requires"
)

// The objects sync-templates reads and writes, as unstructured objects: the catalog does not
// depend on the console's or Gateway API's Go modules.
var (
	StackTemplates = schema.GroupVersionResource{Group: "stacks.petasus.io", Version: "v1alpha1", Resource: "stacktemplates"}
	Gateways       = schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1", Resource: "gateways"}
	CRDs           = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}
)

const (
	// LabelBuiltin marks a template the catalog made (the console's stacksv1alpha1.LabelBuiltin).
	LabelBuiltin = "stacks.petasus.io/builtin"
	// LabelCatalogVersion is the version of the catalog that made the template.
	LabelCatalogVersion = "catalog.petasus.io/version"

	// The shared Gateway petasus-resource-manager makes on a cluster bound to a Service Hub
	// (internal/controller/kubelb_shared_gateway.go), its annotation of the project domains
	// (D[,D2]: a project P's routes may use P.D and the names under it), and its HTTPS
	// listener, for *.D, which it has when the hub issues certificates.
	GatewayNamespace        = "kubelb"
	GatewayName             = "kubelb"
	ProjectDomainAnnotation = "routes.kubesphere.io/project-domain"
	HTTPSListener           = "cluster-https"
)

// Template is a stack template of the catalog, as its file has it.
type Template struct {
	File   string
	Object *unstructured.Unstructured
	// Requires is what the cluster must have (requires.Annotation).
	Requires requires.Set
	// Apps are the app versions its Helm tasks install.
	Apps []AppVersion
	// Unknown are the requirements that this program does not know, which a published template newer than it may have.
	Unknown []string
}

// AppVersion is an app of the App Store, by name, and a version of its chart.
type AppVersion struct {
	App     string
	Version string
}

func (a AppVersion) String() string { return a.App + " " + a.Version }

// SpecName is the template's name in the catalog, shared by its versions.
func (t *Template) SpecName() string {
	name, _, _ := unstructured.NestedString(t.Object.Object, "spec", "name")
	return name
}

// Version is the template's spec.version.
func (t *Template) Version() string {
	version, _, _ := unstructured.NestedString(t.Object.Object, "spec", "version")
	return version
}

// Title is the template's name for people.
func (t *Template) Title() string {
	title, _, _ := unstructured.NestedString(t.Object.Object, "spec", "displayName")
	return cmp.Or(title, t.SpecName())
}

// Name is the template's object name, <spec.name>-<spec.version>.
func (t *Template) Name() string { return t.Object.GetName() }

// known are the requirements a template may have, beside a CustomResourceDefinition.
var known = requires.Set{requires.GPU: true, requires.SharedGateway: true}

// Load reads every template file (*.yaml) of dir, in the order of their names.
func Load(dir string) ([]*Template, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	var out []*Template
	names := map[string]string{}
	for _, file := range files {
		t, err := LoadFile(file)
		if err != nil {
			return nil, err
		}
		if other, ok := names[t.Name()]; ok {
			return nil, fmt.Errorf("%s and %s both make %s", other, file, t.Name())
		}
		names[t.Name()] = file
		out = append(out, t)
	}
	return out, nil
}

// LoadFile reads one template file, and refuses one with a requirement that the catalog does not know.
func LoadFile(file string) (*Template, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	t, err := Read(file, data)
	if err != nil {
		return nil, err
	}
	if len(t.Unknown) > 0 {
		return nil, fmt.Errorf("%s: %s requires %s, which the catalog does not know", file, t.Name(), strings.Join(t.Unknown, ", "))
	}
	return t, nil
}

// Read reads a template from the content of the file.
func Read(file string, data []byte) (*Template, error) {
	obj := map[string]interface{}{}
	if err := yaml.Unmarshal(data, &obj); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	u := &unstructured.Unstructured{Object: obj}
	if gvk := u.GroupVersionKind(); gvk.GroupVersion() != StackTemplates.GroupVersion() || gvk.Kind != "StackTemplate" {
		return nil, fmt.Errorf("%s: a %s, not a %s StackTemplate", file, gvk, StackTemplates.GroupVersion())
	}
	name, _, _ := unstructured.NestedString(obj, "spec", "name")
	version, _, _ := unstructured.NestedString(obj, "spec", "version")
	if u.GetName() != name+"-"+version {
		return nil, fmt.Errorf("%s: the name %s is not <spec.name>-<spec.version> (%s-%s)", file, u.GetName(), name, version)
	}
	t := &Template{File: file, Object: u, Requires: requires.Parse(u.GetAnnotations()[requires.Annotation])}
	have := requires.Set{}
	for r := range known {
		have[r] = true
	}
	for _, name := range t.Requires.CRDs() {
		have[requires.CRDPrefix+name] = true
	}
	t.Unknown = t.Requires.Missing(have)
	tasks, _, _ := unstructured.NestedSlice(obj, "spec", "tasks")
	for _, task := range tasks {
		m, _ := task.(map[string]interface{})
		app, _, _ := unstructured.NestedString(m, "helm", "app")
		ver, _, _ := unstructured.NestedString(m, "helm", "version")
		if app != "" {
			t.Apps = append(t.Apps, AppVersion{App: app, Version: ver})
		}
	}
	return t, nil
}

// Syncer makes the templates.
type Syncer struct {
	// Apps reads the App Store's apps and versions.
	Apps client.Reader
	// Dynamic reads and makes the templates, and reads the Gateway.
	Dynamic dynamic.Interface
	// Filter chooses the templates of the cluster's level; nil makes every level's.
	Filter *level.Filter
	// Switches are the switches that are on (requires.GPU).
	Switches requires.Set
	// ImageRegistry is ${IMAGE_REGISTRY}.
	ImageRegistry string
	// CatalogVersion is the version label of the templates it makes.
	CatalogVersion string
	// Wait is how long to wait for the App Store to copy the apps the templates install into the
	// store, before the templates that still lack one are skipped; 0 does not wait. An app that
	// is not in the App Store at all is not waited for.
	Wait time.Duration
	// Poll is how often it looks while it waits; 0 is 5s.
	Poll time.Duration
	// Record remembers what the catalog put in, so that nothing comes back that somebody took away; nil remembers nothing.
	Record *record.Store
	// FollowsUpdates: these are the templates of an image, in a cluster that looks for updates by itself. Once it has read a
	// published list, the words and icons come from there, and the image's may be older.
	FollowsUpdates bool
	// Published: these are templates of the published list, which may be newer than the console: one that the cluster does
	// not take is skipped.
	Published bool
}

// There is what the cluster has of the catalog's templates.
type There struct {
	record *record.Record
	// NoAPI: the console has no stacks.
	NoAPI bool
	// states has the spec.state of every template that the catalog made, by its object name.
	states map[string]string
	// versions are those of the templates that the catalog made, by spec.name.
	versions map[string][]record.Version
}

// page is how many templates are read at a time. Each has its manifests. versionsPage is the same of the apps' versions.
const (
	page         = 50
	versionsPage = 200
)

// Look reads what is there.
func (s *Syncer) Look(ctx context.Context) (*There, error) {
	rec, err := s.Record.Load(ctx)
	if err != nil {
		return nil, err
	}
	there := &There{record: rec, states: map[string]string{}, versions: map[string][]record.Version{}}
	for next := ""; ; {
		list, err := s.Dynamic.Resource(StackTemplates).List(ctx, metav1.ListOptions{LabelSelector: LabelBuiltin + "=true", Limit: page, Continue: next})
		if apierrors.IsNotFound(err) {
			there.NoAPI = true
			return there, nil
		}
		if err != nil {
			return nil, fmt.Errorf("list the stack templates: %w", err)
		}
		for i := range list.Items {
			t := &Template{Object: &list.Items[i]}
			state, _, _ := unstructured.NestedString(t.Object.Object, "spec", "state")
			there.states[t.Name()] = state
			there.versions[t.SpecName()] = append(there.versions[t.SpecName()], record.Version{
				Version: t.Version(), Offered: state == released,
				Retired: state == suspended && !slices.Contains(rec.Withdrawn, record.Item(record.Template, t.SpecName(), t.Version())),
			})
		}
		if next = list.GetContinue(); next == "" {
			return there, nil
		}
	}
}

// The states of a template (spec.state).
const (
	released  = "Released"
	suspended = "Suspended"
)

// Wants says what to do with a version of a template (record.Decide), and with record.Leave why.
func (t *There) Wants(name, version string) (record.Step, string) {
	return record.Decide(version, t.versions[name], t.record.Templates[name])
}

// Withdraw suspends a version of a template, once, and says whether the cluster has it: an administrator may release it
// again.
func (s *Syncer) Withdraw(ctx context.Context, there *There, name, version string) (bool, error) {
	object, item := name+"-"+version, record.Item(record.Template, name, version)
	state, has := there.states[object]
	if !has || slices.Contains(there.record.Withdrawn, item) {
		return false, nil
	}
	if state == released {
		patch := []byte(`{"spec":{"state":"` + suspended + `"}}`)
		if _, err := s.Dynamic.Resource(StackTemplates).Patch(ctx, object, types.MergePatchType, patch, metav1.PatchOptions{FieldManager: "kaas-catalog"}); err != nil {
			return false, fmt.Errorf("suspend the stack template %s: %w", object, err)
		}
		there.states[object] = suspended
	}
	there.record.Withdrawn = append(there.record.Withdrawn, item)
	return true, s.Record.Update(ctx, func(r *record.Record) { r.Withdraw(item) })
}

// Result says what a run did with each template.
type Result struct {
	Made    []string
	Skipped map[string]string
	// Waiting are those of Skipped that come once the cluster has what they need, by the same names.
	Waiting map[string]record.Waiting
}

// Sync makes the templates the cluster can take and does not have yet.
func (s *Syncer) Sync(ctx context.Context, templates []*Template) (*Result, error) {
	res := &Result{Skipped: map[string]string{}, Waiting: map[string]record.Waiting{}}
	st := s.Dynamic.Resource(StackTemplates)
	have, err := s.Look(ctx)
	if err != nil {
		return nil, err
	}
	if have.NoAPI {
		klog.Infof("the cluster has no StackTemplate API (a console without stacks): no templates")
		for _, t := range templates {
			res.Skipped[t.Name()] = "no StackTemplate API"
		}
		return res, nil
	}

	// 1 to 3: what is there already, and what the level or a switch leaves out.
	var pending []*Template
	for _, t := range templates {
		step, why := have.Wants(t.SpecName(), t.Version())
		if step == record.Leave {
			res.skip(t, why)
			continue
		}
		// Also one that the catalog did not make may have the name.
		there, err := st.Get(ctx, t.Name(), metav1.GetOptions{})
		switch {
		case err == nil:
			if step == record.Refresh && (!s.FollowsUpdates || have.record.Applied == nil) {
				if err := s.restyle(ctx, t, there); err != nil {
					return nil, err
				}
			}
			res.skip(t, "it is there")
			continue
		case !apierrors.IsNotFound(err):
			return nil, fmt.Errorf("get the stack template %s: %w", t.Name(), err)
		}
		if len(t.Unknown) > 0 {
			res.wait(t, "it requires "+strings.Join(t.Unknown, ", ")+", which this version of the catalog does not know", record.WaitCatalog)
			continue
		}
		why, err = s.Filter.Template(t.SpecName())
		if err != nil {
			return nil, err
		}
		if why != "" {
			res.skip(t, why)
			continue
		}
		if missing := t.Requires.Missing(s.Switches); contains(missing, requires.GPU) {
			res.skip(t, "it requires gpu, which is off")
			continue
		}
		pending = append(pending, t)
	}

	// 4: the App Store's apps, after waiting for them when asked.
	missing, err := s.missingApps(ctx, pending)
	if err != nil {
		return nil, err
	}
	if expected := coming(missing); len(expected) > 0 && s.Wait > 0 {
		klog.Infof("waiting up to %s for the App Store to have %s", s.Wait, strings.Join(expected, ", "))
		poll := s.Poll
		if poll == 0 {
			poll = 5 * time.Second
		}
		err := wait.PollUntilContextTimeout(ctx, poll, s.Wait, false, func(context.Context) (bool, error) {
			// Not with the context of the wait: near its end the client refuses to ask, with an error that does not tell that
			// it is the end, and the templates that lack nothing would not be made either.
			missing, err = s.missingApps(ctx, pending)
			return len(coming(missing)) == 0, err
		})
		if err != nil && !wait.Interrupted(err) {
			return nil, err
		}
	}

	// 5: the shared Gateway, read once for every template.
	gw, err := s.gateway(ctx)
	if err != nil {
		return nil, err
	}
	// Without a Gateway the scheme is http too: a template that does not require the Gateway is made
	// all the same, and its required parameter scheme needs a default.
	values := Values{ImageRegistry: s.ImageRegistry, RouteScheme: "http"}
	if gw.Present {
		values.RouteDomain = gw.Domain
		if gw.HTTPS {
			values.RouteScheme = "https"
		}
	}

	for _, t := range pending {
		if apps := t.lacking(missing); len(apps) > 0 {
			res.wait(t, "the App Store has no active "+strings.Join(apps, ", ")+" yet", record.WaitApp, apps...)
			continue
		}
		if t.Requires.Has(requires.SharedGateway) && !gw.Present {
			res.wait(t, fmt.Sprintf("the cluster has no shared Gateway %s/%s yet", GatewayNamespace, GatewayName), record.WaitGateway)
			continue
		}
		if names, err := s.missingCRDs(ctx, t); err != nil {
			return nil, err
		} else if len(names) > 0 {
			var needs []string
			for _, name := range names {
				needs = append(needs, requires.Operator(name))
			}
			res.wait(t, "the cluster has no "+strings.Join(names, ", ")+" yet: install the operator it comes with", record.WaitOperator, needs...)
			continue
		}
		obj, err := Fill(t.Object, values)
		if err != nil && s.Published {
			res.wait(t, "this version of the catalog cannot fill it in: "+err.Error(), record.WaitCatalog)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t.Name(), err)
		}
		labels := obj.GetLabels()
		if labels == nil {
			labels = map[string]string{}
		}
		labels[LabelBuiltin] = "true"
		if s.CatalogVersion != "" {
			labels[LabelCatalogVersion] = s.CatalogVersion
		}
		obj.SetLabels(labels)
		options := metav1.CreateOptions{FieldManager: "kaas-catalog"}
		if s.Published {
			// A console that does not know a field would leave it out, and the template would not do what it says.
			options.FieldValidation = metav1.FieldValidationStrict
		}
		if _, err := st.Create(ctx, obj, options); err != nil {
			if s.Published && (apierrors.IsBadRequest(err) || apierrors.IsInvalid(err)) {
				res.wait(t, "the cluster's console does not take it: "+err.Error(), record.WaitConsole)
				continue
			}
			if apierrors.IsAlreadyExists(err) {
				res.skip(t, "another run made it a moment ago")
				continue
			}
			return nil, fmt.Errorf("create the stack template %s: %w", t.Name(), err)
		}
		klog.Infof("made the stack template %s", t.Name())
		res.Made = append(res.Made, t.Name())
		have.versions[t.SpecName()] = append(have.versions[t.SpecName()], record.Version{Version: t.Version(), Offered: true})
	}
	return res, s.remember(ctx, have)
}

// remember writes into the record what the cluster has of the templates.
func (s *Syncer) remember(ctx context.Context, there *There) error {
	return s.Record.Update(ctx, func(r *record.Record) {
		for name, versions := range there.versions {
			for _, v := range versions {
				record.Raise(&r.Templates, name, v.Version)
			}
		}
	})
}

// restyle gives a template the catalog made the icon and the area of its file, when it has others, and what the file
// says of the backups, when it has nothing: a console from before that field has left it out. While its description
// has the words of the file, it gets the file's summaries, paragraphs and translations too: one that someone changed
// stays, and the catalog has no summary of it. A released template takes all of them.
func (s *Syncer) restyle(ctx context.Context, t *Template, there *unstructured.Unstructured) error {
	if there.GetLabels()[LabelBuiltin] != "true" {
		return nil
	}
	want, have, change := t.Object.GetAnnotations(), there.GetAnnotations(), map[string]string{}
	said, _, _ := unstructured.NestedString(t.Object.Object, "spec", "description")
	says, _, _ := unstructured.NestedString(there.Object, "spec", "description")
	keys, own := []string{constants.IconAnnotationKey, constants.AreaAnnotationKey}, !descriptions.Same(said, says)
	if !own {
		keys = append(keys, constants.SummariesAnnotationKey)
	}
	for _, key := range keys {
		if want[key] != "" && want[key] != have[key] {
			change[key] = want[key]
		}
	}
	patch := map[string]interface{}{}
	if len(change) > 0 {
		patch["metadata"] = map[string]interface{}{"annotations": change}
	}
	spec := map[string]interface{}{}
	backup, tells, _ := unstructured.NestedSlice(t.Object.Object, "spec", "backup")
	if _, has, _ := unstructured.NestedSlice(there.Object, "spec", "backup"); tells && !has {
		spec["backup"] = backup
	}
	if !own {
		if said != says {
			spec["description"] = said
		}
		words, has, _ := unstructured.NestedStringMap(t.Object.Object, "spec", "descriptions")
		if old, _, _ := unstructured.NestedStringMap(there.Object, "spec", "descriptions"); has && !maps.Equal(words, old) {
			spec["descriptions"] = words
		}
	}
	if len(spec) > 0 {
		patch["spec"] = spec
	}
	if len(patch) == 0 {
		return nil
	}
	data, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	if _, err := s.Dynamic.Resource(StackTemplates).Patch(ctx, t.Name(), types.MergePatchType, data, metav1.PatchOptions{FieldManager: "kaas-catalog"}); err != nil {
		return fmt.Errorf("give the stack template %s what its file has: %w", t.Name(), err)
	}
	klog.Infof("gave the stack template %s the icon and the words of its file", t.Name())
	return nil
}

// missingCRDs are the CustomResourceDefinitions the template requires that the cluster does not have.
func (s *Syncer) missingCRDs(ctx context.Context, t *Template) ([]string, error) {
	var missing []string
	for _, name := range t.Requires.CRDs() {
		if _, err := s.Dynamic.Resource(CRDs).Get(ctx, name, metav1.GetOptions{}); apierrors.IsNotFound(err) {
			missing = append(missing, name)
		} else if err != nil {
			return nil, fmt.Errorf("get the CustomResourceDefinition %s: %w", name, err)
		}
	}
	return missing, nil
}

func (r *Result) skip(t *Template, why string) {
	klog.Infof("skip the stack template %s: %s", t.Name(), why)
	r.Skipped[t.Name()] = why
}

// wait skips a template that comes once the cluster has what it needs.
func (r *Result) wait(t *Template, why, reason string, needs ...string) {
	r.skip(t, why)
	r.Waiting[t.Name()] = record.Waiting{Name: t.SpecName(), Version: t.Version(), Title: t.Title(), Reason: reason, Needs: needs}
}

// lacking lists the template's app versions that missing holds.
func (t *Template) lacking(missing map[string]bool) []string {
	var out []string
	for _, a := range t.Apps {
		if _, ok := missing[a.String()]; ok {
			out = append(out, a.String())
		}
	}
	return out
}

// coming are the missing apps that the App Store is about to copy into the store. Any other may never come, as one that an
// administrator suspended or deleted, and nobody waits for it.
func coming(missing map[string]bool) []string {
	var out []string
	for a, copying := range missing {
		if copying {
			out = append(out, a)
		}
	}
	sort.Strings(out)
	return out
}

// missingApps is the set of the templates' app versions that the App Store has no active
// store copy of, as a stack's Helm task looks for them (the stack controller's resolveApp): a
// store copy (<app ID>-store) of the app's name, and its version of the chart version, active.
// Only the catalog's own app counts (constants.CatalogChartLabelKey): a user's app of the same
// name and version is another chart, and the catalog's template must not install it.
//
// A missing one is true when the store copy is on its way: the catalog's app itself has the version, active.
func (s *Syncer) missingApps(ctx context.Context, templates []*Template) (map[string]bool, error) {
	wanted := map[AppVersion]bool{}
	for _, t := range templates {
		for _, a := range t.Apps {
			wanted[a] = true
		}
	}
	if len(wanted) == 0 {
		return nil, nil
	}
	apps := &v1alpha1.HelmApplicationList{}
	if err := s.Apps.List(ctx, apps); err != nil {
		return nil, fmt.Errorf("list the apps: %w", err)
	}
	named, copies, own := map[string][]string{}, map[string][]string{}, map[string][]string{}
	for _, app := range apps.Items {
		if strings.HasSuffix(app.Name, v1alpha1.HelmApplicationAppStoreSuffix) && app.DeletionTimestamp.IsZero() {
			named[app.Spec.Name] = append(named[app.Spec.Name], app.GetHelmApplicationId())
			if app.Labels[constants.CatalogChartLabelKey] != "" {
				copies[app.Spec.Name] = append(copies[app.Spec.Name], app.GetHelmApplicationId())
			}
		} else if app.Labels[constants.CatalogChartLabelKey] != "" && app.DeletionTimestamp.IsZero() {
			own[app.Spec.Name] = append(own[app.Spec.Name], app.GetHelmApplicationId())
		}
	}
	// All versions in one look, in parts: a look for each app takes the client half a minute.
	active := map[string]map[string]bool{}
	versions := &v1alpha1.HelmApplicationVersionList{}
	for next := ""; ; next = versions.Continue {
		if err := s.Apps.List(ctx, versions, client.HasLabels{constants.ChartApplicationIdLabelKey}, client.Limit(versionsPage), client.Continue(next)); err != nil {
			return nil, fmt.Errorf("list the versions of the apps: %w", err)
		}
		for _, v := range versions.Items {
			if v.Spec.Metadata != nil && v.State() == v1alpha1.StateActive && v.DeletionTimestamp.IsZero() {
				id := v.Labels[constants.ChartApplicationIdLabelKey]
				if active[id] == nil {
					active[id] = map[string]bool{}
				}
				active[id][v.GetChartVersion()] = true
			}
		}
		if versions.Continue == "" {
			break
		}
	}
	missing := map[string]bool{}
	for a := range wanted {
		if ids := named[a.App]; len(ids) > 1 {
			klog.Warningf("the App Store has %d apps named %s (%s): a stack's task that installs it stops until one is renamed",
				len(ids), a.App, strings.Join(ids, ", "))
		}
		has := func(id string) bool { return active[id][a.Version] }
		if !slices.ContainsFunc(copies[a.App], has) {
			missing[a.String()] = slices.ContainsFunc(own[a.App], has)
		}
	}
	return missing, nil
}

// gatewayInfo is what the shared Gateway tells.
type gatewayInfo struct {
	Present bool
	Domain  string
	HTTPS   bool
}

func (s *Syncer) gateway(ctx context.Context) (gatewayInfo, error) {
	gw, err := s.Dynamic.Resource(Gateways).Namespace(GatewayNamespace).Get(ctx, GatewayName, metav1.GetOptions{})
	if err != nil {
		// Not found: no Gateway, or no Gateway API.
		if apierrors.IsNotFound(err) {
			return gatewayInfo{}, nil
		}
		return gatewayInfo{}, fmt.Errorf("get the Gateway %s/%s: %w", GatewayNamespace, GatewayName, err)
	}
	info := gatewayInfo{Present: true}
	for _, d := range strings.Split(gw.GetAnnotations()[ProjectDomainAnnotation], ",") {
		if d = strings.TrimSpace(d); d != "" {
			info.Domain = d
			break
		}
	}
	listeners, _, _ := unstructured.NestedSlice(gw.Object, "spec", "listeners")
	for _, l := range listeners {
		if m, ok := l.(map[string]interface{}); ok && m["name"] == HTTPSListener {
			info.HTTPS = true
		}
	}
	return info, nil
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}
