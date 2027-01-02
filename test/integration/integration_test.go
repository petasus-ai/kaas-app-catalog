//go:build integration

// Package integration runs the hook job's and the CronJobs' commands against a real API server
// (envtest: kube-apiserver and etcd, no nodes), with the console's CRDs as a Petasus Kubernetes
// cluster has them (testdata/crds, from the console's chart, deployment/petasus-kaas-kubesphere)
// and the RBAC the chart petasus-kaas-catalog gives each command's service account. The server
// checks what a cluster would: the StackTemplate schema and its CEL rules on the templates
// made, and the accounts' rights on every call. The console's controllers do not run: the test
// makes the store copies (<app ID>-store) as the App Store would.
//
// make test-integration sets KUBEBUILDER_ASSETS; without it the test is skipped. make check-image
// sets CATALOG_IMAGE too, and the commands then run in that image.
package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/yaml"

	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chart/loader"

	"github.com/petasus-ai/kaas-catalog/internal/apis/application/v1alpha1"
	"github.com/petasus-ai/kaas-catalog/internal/charts"
	"github.com/petasus-ai/kaas-catalog/internal/config"
	"github.com/petasus-ai/kaas-catalog/internal/constants"
	"github.com/petasus-ai/kaas-catalog/internal/contract"
	"github.com/petasus-ai/kaas-catalog/internal/descriptions"
	"github.com/petasus-ai/kaas-catalog/internal/importer"
	"github.com/petasus-ai/kaas-catalog/internal/level"
	"github.com/petasus-ai/kaas-catalog/internal/registry"
	"github.com/petasus-ai/kaas-catalog/internal/requires"
	"github.com/petasus-ai/kaas-catalog/internal/templates"
)

const (
	root      = "../.."
	namespace = "petasus-system"
	template  = "git-server-1.0.5"
	// mirror is the site's prefix of the catalog's images, the chart value imageRegistry.
	mirror = "harbor.example:32443/kaas-catalog/"
)

func newScheme(t *testing.T) *runtime.Scheme {
	s := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{clientgoscheme.AddToScheme, v1alpha1.AddToScheme} {
		if err := add(s); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

type cluster struct {
	env    *envtest.Environment
	scheme *runtime.Scheme
	admin  client.Client
	dyn    dynamic.Interface
}

func start(t *testing.T) *cluster {
	t.Helper()
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set: run make test-integration")
	}
	env := &envtest.Environment{CRDDirectoryPaths: []string{"testdata/crds"}, ErrorIfCRDPathMissing: true}
	cfg, err := env.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	c := &cluster{env: env, scheme: newScheme(t)}
	if c.admin, err = client.New(cfg, client.Options{Scheme: c.scheme}); err != nil {
		t.Fatal(err)
	}
	if c.dyn, err = dynamic.NewForConfig(cfg); err != nil {
		t.Fatal(err)
	}
	return c
}

// as returns the clients of the service account.
func (c *cluster) as(t *testing.T, sa string) (client.Client, dynamic.Interface) {
	t.Helper()
	user, err := c.env.AddUser(envtest.User{
		Name:   "system:serviceaccount:" + namespace + ":" + sa,
		Groups: []string{"system:serviceaccounts", "system:serviceaccounts:" + namespace, "system:authenticated"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := rest.CopyConfig(user.Config())
	cl, err := client.New(cfg, client.Options{Scheme: c.scheme})
	if err != nil {
		t.Fatal(err)
	}
	d, err := dynamic.NewForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return cl, d
}

// installRBAC makes the chart's service accounts and their rights, the record and the lock, as Helm would.
func (c *cluster) installRBAC(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	job, err := loader.LoadDir(filepath.Join(root, "deploy", "petasus-kaas-catalog"))
	if err != nil {
		t.Fatal(err)
	}
	objs, err := charts.Render(job, "kaas-catalog", namespace, nil)
	if err != nil {
		t.Fatal(err)
	}
	made := 0
	for _, o := range objs {
		var obj client.Object
		switch o.Kind() {
		case "ServiceAccount":
			obj = &corev1.ServiceAccount{}
		case "ClusterRole":
			obj = &rbacv1.ClusterRole{}
		case "ClusterRoleBinding":
			obj = &rbacv1.ClusterRoleBinding{}
		case "Role":
			obj = &rbacv1.Role{}
		case "RoleBinding":
			obj = &rbacv1.RoleBinding{}
		case "ConfigMap":
			obj = &corev1.ConfigMap{}
		case "Lease":
			obj = &coordinationv1.Lease{}
		default:
			continue
		}
		data, _ := yaml.Marshal(o)
		if err := yaml.Unmarshal(data, obj); err != nil {
			t.Fatal(err)
		}
		if err := c.admin.Create(ctx, obj); err != nil {
			t.Fatal(err)
		}
		made++
	}
	if made != 12 {
		t.Fatalf("the chart has %d of these objects, want 12", made)
	}
}

func (c *cluster) namespaces(t *testing.T, names ...string) {
	for _, n := range names {
		if err := c.admin.Create(context.Background(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: n}}); err != nil {
			t.Fatal(err)
		}
	}
}

// store is the App Store's S3 store in memory, and the console's two files that point to it.
func store(t *testing.T) (configPath, secretPath string, backend *s3mem.Backend) {
	backend = s3mem.New()
	if err := backend.CreateBucket("app-store"); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(gofakes3.New(backend).Server())
	t.Cleanup(server.Close)
	dir := t.TempDir()
	configPath = filepath.Join(dir, "kubesphere.yaml")
	secretPath = filepath.Join(dir, "openpitrix.yaml")
	cm := "openpitrix:\n  s3:\n    endpoint: " + server.URL + "\n    region: us-east-1\n    disableSSL: true\n    forcePathStyle: true\n    bucket: app-store\n"
	if err := os.WriteFile(configPath, []byte(cm), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secretPath, []byte("openpitrix:\n  s3:\n    accessKeyID: AKIA0000000000000000\n    secretAccessKey: s3cr3t\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return configPath, secretPath, backend
}

// packages packages the catalog's charts as the image carries them.
func packages(t *testing.T) string {
	all, err := charts.LoadAll(filepath.Join(root, "charts"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, ch := range all {
		if _, err := charts.Package(ch, dir); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// copyIntoStore does what the App Store does with an active app: a copy of it,
// <app ID>-store, in the store.
func (c *cluster) copyIntoStore(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	apps := &v1alpha1.HelmApplicationList{}
	if err := c.admin.List(ctx, apps, client.MatchingLabels{importer.BuiltinKey: "true"}); err != nil {
		t.Fatal(err)
	}
	for _, app := range apps.Items {
		if strings.HasSuffix(app.Name, v1alpha1.HelmApplicationAppStoreSuffix) {
			continue
		}
		labels := map[string]string{}
		for k, v := range app.Labels {
			labels[k] = v
		}
		labels[constants.ChartRepoIdLabelKey] = v1alpha1.AppStoreRepoId
		labels[v1alpha1.OriginWorkspaceLabelKey] = app.GetWorkspace()
		delete(labels, constants.WorkspaceLabelKey)
		copied := &v1alpha1.HelmApplication{
			ObjectMeta: metav1.ObjectMeta{Name: app.Name + v1alpha1.HelmApplicationAppStoreSuffix, Labels: labels, Annotations: app.Annotations},
			Spec:       app.Spec,
		}
		if err := c.admin.Create(ctx, copied); err != nil && !apierrors.IsAlreadyExists(err) {
			t.Fatal(err)
		}
	}
}

func gateway() *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "gateway.networking.k8s.io/v1", "kind": "Gateway",
		"metadata": map[string]interface{}{
			"name": templates.GatewayName, "namespace": templates.GatewayNamespace,
			"annotations": map[string]interface{}{templates.ProjectDomainAnnotation: "c1.example.org"},
		},
		"spec": map[string]interface{}{
			"gatewayClassName": "kubelb",
			"listeners": []interface{}{
				map[string]interface{}{"name": "cluster-http", "port": int64(80), "protocol": "HTTP", "hostname": "*.c1.example.org"},
				map[string]interface{}{"name": templates.HTTPSListener, "port": int64(443), "protocol": "HTTPS", "hostname": "*.c1.example.org"},
			},
		},
	}}
}

func TestTheJobAndTheCronJobOnAKaaSCluster(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c := start(t)
	c.namespaces(t, namespace)
	c.installRBAC(t)
	importC, importD := c.as(t, "kaas-catalog-import")
	cronC, cronD := c.as(t, "kaas-catalog-templates")

	// The accounts may do nothing else: a Secret is out of reach.
	if err := cronC.List(ctx, &corev1.SecretList{}); !apierrors.IsForbidden(err) {
		t.Fatalf("the CronJob's account lists Secrets: %v", err)
	}

	configPath, secretPath, backend := store(t)
	checker := &contract.Checker{Client: importC, Dynamic: importD, ConfigPath: configPath, SecretPath: secretPath}

	// ① The console has not made the system-workspace yet: the import waits, and gives up.
	if _, err := checker.Wait(ctx, 100*time.Millisecond, 3*time.Second); err == nil || !strings.Contains(err.Error(), "system-workspace") {
		t.Fatalf("without the system-workspace: %v", err)
	}
	ws := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "tenant.kubesphere.io/v1alpha1", "kind": "Workspace",
		"metadata": map[string]interface{}{"name": constants.SystemWorkspace},
		"spec":     map[string]interface{}{"manager": "admin"},
	}}
	if _, err := c.dyn.Resource(contract.Workspaces).Create(ctx, ws, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	uploader, err := checker.Wait(ctx, 50*time.Millisecond, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	// ② The import, as the hook job's account.
	cfg, err := importer.LoadConfig(filepath.Join(root, "catalog", "import-config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	texts, err := descriptions.Load(filepath.Join(root, "catalog", "descriptions"))
	if err != nil {
		t.Fatal(err)
	}
	// The level with everything, with the GPU switch on: the API server checks every template.
	gpu := requires.Set{requires.GPU: true}
	levels, err := level.Load(filepath.Join(root, "catalog", "levels.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	filter := &level.Filter{Level: level.Full, Levels: levels}
	im := &importer.Importer{Client: importC, Store: uploader, Config: cfg, Descriptions: texts, Filter: filter, Switches: gpu, ImageRegistry: mirror}
	chartDir := packages(t)
	if err := im.ImportDir(ctx, chartDir); err != nil {
		t.Fatal(err)
	}
	versions := &v1alpha1.HelmApplicationVersionList{}
	if err := c.admin.List(ctx, versions); err != nil {
		t.Fatal(err)
	}
	all := len(catalogCharts(t, gpu))
	if len(versions.Items) != all {
		t.Fatalf("%d versions, want %d", len(versions.Items), all)
	}
	source := sourceCharts(t)
	for _, v := range versions.Items {
		if v.State() != v1alpha1.StateActive {
			t.Errorf("%s %s is %s", v.Spec.Name, v.Spec.Version, v.State())
		}
		checkPackage(t, backend, source, &v)
	}

	// Each app has its description in the console's other languages, a model its record's.
	imported := &v1alpha1.HelmApplicationList{}
	if err := c.admin.List(ctx, imported); err != nil {
		t.Fatal(err)
	}
	for _, app := range imported.Items {
		others := map[string]string{}
		if err := json.Unmarshal([]byte(app.Annotations[constants.DescriptionsAnnotationKey]), &others); err != nil || len(others) != len(descriptions.Languages) {
			t.Errorf("the app %s has descriptions in %d other languages: %v", app.Spec.Name, len(others), err)
		}
		summaries := map[string]string{}
		if err := json.Unmarshal([]byte(app.Annotations[constants.SummariesAnnotationKey]), &summaries); err != nil || len(summaries) != len(descriptions.Languages)+1 {
			t.Errorf("the app %s has summaries in %d languages: %v", app.Spec.Name, len(summaries), err)
		}
	}

	tpls, err := templates.Load(filepath.Join(root, "catalog", "templates"))
	if err != nil {
		t.Fatal(err)
	}

	// ③④ The hook job's sync-templates waits for the store copies, which the App Store makes a
	// moment later, and then makes the templates that need nothing of the cluster, such as
	// WordPress, and skips every template with a route: there is no shared Gateway yet.
	var plain, routed, operated []string
	crds := requires.Set{}
	for _, tpl := range tpls {
		switch {
		case len(tpl.Requires.CRDs()) > 0:
			operated = append(operated, tpl.Name())
			for _, name := range tpl.Requires.CRDs() {
				crds[name] = true
			}
		case tpl.Requires.Has(requires.SharedGateway):
			routed = append(routed, tpl.Name())
		default:
			plain = append(plain, tpl.Name())
		}
	}
	if !slices.ContainsFunc(plain, func(name string) bool { return strings.HasPrefix(name, "wordpress-") }) || !slices.Contains(routed, template) || len(operated) == 0 {
		t.Fatalf("the templates: %v need nothing, %v a Gateway, %v an operator", plain, routed, operated)
	}
	hook := &templates.Syncer{Apps: importC, Dynamic: importD, Filter: filter, Switches: gpu, ImageRegistry: mirror,
		CatalogVersion: "0.1.0", Wait: 10 * time.Second, Poll: 100 * time.Millisecond}
	go func() {
		time.Sleep(500 * time.Millisecond)
		c.copyIntoStore(t)
	}()
	res, err := hook.Sync(ctx, tpls)
	if err != nil {
		t.Fatal(err)
	}
	if !same(res.Made, plain) || !strings.Contains(res.Skipped[template], "shared Gateway") {
		t.Fatalf("the hook job without the Gateway: %+v", res)
	}

	// The CronJob, likewise, until the cluster binds to a Service Hub and has the Gateway.
	cron := &templates.Syncer{Apps: cronC, Dynamic: cronD, Filter: filter, Switches: gpu, ImageRegistry: hook.ImageRegistry, CatalogVersion: "0.1.0"}
	if res, err = cron.Sync(ctx, tpls); err != nil || len(res.Made) != 0 {
		t.Fatalf("the CronJob without the Gateway: %+v, %v", res, err)
	}
	c.namespaces(t, templates.GatewayNamespace)
	if _, err := c.dyn.Resource(templates.Gateways).Namespace(templates.GatewayNamespace).Create(ctx, gateway(), metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	// The API server checks the template against its schema and CEL rules as it makes it.
	if res, err = cron.Sync(ctx, tpls); err != nil {
		t.Fatal(err)
	}
	if !same(res.Made, routed) {
		t.Fatalf("the CronJob with the Gateway: %+v, want %v", res, routed)
	}
	// Then the operators come, and the templates that wait for them.
	for name := range crds {
		c.crd(t, name)
	}
	if res, err = cron.Sync(ctx, tpls); err != nil || !same(res.Made, operated) {
		t.Fatalf("the CronJob with the operators: %+v, %v, want %v", res, err, operated)
	}

	got, err := c.dyn.Resource(templates.StackTemplates).Get(ctx, template, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if state, _, _ := unstructured.NestedString(got.Object, "spec", "state"); state != "Released" {
		t.Errorf("state %s", state)
	}
	if l := got.GetLabels(); l[templates.LabelBuiltin] != "true" || l[templates.LabelCatalogVersion] != "0.1.0" {
		t.Errorf("labels %v", l)
	}
	params, _, _ := unstructured.NestedSlice(got.Object, "spec", "parameters")
	defaults, enums := map[string]interface{}{}, map[string]interface{}{}
	for _, p := range params {
		m := p.(map[string]interface{})
		defaults[m["name"].(string)] = m["default"]
		enums[m["name"].(string)] = m["enum"]
	}
	if defaults["host"] != "git-server.c1.example.org" || defaults["scheme"] != "https" {
		t.Errorf("defaults %v", defaults)
	}
	if enum, _ := enums["host"].([]interface{}); len(enum) != 1 || enum[0] != defaults["host"] {
		t.Errorf("the host is not locked to its default: enum %v", enums["host"])
	}

	// A released template cannot change: what the server says to an update of its tasks.
	unstructured.RemoveNestedField(got.Object, "spec", "outputs")
	if _, err := c.dyn.Resource(templates.StackTemplates).Update(ctx, got, metav1.UpdateOptions{}); err == nil {
		t.Errorf("the server took a change of a released template")
	}

	// Every later run, of either, changes nothing.
	if res, err = cron.Sync(ctx, tpls); err != nil || res.Skipped[template] != "it is there" {
		t.Fatalf("the next CronJob run: %+v, %v", res, err)
	}
	if err := im.ImportDir(ctx, chartDir); err != nil {
		t.Fatal(err)
	}
	apps := &v1alpha1.HelmApplicationList{}
	if err := c.admin.List(ctx, apps); err != nil {
		t.Fatal(err)
	}
	if err := c.admin.List(ctx, versions); err != nil {
		t.Fatal(err)
	}
	if len(apps.Items) != 2*all || len(versions.Items) != all {
		t.Fatalf("after the import again: %d apps and %d versions, want %d apps, their store copies and a version each", len(apps.Items), len(versions.Items), all)
	}
	cats := &v1alpha1.HelmCategoryList{}
	if err := c.admin.List(ctx, cats); err != nil || len(cats.Items) != len(categories(cfg)) {
		t.Fatalf("categories: %d, %v, want %d", len(cats.Items), err, len(categories(cfg)))
	}
}

// same says whether the two lists have the same names, in any order.
func same(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	sort.Strings(a)
	sort.Strings(b)
	return slices.Equal(a, b)
}

// crd makes a CustomResourceDefinition of the name, <plural>.<group>, as an operator would bring.
func (c *cluster) crd(t *testing.T, name string) {
	t.Helper()
	plural, group, _ := strings.Cut(name, ".")
	kind := "K" + plural
	obj := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "apiextensions.k8s.io/v1", "kind": "CustomResourceDefinition",
		"metadata": map[string]interface{}{"name": name,
			"annotations": map[string]interface{}{"api-approved.kubernetes.io": "unapproved, a test"}},
		"spec": map[string]interface{}{
			"group": group, "scope": "Namespaced",
			"names": map[string]interface{}{"plural": plural, "kind": kind, "listKind": kind + "List", "singular": strings.ToLower(kind)},
			"versions": []interface{}{map[string]interface{}{
				"name": "v1", "served": true, "storage": true,
				"schema": map[string]interface{}{"openAPIV3Schema": map[string]interface{}{"type": "object"}},
			}},
		},
	}}
	if _, err := c.dyn.Resource(templates.CRDs).Create(context.Background(), obj, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
}

// sourceCharts are the repository's charts, by name.
func sourceCharts(t *testing.T) map[string]*chart.Chart {
	t.Helper()
	all, err := charts.LoadAll(filepath.Join(root, "charts"))
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// catalogCharts are the catalog's charts that the switches let in.
func catalogCharts(t *testing.T, on requires.Set) []string {
	t.Helper()
	var out []string
	for name, ch := range sourceCharts(t) {
		if len(requires.Parse(ch.Metadata.Annotations[requires.Annotation]).Missing(on)) == 0 {
			out = append(out, name)
		}
	}
	return out
}

// categories are the App Store categories import-config.yaml gives the charts.
func categories(cfg *importer.Config) map[string]bool {
	out := map[string]bool{}
	for _, c := range cfg.AppCategory {
		out[c] = true
	}
	return out
}

// Without the console's stacks, sync-templates makes nothing and succeeds.
func TestSyncWithoutTheStackTemplateAPI(t *testing.T) {
	c := start(t)
	ctx := context.Background()
	crd := &unstructured.Unstructured{}
	crd.SetGroupVersionKind(schema.GroupVersionKind{Group: "apiextensions.k8s.io", Version: "v1", Kind: "CustomResourceDefinition"})
	crd.SetName("stacktemplates.stacks.petasus.io")
	if err := c.admin.Delete(ctx, crd); err != nil {
		t.Fatal(err)
	}
	tpls, err := templates.Load(filepath.Join(root, "catalog", "templates"))
	if err != nil {
		t.Fatal(err)
	}
	s := &templates.Syncer{Apps: c.admin, Dynamic: c.dyn}
	deadline := time.Now().Add(30 * time.Second)
	for {
		res, err := s.Sync(ctx, tpls)
		if err == nil && res.Skipped[template] == "no StackTemplate API" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%+v, %v", res, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// The binary, run with the flags the chart gives it, as the two service accounts. With CATALOG_IMAGE
// it is the image's, with the charts, the templates and the settings that the image carries.
func TestTheCommandsAsTheChartRunsThem(t *testing.T) {
	t.Parallel()
	image := os.Getenv("CATALOG_IMAGE")
	if image != "" && os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Fatal("CATALOG_IMAGE is set and KUBEBUILDER_ASSETS is not: run make check-image")
	}
	ctx := context.Background()
	c := start(t)
	c.namespaces(t, namespace, templates.GatewayNamespace)
	c.installRBAC(t)
	ws := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "tenant.kubesphere.io/v1alpha1", "kind": "Workspace",
		"metadata": map[string]interface{}{"name": constants.SystemWorkspace},
		"spec":     map[string]interface{}{"manager": "admin"},
	}}
	if _, err := c.dyn.Resource(contract.Workspaces).Create(ctx, ws, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.dyn.Resource(templates.Gateways).Namespace(templates.GatewayNamespace).Create(ctx, gateway(), metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	configPath, secretPath, backend := store(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "kaas-catalog")
	if image == "" {
		if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/kaas-catalog").CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	kubeconfig := func(sa string) string {
		user, err := c.env.AddUser(envtest.User{
			Name:   "system:serviceaccount:" + namespace + ":" + sa,
			Groups: []string{"system:serviceaccounts", "system:serviceaccounts:" + namespace, "system:authenticated"},
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		data, err := user.KubeConfig()
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, sa+".kubeconfig")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// local are the flags of a run outside the image: where the repository has what the image carries.
	run := func(kubeconfig string, args, local []string) string {
		cmd := exec.Command(bin, slices.Concat(args, []string{"--kubeconfig", kubeconfig}, local)...)
		if image != "" {
			const inside = "/etc/kubeconfig"
			cmd = inImage(t, image, map[string]string{
				configPath: config.DefaultConfigPath, secretPath: config.DefaultSecretPath, kubeconfig: inside,
			}, slices.Concat(args, []string{"--kubeconfig", inside}))
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", strings.Join(cmd.Args, " "), err, out)
		}
		return string(out)
	}
	catalogDir := filepath.Join(root, "catalog")
	levelsFile := filepath.Join(catalogDir, "levels.yaml")
	importKC := kubeconfig("kaas-catalog-import")

	// The commands' arguments as the chart renders them, the dev channel's (0.0.0-dev),
	// with the paths and the account added: the paths are the image's. The level is full, which has
	// every chart.
	args := chartArgs(t, map[string]interface{}{"level": "full", "importTimeout": "30s", "waitTimeout": "30s", "imageRegistry": mirror})
	var local []string
	if image == "" {
		local = []string{"--chart-dir", packages(t), "--import-config", filepath.Join(catalogDir, "import-config.yaml"),
			"--descriptions", filepath.Join(catalogDir, "descriptions"),
			"--config", configPath, "--secret-config", secretPath, "--poll=200ms", "--levels", levelsFile}
	}
	syncLocal := []string{"--template-dir", filepath.Join(catalogDir, "templates"), "--levels", levelsFile}

	// The hook job's init container, then its container; the store copies come meanwhile.
	run(importKC, args["kaas-catalog-import/import"], local)
	versions := &v1alpha1.HelmApplicationVersionList{}
	if err := c.admin.List(ctx, versions); err != nil {
		t.Fatal(err)
	}
	// The GPU switch is off: the GPU charts are left out.
	if want := len(catalogCharts(t, nil)); len(versions.Items) != want {
		t.Fatalf("%d versions, want %d", len(versions.Items), want)
	}
	source := sourceCharts(t)
	for i := range versions.Items {
		checkPackage(t, backend, source, &versions.Items[i])
	}
	go func() {
		time.Sleep(time.Second)
		c.copyIntoStore(t)
	}()
	out := run(importKC, args["kaas-catalog-import/templates"], syncLocal)
	if !strings.Contains(out, "made the stack template "+template) {
		t.Fatalf("the hook job's sync-templates:\n%s", out)
	}

	// The import had the lock and gave it back, and both wrote into the record.
	lease := &coordinationv1.Lease{}
	if err := c.admin.Get(ctx, client.ObjectKey{Namespace: namespace, Name: "kaas-catalog"}, lease); err != nil {
		t.Fatal(err)
	}
	if lease.Spec.AcquireTime == nil || lease.Spec.HolderIdentity != nil && *lease.Spec.HolderIdentity != "" {
		t.Errorf("the lock: %+v", lease.Spec)
	}
	rec, err := c.record().Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Charts) != len(versions.Items) || rec.Templates["git-server"] == "" {
		t.Errorf("the record has %d charts, want %d, and the templates %v", len(rec.Charts), len(versions.Items), rec.Templates)
	}

	// The CronJob's, which finds it there.
	out = run(kubeconfig("kaas-catalog-templates"), args["kaas-catalog-templates/templates"], syncLocal)
	if !strings.Contains(out, "skip the stack template "+template+": it is there") {
		t.Fatalf("the CronJob's sync-templates:\n%s", out)
	}
	got, err := c.dyn.Resource(templates.StackTemplates).Get(ctx, template, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetLabels()[templates.LabelCatalogVersion] != "0.0.0-dev" {
		t.Fatalf("labels %v", got.GetLabels())
	}
}

// inImage is the image's command, run as the chart's pods run it (podSecurityContext and
// containerSecurityContext in its _helpers.tpl): the user 65532 without rights, a read-only root, and
// /tmp in memory. files are the host's files it gets, each with its path in the container. It is on
// the host's network, where the API server and the S3 store are.
func inImage(t *testing.T, image string, files map[string]string, args []string) *exec.Cmd {
	t.Helper()
	run := []string{"run", "--rm", "--network", "host", "--user", "65532:65532", "--read-only", "--tmpfs", "/tmp:size=16m",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges"}
	for from, to := range files {
		// The test's own files, for its own API server and store: the image's user has to read them.
		if err := os.Chmod(from, 0o644); err != nil {
			t.Fatal(err)
		}
		run = append(run, "-v", from+":"+to+":ro")
	}
	return exec.Command("docker", slices.Concat(run, []string{image}, args)...)
}

// chartArgs renders the chart petasus-kaas-catalog at the dev channel's version and returns each
// container's arguments, by <workload>/<container>.
func chartArgs(t *testing.T, values map[string]interface{}) map[string][]string {
	t.Helper()
	job, err := loader.LoadDir(filepath.Join(root, "deploy", "petasus-kaas-catalog"))
	if err != nil {
		t.Fatal(err)
	}
	job.Metadata.Version, job.Metadata.AppVersion = "0.0.0-dev", "dev"
	objs, err := charts.Render(job, "kaas-catalog", namespace, values)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, o := range objs {
		spec, _ := o["spec"].(map[string]interface{})
		if o.Kind() == "CronJob" {
			jt, _ := spec["jobTemplate"].(map[string]interface{})
			spec, _ = jt["spec"].(map[string]interface{})
		}
		tpl, _ := spec["template"].(map[string]interface{})
		pod, _ := tpl["spec"].(map[string]interface{})
		for _, key := range []string{"initContainers", "containers"} {
			list, _ := pod[key].([]interface{})
			for _, ct := range list {
				m := ct.(map[string]interface{})
				var args []string
				for _, a := range m["args"].([]interface{}) {
					args = append(args, a.(string))
				}
				out[o.Name()+"/"+m["name"].(string)] = args
			}
		}
	}
	want := 4
	if values["imageRegistry"] != nil {
		// A mirror does not have the images of what is published, so there is no look for updates.
		want = 3
	}
	if len(out) != want {
		t.Fatalf("the chart runs %d containers, want %d: %v", len(out), want, out)
	}
	return out
}

// The catalog may come before the console: the import waits for the App Store's API, which
// comes with the console's CRDs, and finds it once it is served.
func TestTheImportWaitsForTheConsoleToCome(t *testing.T) {
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set: run make test-integration")
	}
	ctx := context.Background()
	env := &envtest.Environment{}
	cfg, err := env.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	c := &cluster{env: env, scheme: newScheme(t)}
	if c.admin, err = client.New(cfg, client.Options{Scheme: c.scheme}); err != nil {
		t.Fatal(err)
	}
	if c.dyn, err = dynamic.NewForConfig(cfg); err != nil {
		t.Fatal(err)
	}
	configPath, secretPath, _ := store(t)
	checker := &contract.Checker{Client: c.admin, Dynamic: c.dyn, ConfigPath: configPath, SecretPath: secretPath}

	done := make(chan error, 1)
	go func() {
		_, err := checker.Wait(ctx, 200*time.Millisecond, 60*time.Second)
		done <- err
	}()
	time.Sleep(2 * time.Second)
	select {
	case err := <-done:
		t.Fatalf("the wait ended before the console came: %v", err)
	default:
	}
	if _, err := envtest.InstallCRDs(cfg, envtest.CRDInstallOptions{Paths: []string{"testdata/crds"}, ErrorIfPathMissing: true}); err != nil {
		t.Fatal(err)
	}
	ws := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "tenant.kubesphere.io/v1alpha1", "kind": "Workspace",
		"metadata": map[string]interface{}{"name": constants.SystemWorkspace},
		"spec":     map[string]interface{}{"manager": "admin"},
	}}
	deadline := time.Now().Add(20 * time.Second)
	for {
		_, err := c.dyn.Resource(contract.Workspaces).Create(ctx, ws, metav1.CreateOptions{})
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err := <-done; err != nil {
		t.Fatalf("the wait did not see the console come: %v", err)
	}
}

// checkPackage checks the package the App Store keeps for the version: it is there, and the
// images of its chart, rendered with its defaults, are those of the repository's chart, each from
// the site's mirror.
func checkPackage(t *testing.T, backend *s3mem.Backend, source map[string]*chart.Chart, v *v1alpha1.HelmApplicationVersion) {
	t.Helper()
	obj, err := backend.GetObject("app-store", constants.SystemWorkspace+"/"+v.Name, nil)
	if err != nil {
		t.Errorf("no package for %s: %v", v.Name, err)
		return
	}
	defer obj.Contents.Close()
	data, err := io.ReadAll(obj.Contents)
	if err != nil {
		t.Fatal(err)
	}
	ch, err := loader.LoadArchive(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the package of %s: %v", v.Name, err)
	}
	objs, err := charts.Render(ch, ch.Name(), "default", nil)
	if err != nil {
		t.Fatalf("%s: %v", ch.Name(), err)
	}
	own := source[ch.Name()]
	if own == nil {
		t.Fatalf("the repository has no chart %s", ch.Name())
	}
	ownObjs, err := charts.Render(own, own.Name(), "default", nil)
	if err != nil {
		t.Fatalf("%s: %v", own.Name(), err)
	}
	var want []string
	for _, img := range charts.AllImages(own, ownObjs, "") {
		if registry.Kept(img) {
			want = append(want, img)
			continue
		}
		want = append(want, mirror+img)
	}
	got := charts.AllImages(ch, objs, mirror)
	sort.Strings(want)
	sort.Strings(got)
	if !slices.Equal(got, want) {
		t.Errorf("%s: images %v, want %v", ch.Name(), got, want)
	}
}
