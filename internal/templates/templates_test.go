package templates

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/petasus-ai/kaas-catalog/internal/apis/application/v1alpha1"
	"github.com/petasus-ai/kaas-catalog/internal/constants"
	"github.com/petasus-ai/kaas-catalog/internal/level"
	"github.com/petasus-ai/kaas-catalog/internal/requires"
)

const gitServer = `apiVersion: stacks.petasus.io/v1alpha1
kind: StackTemplate
metadata:
  name: git-server-1.0.0
  annotations:
    catalog.petasus.io/requires: shared-gateway
spec:
  name: git-server
  version: 1.0.0
  state: Released
  displayName: Git Server (Gitea)
  parameters:
  - name: host
    type: string
    required: true
    default: git-server.${ROUTE_DOMAIN}
    enum: ["git-server.${ROUTE_DOMAIN}"]
  - name: scheme
    type: string
    required: true
    default: ${ROUTE_SCHEME}
  tasks:
  - name: db
    helm: {app: postgresql, version: 1.0.0, project: git-server, releaseName: git-db}
  - name: gitea
    dependsOn: [db]
    helm: {app: gitea, version: 1.0.0, project: git-server, releaseName: gitea}
  - name: route
    dependsOn: [gitea]
    manifest:
      project: git-server
      manifest: |
        apiVersion: gateway.networking.k8s.io/v1
        kind: HTTPRoute
        metadata: {name: gitea}
        spec:
          hostnames: ["{{ .Values.host }}"]
`

const llm = `apiVersion: stacks.petasus.io/v1alpha1
kind: StackTemplate
metadata:
  name: llm-1.0.0
  annotations:
    catalog.petasus.io/requires: gpu
spec:
  name: llm
  version: 1.0.0
  state: Released
  tasks:
  - name: model
    manifest:
      project: llm
      manifest: |
        apiVersion: batch/v1
        kind: Job
        metadata: {name: fetch}
        spec:
          template:
            spec:
              containers:
              - name: fetch
                image: ${IMAGE_REGISTRY}docker.io/library/busybox:1.37
                command: [sh, -c, 'echo ${HOME}']
`

func writeTemplates(t *testing.T, docs ...string) []*Template {
	t.Helper()
	dir := t.TempDir()
	for i, doc := range docs {
		if err := os.WriteFile(filepath.Join(dir, string(rune('a'+i))+".yaml"), []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	list, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// storeApp is an app the App Store copied into the store, with its version of the chart, in a
// state, of the catalog's.
func storeApp(id, name, version, state string) []client.Object {
	return []client.Object{
		&v1alpha1.HelmApplication{ObjectMeta: metav1.ObjectMeta{Name: id + "-store", Labels: map[string]string{constants.CatalogChartLabelKey: name}}, Spec: v1alpha1.HelmApplicationSpec{Name: name}},
		&v1alpha1.HelmApplicationVersion{
			ObjectMeta: metav1.ObjectMeta{Name: "appv-" + id, Labels: map[string]string{constants.ChartApplicationIdLabelKey: id}},
			Spec:       v1alpha1.HelmApplicationVersionSpec{Metadata: &v1alpha1.Metadata{Name: name, Version: version}},
			Status:     v1alpha1.HelmApplicationVersionStatus{State: state},
		},
	}
}

func appsClient(t *testing.T, objs ...client.Object) client.Client {
	s := runtime.NewScheme()
	if err := v1alpha1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	return fake.NewClientBuilder().WithScheme(s).WithObjects(objs...).Build()
}

func gateway(domains string, https bool) *unstructured.Unstructured {
	listeners := []interface{}{map[string]interface{}{"name": "cluster-http", "port": int64(80), "protocol": "HTTP"}}
	if https {
		listeners = append(listeners, map[string]interface{}{"name": HTTPSListener, "port": int64(443), "protocol": "HTTPS"})
	}
	gw := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "gateway.networking.k8s.io/v1", "kind": "Gateway",
		"metadata": map[string]interface{}{"name": GatewayName, "namespace": GatewayNamespace},
		"spec":     map[string]interface{}{"gatewayClassName": "kubelb", "listeners": listeners},
	}}
	if domains != "" {
		gw.SetAnnotations(map[string]string{ProjectDomainAnnotation: domains})
	}
	return gw
}

// dynamicClient is a fake with the Gateways given. They are made through the client: the
// fake's tracker would file a Gateway it is handed under "gatewaies".
func dynamicClient(gateways ...*unstructured.Unstructured) *dynamicfake.FakeDynamicClient {
	d := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		StackTemplates: "StackTemplateList",
		Gateways:       "GatewayList",
	})
	for _, gw := range gateways {
		if _, err := d.Resource(Gateways).Namespace(gw.GetNamespace()).Create(context.Background(), gw, metav1.CreateOptions{}); err != nil {
			panic(err)
		}
	}
	return d
}

func getTemplate(t *testing.T, d *dynamicfake.FakeDynamicClient, name string) *unstructured.Unstructured {
	t.Helper()
	obj, err := d.Resource(StackTemplates).Get(context.Background(), name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return obj
}

func parameterDefaults(obj *unstructured.Unstructured) map[string]interface{} {
	out := map[string]interface{}{}
	params, _, _ := unstructured.NestedSlice(obj.Object, "spec", "parameters")
	for _, p := range params {
		m := p.(map[string]interface{})
		if d, ok := m["default"]; ok {
			out[m["name"].(string)] = d
		}
	}
	return out
}

var bothApps = append(storeApp("app-pg", "postgresql", "1.0.0", v1alpha1.StateActive),
	storeApp("app-gitea", "gitea", "1.0.0", v1alpha1.StateActive)...)

func TestSyncMakesTheTemplateOnceTheGatewayComes(t *testing.T) {
	ctx := context.Background()
	list := writeTemplates(t, gitServer)
	d := dynamicClient()
	s := &Syncer{Apps: appsClient(t, bothApps...), Dynamic: d, CatalogVersion: "1.2.3"}

	res, err := s.Sync(ctx, list)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Made) != 0 || !strings.Contains(res.Skipped["git-server-1.0.0"], "shared Gateway") {
		t.Fatalf("without the Gateway: %+v", res)
	}

	// petasus-resource-manager makes the Gateway when the cluster binds to a hub.
	if _, err := d.Resource(Gateways).Namespace(GatewayNamespace).Create(ctx, gateway("c1.example.org, c1.other.org", true), metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	res, err = s.Sync(ctx, list)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Made) != 1 {
		t.Fatalf("with the Gateway: %+v", res)
	}
	obj := getTemplate(t, d, "git-server-1.0.0")
	defaults := parameterDefaults(obj)
	if defaults["host"] != "git-server.c1.example.org" || defaults["scheme"] != "https" {
		t.Fatalf("defaults %v", defaults)
	}
	// The host is the cluster's to give: the enum allows no other.
	if enum := parameterEnum(obj, "host"); len(enum) != 1 || enum[0] != "git-server.c1.example.org" {
		t.Fatalf("the host's enum %v", enum)
	}
	if l := obj.GetLabels(); l[LabelBuiltin] != "true" || l[LabelCatalogVersion] != "1.2.3" {
		t.Fatalf("labels %v", l)
	}
	// The route's {{ .Values.host }} is the stack's business, not the job's.
	tasks, _, _ := unstructured.NestedSlice(obj.Object, "spec", "tasks")
	manifest, _, _ := unstructured.NestedString(tasks[2].(map[string]interface{}), "manifest", "manifest")
	if !strings.Contains(manifest, `"{{ .Values.host }}"`) {
		t.Fatalf("manifest %q", manifest)
	}

	// The next run leaves it as it is.
	res, err = s.Sync(ctx, list)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Made) != 0 || res.Skipped["git-server-1.0.0"] != "it is there" {
		t.Fatalf("the next run: %+v", res)
	}
}

func TestSyncWithAGatewayWithoutDomainLeavesTheHostToTheUser(t *testing.T) {
	ctx := context.Background()
	d := dynamicClient(gateway("", false))
	s := &Syncer{Apps: appsClient(t, bothApps...), Dynamic: d}
	if _, err := s.Sync(ctx, writeTemplates(t, gitServer)); err != nil {
		t.Fatal(err)
	}
	obj := getTemplate(t, d, "git-server-1.0.0")
	defaults := parameterDefaults(obj)
	if _, ok := defaults["host"]; ok || defaults["scheme"] != "http" {
		t.Fatalf("defaults %v", defaults)
	}
	if enum := parameterEnum(obj, "host"); enum != nil {
		t.Fatalf("the host's enum %v", enum)
	}
}

// A template that does not require the Gateway is made without one: the host is the user's, and the
// scheme has its default.
func TestSyncWithoutAGatewayGivesTheSchemeItsDefault(t *testing.T) {
	d := dynamicClient()
	s := &Syncer{Apps: appsClient(t, bothApps...), Dynamic: d}
	doc := regexp.MustCompile(`(?m)^.*catalog\.petasus\.io/requires:.*\n`).ReplaceAllString(gitServer, "")
	if _, err := s.Sync(context.Background(), writeTemplates(t, doc)); err != nil {
		t.Fatal(err)
	}
	defaults := parameterDefaults(getTemplate(t, d, "git-server-1.0.0"))
	if _, ok := defaults["host"]; ok || defaults["scheme"] != "http" {
		t.Fatalf("defaults %v", defaults)
	}
}

func TestSyncWaitsForTheStoreCopies(t *testing.T) {
	ctx := context.Background()
	list := writeTemplates(t, gitServer)
	apps := appsClient(t, append(storeApp("app-pg", "postgresql", "1.0.0", v1alpha1.StateActive), catalogApp("app-gitea", "gitea", "1.0.0")...)...)
	d := dynamicClient(gateway("c1.example.org", false))
	s := &Syncer{Apps: apps, Dynamic: d}

	// Without --wait (the CronJob): skipped at once.
	res, err := s.Sync(ctx, list)
	if err != nil {
		t.Fatal(err)
	}
	if why := res.Skipped["git-server-1.0.0"]; !strings.Contains(why, "gitea 1.0.0") {
		t.Fatalf("skipped for %q", why)
	}

	// With --wait (the hook job): made once the App Store copies the app into the store.
	s.Wait, s.Poll = 5*time.Second, 10*time.Millisecond
	go func() {
		time.Sleep(50 * time.Millisecond)
		_ = apps.Create(ctx, storeApp("app-gitea", "gitea", "1.0.0", v1alpha1.StateActive)[0])
	}()
	res, err = s.Sync(ctx, list)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Made) != 1 {
		t.Fatalf("after waiting: %+v", res)
	}
}

// A user's app of the name and version is another chart: the template waits for the catalog's own
// app, and is made with both there.
func TestSyncDoesNotTakeAUsersAppForTheCatalogs(t *testing.T) {
	ctx := context.Background()
	users := storeApp("app-user", "gitea", "1.0.0", v1alpha1.StateActive)
	users[0].SetLabels(nil)
	apps := appsClient(t, append(users, storeApp("app-pg", "postgresql", "1.0.0", v1alpha1.StateActive)...)...)
	s := &Syncer{Apps: apps, Dynamic: dynamicClient(gateway("c1.example.org", false))}
	list := writeTemplates(t, gitServer)
	res, err := s.Sync(ctx, list)
	if err != nil {
		t.Fatal(err)
	}
	if why := res.Skipped["git-server-1.0.0"]; !strings.Contains(why, "no active gitea 1.0.0") {
		t.Fatalf("with a user's gitea alone: %+v", res)
	}
	for _, o := range storeApp("app-gitea", "gitea", "1.0.0", v1alpha1.StateActive) {
		if err := apps.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	if res, err = s.Sync(ctx, list); err != nil || len(res.Made) != 1 {
		t.Fatalf("with both: %+v, %v", res, err)
	}
}

func TestSyncSkipsAVersionThatIsNotActive(t *testing.T) {
	ctx := context.Background()
	apps := append(storeApp("app-pg", "postgresql", "1.0.0", v1alpha1.StateActive),
		storeApp("app-gitea", "gitea", "1.0.0", v1alpha1.StateSuspended)...)
	// The original app (not a store copy) does not count either.
	apps = append(apps, &v1alpha1.HelmApplication{ObjectMeta: metav1.ObjectMeta{Name: "app-other"}, Spec: v1alpha1.HelmApplicationSpec{Name: "gitea"}})
	s := &Syncer{Apps: appsClient(t, apps...), Dynamic: dynamicClient(gateway("c1.example.org", false)), Wait: 30 * time.Millisecond, Poll: 10 * time.Millisecond}
	res, err := s.Sync(ctx, writeTemplates(t, gitServer))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Made) != 0 {
		t.Fatalf("made a template whose app version is suspended")
	}
}

func TestSyncMakesTheTemplatesOfTheLevel(t *testing.T) {
	ctx := context.Background()
	list := writeTemplates(t, gitServer)
	d := dynamicClient(gateway("c1.example.org", false))
	filter := &level.Filter{Level: level.Standard, Levels: &level.Levels{Templates: map[string]level.Level{"git-server": level.Full}}}
	s := &Syncer{Apps: appsClient(t, bothApps...), Dynamic: d, Filter: filter}
	res, err := s.Sync(ctx, list)
	if err != nil {
		t.Fatal(err)
	}
	if res.Skipped["git-server-1.0.0"] != "it is of the level full, and the cluster's is standard" {
		t.Fatalf("below its level: %+v", res)
	}
	filter.Level = level.Full
	if res, err = s.Sync(ctx, list); err != nil || len(res.Made) != 1 {
		t.Fatalf("at its level: %+v, %v", res, err)
	}
	// A lower level leaves what is there.
	filter.Level = level.Minimal
	if res, err = s.Sync(ctx, list); err != nil || res.Skipped["git-server-1.0.0"] != "it is there" {
		t.Fatalf("below its level again: %+v, %v", res, err)
	}
	getTemplate(t, d, "git-server-1.0.0")
}

func TestSyncFailsOnATemplateWithoutALevel(t *testing.T) {
	filter := &level.Filter{Level: level.Full, Levels: &level.Levels{}}
	s := &Syncer{Apps: appsClient(t, bothApps...), Dynamic: dynamicClient(gateway("c1.example.org", false)), Filter: filter}
	if _, err := s.Sync(context.Background(), writeTemplates(t, gitServer)); err == nil {
		t.Fatal("no error for a template without a level")
	}
}

func TestSyncLeavesTheGPUTemplatesToTheSwitch(t *testing.T) {
	ctx := context.Background()
	list := writeTemplates(t, llm)
	d := dynamicClient()
	s := &Syncer{Apps: appsClient(t), Dynamic: d}
	res, err := s.Sync(ctx, list)
	if err != nil {
		t.Fatal(err)
	}
	if res.Skipped["llm-1.0.0"] != "it requires gpu, which is off" {
		t.Fatalf("%+v", res)
	}

	// On, its image comes from the site's mirror of the catalog's images; a shell's ${HOME}
	// stays.
	s.Switches = requires.Set{requires.GPU: true}
	s.ImageRegistry = "harbor.example:32443/kaas-catalog/"
	if _, err := s.Sync(ctx, list); err != nil {
		t.Fatal(err)
	}
	tasks, _, _ := unstructured.NestedSlice(getTemplate(t, d, "llm-1.0.0").Object, "spec", "tasks")
	manifest, _, _ := unstructured.NestedString(tasks[0].(map[string]interface{}), "manifest", "manifest")
	if !strings.Contains(manifest, "image: harbor.example:32443/kaas-catalog/docker.io/library/busybox:1.37") || !strings.Contains(manifest, "${HOME}") {
		t.Fatalf("manifest %q", manifest)
	}
}

// Without a registry, the images come from their own.
func TestSyncWithoutARegistry(t *testing.T) {
	d := dynamicClient()
	s := &Syncer{Apps: appsClient(t), Dynamic: d, Switches: requires.Set{requires.GPU: true}}
	if _, err := s.Sync(context.Background(), writeTemplates(t, llm)); err != nil {
		t.Fatal(err)
	}
	tasks, _, _ := unstructured.NestedSlice(getTemplate(t, d, "llm-1.0.0").Object, "spec", "tasks")
	manifest, _, _ := unstructured.NestedString(tasks[0].(map[string]interface{}), "manifest", "manifest")
	if !strings.Contains(manifest, "image: docker.io/library/busybox:1.37") {
		t.Fatalf("manifest %q", manifest)
	}
}

const routeOutsideADefault = `apiVersion: stacks.petasus.io/v1alpha1
kind: StackTemplate
metadata:
  name: petasus-route-1.0.0
spec:
  name: petasus-route
  version: 1.0.0
  state: Released
  tasks:
  - name: route
    manifest:
      project: route
      manifest: |
        apiVersion: gateway.networking.k8s.io/v1
        kind: HTTPRoute
        metadata: {name: web}
        spec:
          hostnames: ["web.${ROUTE_DOMAIN}"]
`

func TestSyncFailsOnAPlaceholderWithoutValueOutsideADefault(t *testing.T) {
	s := &Syncer{Apps: appsClient(t), Dynamic: dynamicClient()}
	if _, err := s.Sync(context.Background(), writeTemplates(t, routeOutsideADefault)); err == nil || !strings.Contains(err.Error(), "${ROUTE_DOMAIN}") {
		t.Fatalf("err = %v", err)
	}
}

func TestSyncTakesAlreadyExistsForSuccess(t *testing.T) {
	ctx := context.Background()
	d := dynamicClient(gateway("c1.example.org", false))
	// Another run makes it between this run's Get and Create.
	d.PrependReactor("create", "stacktemplates", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewAlreadyExists(StackTemplates.GroupResource(), "git-server-1.0.0")
	})
	s := &Syncer{Apps: appsClient(t, bothApps...), Dynamic: d}
	res, err := s.Sync(ctx, writeTemplates(t, gitServer))
	if err != nil {
		t.Fatal(err)
	}
	if res.Skipped["git-server-1.0.0"] != "another run made it a moment ago" {
		t.Fatalf("%+v", res)
	}
}

func TestSyncWithoutTheStackTemplateAPI(t *testing.T) {
	d := dynamicClient()
	d.PrependReactor("list", "stacktemplates", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(StackTemplates.GroupResource(), "")
	})
	s := &Syncer{Apps: appsClient(t, bothApps...), Dynamic: d}
	res, err := s.Sync(context.Background(), writeTemplates(t, gitServer))
	if err != nil {
		t.Fatal(err)
	}
	if res.Skipped["git-server-1.0.0"] != "no StackTemplate API" {
		t.Fatalf("%+v", res)
	}
}

func TestLoadRefusesWhatItCannotMake(t *testing.T) {
	cases := map[string]string{
		"a name that is not <name>-<version>": strings.Replace(gitServer, "name: git-server-1.0.0", "name: git-server", 1),
		"an unknown requirement":              strings.Replace(gitServer, "requires: shared-gateway", "requires: shared-gateways", 1),
		"another kind":                        strings.Replace(gitServer, "kind: StackTemplate", "kind: Stack", 1),
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "a.yaml"), []byte(doc), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(dir); err == nil {
				t.Fatal("loaded")
			}
		})
	}
}

func TestFillDropsOnlyTheDefaultsWithoutValue(t *testing.T) {
	list := writeTemplates(t, gitServer)
	out, err := Fill(list[0].Object, Values{RouteScheme: "http"})
	if err != nil {
		t.Fatal(err)
	}
	defaults := parameterDefaults(out)
	if _, ok := defaults["host"]; ok || defaults["scheme"] != "http" {
		t.Fatalf("defaults %v", defaults)
	}
	// The template it was read from is left as it was.
	if parameterDefaults(list[0].Object)["host"] != "git-server.${ROUTE_DOMAIN}" {
		t.Fatal("Fill changed its input")
	}
}

func TestFillDropsOnlyTheEnumValuesWithoutValue(t *testing.T) {
	doc := strings.Replace(gitServer, `enum: ["git-server.${ROUTE_DOMAIN}"]`, `enum: ["git-server.${ROUTE_DOMAIN}", git.example.org]`, 1)
	list := writeTemplates(t, doc)
	out, err := Fill(list[0].Object, Values{RouteScheme: "http"})
	if err != nil {
		t.Fatal(err)
	}
	if enum := parameterEnum(out, "host"); len(enum) != 1 || enum[0] != "git.example.org" {
		t.Fatalf("enum %v", enum)
	}
	if enum := parameterEnum(list[0].Object, "host"); len(enum) != 2 {
		t.Fatalf("Fill changed its input: %v", enum)
	}
}

// parameterEnum is the enum of the template's parameter name; nil without one.
func parameterEnum(obj *unstructured.Unstructured, name string) []interface{} {
	params, _, _ := unstructured.NestedSlice(obj.Object, "spec", "parameters")
	for _, p := range params {
		if m, _ := p.(map[string]interface{}); m["name"] == name {
			enum, _ := m["enum"].([]interface{})
			return enum
		}
	}
	return nil
}

const streaming = `apiVersion: stacks.petasus.io/v1alpha1
kind: StackTemplate
metadata:
  name: streaming-1.0.0
  annotations:
    catalog.petasus.io/requires: crd:kafkas.kafka.strimzi.io
    catalog.petasus.io/area: data
    catalog.petasus.io/icon: data:image/svg+xml;base64,PHN2Zy8+
spec:
  name: streaming
  version: 1.0.0
  state: Released
  tasks:
  - name: kafka
    manifest: {project: streaming, manifest: "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: a}\n"}
`

func TestSyncMakesATemplateOnceItsOperatorIsThere(t *testing.T) {
	ctx := context.Background()
	list := writeTemplates(t, streaming)
	d := dynamicClient()
	s := &Syncer{Apps: appsClient(t), Dynamic: d}
	res, err := s.Sync(ctx, list)
	if err != nil {
		t.Fatal(err)
	}
	if why := res.Skipped["streaming-1.0.0"]; !strings.Contains(why, "no kafkas.kafka.strimzi.io yet") {
		t.Fatalf("without the operator: %+v", res)
	}
	crd := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "apiextensions.k8s.io/v1", "kind": "CustomResourceDefinition",
		"metadata": map[string]interface{}{"name": "kafkas.kafka.strimzi.io"},
	}}
	if _, err := d.Resource(CRDs).Create(ctx, crd, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if res, err = s.Sync(ctx, list); err != nil || len(res.Made) != 1 {
		t.Fatalf("with the operator: %+v, %v", res, err)
	}
}

// A template the catalog made before gets the icon and the area of its file, and what it says of the backups; a user's
// of the name is left alone.
func TestSyncGivesATemplateItsIcon(t *testing.T) {
	ctx := context.Background()
	list := writeTemplates(t, streaming)
	says := []interface{}{map[string]interface{}{"name": "resources"}}
	if err := unstructured.SetNestedSlice(list[0].Object.Object, says, "spec", "backup"); err != nil {
		t.Fatal(err)
	}
	for _, builtin := range []bool{true, false} {
		d := dynamicClient()
		there := &unstructured.Unstructured{Object: map[string]interface{}{
			"apiVersion": "stacks.petasus.io/v1alpha1", "kind": "StackTemplate",
			"metadata": map[string]interface{}{"name": "streaming-1.0.0", "annotations": map[string]interface{}{"mine": "kept"}},
			"spec":     map[string]interface{}{"name": "streaming", "version": "1.0.0", "state": "Released", "displayName": "As released"},
		}}
		if builtin {
			there.SetLabels(map[string]string{LabelBuiltin: "true"})
		}
		if _, err := d.Resource(StackTemplates).Create(ctx, there, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		if _, err := (&Syncer{Apps: appsClient(t), Dynamic: d}).Sync(ctx, list); err != nil {
			t.Fatal(err)
		}
		got := getTemplate(t, d, "streaming-1.0.0")
		a := got.GetAnnotations()
		if name, _, _ := unstructured.NestedString(got.Object, "spec", "displayName"); name != "As released" || a["mine"] != "kept" {
			t.Errorf("built-in %v: changed more than the icon: %v", builtin, got.Object)
		}
		if has := a[constants.IconAnnotationKey] != "" && a[constants.AreaAnnotationKey] == "data"; has != builtin {
			t.Errorf("built-in %v: annotations %v", builtin, a)
		}
		if backup, _, _ := unstructured.NestedSlice(got.Object, "spec", "backup"); (len(backup) == 1) != builtin {
			t.Errorf("built-in %v: the backups %v", builtin, backup)
		}
	}
}

// A template the catalog made before gets the summaries, the paragraphs and the translations of its file, while its
// description has the words of the file: one that someone changed keeps its own, and gets no summary.
func TestSyncGivesATemplateItsTexts(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	list := writeTemplates(t, strings.NewReplacer("  annotations:\n", "  annotations:\n    catalog.petasus.io/summaries: '{\"en\":\"Events.\"}'\n",
		"  tasks:\n", "  description: \"Kafka.\\n\\nIt keeps events.\"\n  descriptions: {ko: \"Kafka입니다.\\n\\n이벤트를 둡니다.\"}\n  tasks:\n").Replace(streaming))
	for name, tc := range map[string]struct {
		has     string
		catalog bool
	}{
		"in one line": {"Kafka. It keeps events.", true},
		"someone's":   {"Ours, for the team.", false},
	} {
		d := dynamicClient()
		there := &unstructured.Unstructured{Object: map[string]interface{}{
			"apiVersion": "stacks.petasus.io/v1alpha1", "kind": "StackTemplate",
			"metadata": map[string]interface{}{"name": "streaming-1.0.0", "labels": map[string]interface{}{LabelBuiltin: "true"}},
			"spec":     map[string]interface{}{"name": "streaming", "version": "1.0.0", "state": "Released", "description": tc.has, "descriptions": map[string]interface{}{"ko": "옛 설명"}},
		}}
		if _, err := d.Resource(StackTemplates).Create(ctx, there, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		if _, err := (&Syncer{Apps: appsClient(t), Dynamic: d}).Sync(ctx, list); err != nil {
			t.Fatal(err)
		}
		got := getTemplate(t, d, "streaming-1.0.0")
		description, _, _ := unstructured.NestedString(got.Object, "spec", "description")
		korean, _, _ := unstructured.NestedString(got.Object, "spec", "descriptions", "ko")
		summaries := got.GetAnnotations()[constants.SummariesAnnotationKey]
		want, wantKorean, wantSummaries := tc.has, "옛 설명", ""
		if tc.catalog {
			want, wantKorean, wantSummaries = "Kafka.\n\nIt keeps events.", "Kafka입니다.\n\n이벤트를 둡니다.", `{"en":"Events."}`
		}
		if description != want || korean != wantKorean || summaries != wantSummaries {
			t.Errorf("%s: %q, %q, %q", name, description, korean, summaries)
		}
	}
}

// The stack controller parses a manifest before it renders it, so the catalog's checks do too.
func TestRenderManifestRendersEachStringOnItsOwn(t *testing.T) {
	d := Data{Values: map[string]interface{}{"replicas": int64(3), "name": "a: b"}}
	got, err := RenderManifest(`# Two objects.
kind: Deployment
metadata: {name: x}
spec: {replicas: "{{ .Values.replicas }}"}
---
kind: ConfigMap
metadata: {name: b}
data: {text: "{{ .Values.name }}, {{ .Values.replicas }}"}
`, d)
	if err != nil {
		t.Fatal(err)
	}
	want := `---
kind: Deployment
metadata:
  name: x
spec:
  replicas: 3
---
data:
  text: 'a: b, 3'
kind: ConfigMap
metadata:
  name: b
`
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if _, err := RenderManifest("kind: ConfigMap\n{{- if .Values.name }}\ndata: {a: b}\n{{- end }}\n", d); err == nil {
		t.Fatal("a block around lines of YAML is taken, which the stack controller refuses")
	}
}
