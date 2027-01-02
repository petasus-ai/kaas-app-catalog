package importer

import (
	"context"
	"strconv"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/petasus-ai/kaas-catalog/internal/apis/application/v1alpha1"
	"github.com/petasus-ai/kaas-catalog/internal/constants"
	"github.com/petasus-ai/kaas-catalog/internal/record"
)

func appOf(id, chart string) *v1alpha1.HelmApplication {
	return &v1alpha1.HelmApplication{
		ObjectMeta: metav1.ObjectMeta{Name: id, Labels: map[string]string{BuiltinKey: "true", constants.CatalogChartLabelKey: chart}},
		Spec:       v1alpha1.HelmApplicationSpec{Name: chart},
	}
}

func versionOf(id, app, chart, version string, states ...string) *v1alpha1.HelmApplicationVersion {
	v := &v1alpha1.HelmApplicationVersion{
		ObjectMeta: metav1.ObjectMeta{Name: id, Labels: map[string]string{constants.ChartApplicationIdLabelKey: app}},
		Spec:       v1alpha1.HelmApplicationVersionSpec{Metadata: &v1alpha1.Metadata{Name: chart, Version: version}, DataKey: id},
	}
	for _, s := range states {
		v.Status.State = s
		v.Status.Audit = append(v.Status.Audit, v1alpha1.Audit{State: s})
	}
	return v
}

// The App Store is read to its end, however many parts the server gives it in.
func TestLookReadsEveryPage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	c := fake.NewClientBuilder().WithScheme(newScheme(t)).WithObjects(
		appOf("app-a", "a"), appOf("app-b", "b"), appOf("app-c", "c"),
		versionOf("v-1", "app-a", "a", "1.0.0", v1alpha1.StateActive), versionOf("v-2", "app-a", "a", "1.0.1", v1alpha1.StateActive),
		versionOf("v-3", "app-c", "c", "1.0.0", v1alpha1.StateActive), versionOf("v-4", "app-users", "a", "9.0.0", v1alpha1.StateActive),
	).WithInterceptorFuncs(interceptor.Funcs{List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
		options := (&client.ListOptions{}).ApplyOptions(opts)
		if options.Limit == 0 {
			t.Errorf("%T is read whole", list)
		}
		if err := c.List(ctx, list, opts...); err != nil {
			return err
		}
		// One at a time.
		at, _ := strconv.Atoi(options.Continue)
		next := ""
		switch l := list.(type) {
		case *v1alpha1.HelmApplicationList:
			if at+1 < len(l.Items) {
				next = strconv.Itoa(at + 1)
			}
			l.Items = l.Items[at : at+1]
		case *v1alpha1.HelmApplicationVersionList:
			if at+1 < len(l.Items) {
				next = strconv.Itoa(at + 1)
			}
			l.Items = l.Items[at : at+1]
		}
		list.SetContinue(next)
		return nil
	}}).Build()
	im := &Importer{Client: c}
	there, err := im.look(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(there.apps) != 3 || len(there.of("a")) != 2 || len(there.of("b")) != 0 || len(there.of("c")) != 1 {
		t.Errorf("%d apps, versions %v", len(there.apps), there.versions)
	}
}

func TestWantsTellsAHalfMadeVersionFromASuspendedOne(t *testing.T) {
	t.Parallel()
	im := &Importer{Client: newClient(t,
		appOf("app-a", "a"), versionOf("v-1", "app-a", "a", "1.0.0", v1alpha1.StateActive, v1alpha1.StateSuspended),
		appOf("app-b", "b"), versionOf("v-2", "app-b", "b", "1.0.0"),
	)}
	for _, tc := range []struct {
		chart, version string
		want           record.Step
	}{
		// Suspended by an administrator: it stays so, and nothing newer comes.
		{"a", "1.0.0", record.Refresh},
		{"a", "1.0.1", record.Leave},
		// An import that stopped before it was active: it is finished.
		{"b", "1.0.0", record.Make},
		{"c", "1.0.0", record.Make},
	} {
		if got, why, err := im.Wants(context.Background(), tc.chart, tc.version); err != nil || got != tc.want {
			t.Errorf("%s %s: %v %q %v, want %v", tc.chart, tc.version, got, why, err, tc.want)
		}
	}
}

// An import never offers again what an administrator suspended.
func TestImportLeavesASuspendedVersionSo(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	writeChart(t, dir, "a", "1.0.0", nil)
	c := newClient(t, appOf("app-a", "a"), versionOf("v-1", "app-a", "a", "1.0.0", v1alpha1.StateActive, v1alpha1.StateSuspended))
	if err := (&Importer{Client: c, Store: &memStore{}, Config: testConfig}).ImportDir(ctx, dir); err != nil {
		t.Fatal(err)
	}
	got := &v1alpha1.HelmApplicationVersion{}
	if err := c.Get(ctx, client.ObjectKey{Name: "v-1"}, got); err != nil || got.State() != v1alpha1.StateSuspended {
		t.Errorf("%s, %v", got.State(), err)
	}
}
