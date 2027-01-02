//go:build integration

package integration

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/petasus-ai/kaas-catalog/internal/apis/application/v1alpha1"
	"github.com/petasus-ai/kaas-catalog/internal/constants"
	"github.com/petasus-ai/kaas-catalog/internal/contract"
	"github.com/petasus-ai/kaas-catalog/internal/feed"
	"github.com/petasus-ai/kaas-catalog/internal/importer"
	"github.com/petasus-ai/kaas-catalog/internal/level"
	"github.com/petasus-ai/kaas-catalog/internal/lock"
	"github.com/petasus-ai/kaas-catalog/internal/publish"
	"github.com/petasus-ai/kaas-catalog/internal/record"
	"github.com/petasus-ai/kaas-catalog/internal/templates"
	"github.com/petasus-ai/kaas-catalog/internal/update"
)

// record is the catalog's, as the administrator sees it.
func (c *cluster) record() *record.Store {
	return &record.Store{Client: c.admin, Namespace: namespace, Name: "kaas-catalog-update"}
}

// account adds the service account to the API server.
func (c *cluster) account(t *testing.T, sa string) *envtest.AuthenticatedUser {
	t.Helper()
	user, err := c.env.AddUser(envtest.User{
		Name:   "system:serviceaccount:" + namespace + ":" + sa,
		Groups: []string{"system:serviceaccounts", "system:serviceaccounts:" + namespace, "system:authenticated"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return user
}

func (c *cluster) systemWorkspace(t *testing.T) {
	t.Helper()
	ws := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "tenant.kubesphere.io/v1alpha1", "kind": "Workspace",
		"metadata": map[string]interface{}{"name": constants.SystemWorkspace},
		"spec":     map[string]interface{}{"manager": "admin"},
	}}
	if _, err := c.dyn.Resource(contract.Workspaces).Create(context.Background(), ws, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
}

// The look for updates, as its account, in a cluster without an import before: the whole catalog comes from what the repository
// publishes, and the API server takes every template as it is published.
func TestTheLookForUpdatesOnAKaaSCluster(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c := start(t)
	c.namespaces(t, namespace, templates.GatewayNamespace)
	c.installRBAC(t)
	c.systemWorkspace(t)
	if _, err := c.dyn.Resource(templates.Gateways).Namespace(templates.GatewayNamespace).Create(ctx, gateway(), metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	// What is published.
	public, private, err := feed.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := feed.ParseKeys(public)
	if err != nil {
		t.Fatal(err)
	}
	key, err := feed.ParsePrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	site := t.TempDir()
	server := httptest.NewServer(http.FileServer(http.Dir(site)))
	t.Cleanup(server.Close)
	now := time.Now()
	b := &publish.Builder{Root: root, Out: site, Address: server.URL, Commit: "0123456789abcdef", CommitTime: now, Now: now, Key: key}
	if _, err := b.Build(ctx); err != nil {
		t.Fatal(err)
	}

	user := c.account(t, "kaas-catalog-import")
	importC, importD := c.as(t, "kaas-catalog-import")
	configPath, secretPath, _ := store(t)
	checker := &contract.Checker{Client: importC, Dynamic: importD, ConfigPath: configPath, SecretPath: secretPath}
	look := func() error {
		t.Helper()
		published, err := feed.NewClient(server.URL, keys)
		if err != nil {
			return err
		}
		rec := &record.Store{Client: importC, Namespace: namespace, Name: "kaas-catalog-update"}
		im := &importer.Importer{Client: importC}
		u := &update.Updater{
			Feed: published, URL: server.URL, Level: level.Full, Version: "test", Record: rec, Importer: im,
			Syncer: &templates.Syncer{Apps: importC, Dynamic: importD, Record: rec, Wait: 30 * time.Second, Poll: 200 * time.Millisecond},
			Ready:  func(ctx context.Context) (err error) { im.Store, err = checker.Check(ctx); return err },
			Hold: func(ctx context.Context, f func(context.Context) error) error {
				return lock.Hold(ctx, rest.CopyConfig(user.Config()), namespace, "kaas-catalog", time.Minute, f)
			},
		}
		return u.Run(ctx)
	}

	// The App Store copies the apps while the look waits for them.
	copied, stop := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(copied)
		for {
			select {
			case <-stop:
				return
			case <-time.After(time.Second):
				c.copyIntoStore(t)
			}
		}
	}()
	err = look()
	close(stop)
	<-copied
	if err != nil {
		t.Fatal(err)
	}
	versions := &v1alpha1.HelmApplicationVersionList{}
	if err := c.admin.List(ctx, versions); err != nil {
		t.Fatal(err)
	}
	// Without the GPU switch.
	if want := len(catalogCharts(t, nil)); len(versions.Items) != want {
		t.Errorf("%d versions, want %d", len(versions.Items), want)
	}
	rec, err := c.record().Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rec.LastError != "" || rec.Applied == nil || rec.Templates["git-server"] == "" {
		t.Errorf("the record: %+v", rec)
	}
	for name, why := range rec.Skipped {
		// The operators are not there.
		if !strings.Contains(why, "install the operator") {
			t.Errorf("%s: %s", name, why)
		}
	}
	made, err := c.dyn.Resource(templates.StackTemplates).List(ctx, metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(made.Items) != len(rec.Templates) || len(made.Items)+len(rec.Skipped) < 20 {
		t.Errorf("%d templates made, %d in the record, %d skipped", len(made.Items), len(rec.Templates), len(rec.Skipped))
	}

	// Another look changes nothing.
	before := map[string]string{}
	for _, t := range made.Items {
		before[t.GetName()] = t.GetResourceVersion()
	}
	if err := look(); err != nil {
		t.Fatal(err)
	}
	if made, err = c.dyn.Resource(templates.StackTemplates).List(ctx, metav1.ListOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, o := range made.Items {
		if before[o.GetName()] != o.GetResourceVersion() {
			t.Errorf("the second look changed %s", o.GetName())
		}
	}

	// A template of a later catalog has a field that this console does not know.
	later := made.Items[slices.IndexFunc(made.Items, func(o unstructured.Unstructured) bool { return o.GetName() == template })]
	spec, _, _ := unstructured.NestedMap(later.Object, "spec")
	spec["name"], spec["version"], spec["later"] = "later", "1.0.0", "x"
	obj := &unstructured.Unstructured{Object: map[string]interface{}{"apiVersion": "stacks.petasus.io/v1alpha1", "kind": "StackTemplate",
		"metadata": map[string]interface{}{"name": "later-1.0.0"}, "spec": spec}}
	syncer := &templates.Syncer{Apps: importC, Dynamic: importD, Published: true}
	tpl := &templates.Template{Object: obj}
	res, err := syncer.Sync(ctx, []*templates.Template{tpl})
	if err != nil || !strings.Contains(res.Skipped["later-1.0.0"], "later") || len(res.Made) != 0 {
		t.Errorf("a field that the console does not know: %+v, %v", res, err)
	}

	// The account may take a template and a version back.
	there, err := syncer.Look(ctx)
	if err != nil {
		t.Fatal(err)
	}
	name, version, _ := strings.Cut(template, "-server-")
	if did, err := syncer.Withdraw(ctx, there, name+"-server", version); err != nil || !did {
		t.Errorf("withdraw %s: %t, %v", template, did, err)
	}
	im := &importer.Importer{Client: importC}
	if did, err := im.Withdraw(ctx, "gitea", rec.Charts["gitea"], "a test"); err != nil || !did {
		t.Errorf("withdraw gitea %s: %t, %v", rec.Charts["gitea"], did, err)
	}

	// It may not write another ConfigMap, nor read one.
	if err := importC.Get(ctx, client.ObjectKey{Namespace: namespace, Name: "kubesphere-config"}, &corev1.ConfigMap{}); !apierrors.IsForbidden(err) {
		t.Errorf("the account reads another ConfigMap: %v", err)
	}
}

// Only one has the lock, and it is free again after.
func TestTheLock(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c := start(t)
	c.namespaces(t, namespace)
	c.installRBAC(t)
	cfg := c.account(t, "kaas-catalog-import").Config()
	hold := func(wait time.Duration, f func(context.Context) error) error {
		return lock.Hold(ctx, cfg, namespace, "kaas-catalog", wait, f)
	}
	has, leave, first := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		first <- hold(10*time.Second, func(context.Context) error {
			close(has)
			<-leave
			return errors.New("of the first")
		})
	}()
	<-has
	if err := hold(3*time.Second, func(context.Context) error { t.Error("two have the lock"); return nil }); !errors.Is(err, lock.ErrBusy) {
		t.Errorf("the second: %v", err)
	}
	close(leave)
	if err := <-first; err == nil || err.Error() != "of the first" {
		t.Errorf("the first: %v", err)
	}
	ran := false
	if err := hold(10*time.Second, func(context.Context) error { ran = true; return nil }); err != nil || !ran {
		t.Errorf("the third: %t, %v", ran, err)
	}
}

// The binary with the arguments that the chart gives it: an address that nobody answers at, and the administrator's settings.
func TestTheUpdateCommand(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c := start(t)
	c.namespaces(t, namespace)
	c.installRBAC(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "kaas-catalog")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/kaas-catalog").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	data, err := c.account(t, "kaas-catalog-import").KubeConfig()
	if err != nil {
		t.Fatal(err)
	}
	kubeconfig := filepath.Join(dir, "kubeconfig")
	if err := os.WriteFile(kubeconfig, data, 0o600); err != nil {
		t.Fatal(err)
	}
	const nobody = "http://127.0.0.1:1"
	args := chartArgs(t, map[string]interface{}{"updates": map[string]interface{}{"url": nobody, "delay": "1s"}})["kaas-catalog-update/update"]
	run := func() (string, error) {
		out, err := exec.Command(bin, append(slices.Clone(args), "--kubeconfig", kubeconfig)...).CombinedOutput()
		return string(out), err
	}

	if out, err := run(); err != nil {
		t.Errorf("nobody answers, which is no failure: %v\n%s", err, out)
	}
	rec, err := c.record().Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rec.LastCheck == nil || rec.LastError == "" || rec.URL != nobody {
		t.Errorf("the record: %+v", rec)
	}

	settings := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: "kaas-catalog-update-settings"}, Data: map[string]string{"url": "http://catalog.example"}}
	if err := c.admin.Create(ctx, settings); err != nil {
		t.Fatal(err)
	}
	if out, err := run(); err == nil || !strings.Contains(out, "not an https address") {
		t.Errorf("an address without TLS: %v\n%s", err, out)
	}
	if rec, err = c.record().Load(ctx); err != nil || !strings.Contains(rec.LastError, "not an https address") {
		t.Errorf("the record: %+v, %v", rec, err)
	}
	settings.Data["enabled"] = "false"
	if err := c.admin.Update(ctx, settings); err != nil {
		t.Fatal(err)
	}
	if out, err := run(); err != nil || !strings.Contains(out, "the updates are off") {
		t.Errorf("turned off: %v\n%s", err, out)
	}
}
