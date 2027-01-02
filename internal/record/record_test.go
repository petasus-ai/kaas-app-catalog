package record

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func TestDecide(t *testing.T) {
	t.Parallel()
	offered := func(v string) Version { return Version{Version: v, Offered: true} }
	retired := func(v string) Version { return Version{Version: v, Retired: true} }
	for name, tc := range map[string]struct {
		version  string
		there    []Version
		recorded string
		want     Step
	}{
		"a new app":                          {"1.0.0", nil, "", Make},
		"a newer version":                    {"1.0.10", []Version{offered("1.0.9")}, "1.0.9", Make},
		"before there was a record":          {"1.0.1", []Version{offered("1.0.0")}, "", Make},
		"it is there":                        {"1.0.1", []Version{offered("1.0.0"), offered("1.0.1")}, "1.0.1", Refresh},
		"it is there, suspended":             {"1.0.1", []Version{offered("1.0.0"), retired("1.0.1")}, "1.0.1", Refresh},
		"an older image":                     {"1.0.0", []Version{offered("1.0.1")}, "1.0.1", Leave},
		"an older image that has it":         {"1.0.0", []Version{offered("1.0.0"), offered("1.0.1")}, "1.0.1", Leave},
		"the app was deleted":                {"1.0.2", nil, "1.0.1", Leave},
		"the version was deleted":            {"1.0.1", []Version{offered("1.0.0")}, "1.0.1", Leave},
		"all versions are suspended":         {"1.0.2", []Version{retired("1.0.0"), retired("1.0.1")}, "1.0.1", Leave},
		"one of them is suspended":           {"1.0.2", []Version{offered("1.0.0"), retired("1.0.1")}, "1.0.1", Make},
		"the catalog withdrew all it had":    {"1.0.2", []Version{{Version: "1.0.1"}}, "1.0.1", Make},
		"a version that is none is no bound": {"1.0.0", []Version{offered("mine")}, "", Make},
	} {
		got, why := Decide(tc.version, tc.there, tc.recorded)
		if got != tc.want || (why != "") != (got == Leave) {
			t.Errorf("%s: %v %q, want %v", name, got, why, tc.want)
		}
	}
}

func TestHighestAndRaise(t *testing.T) {
	t.Parallel()
	if got := Highest("1.0.9", "", "1.0.10", "x", "1.0.10-rc.1"); got != "1.0.10" {
		t.Error(got)
	}
	var m map[string]string
	for _, v := range []string{"", "1.0.9", "1.0.10", "1.0.2"} {
		Raise(&m, "a", v)
	}
	if m["a"] != "1.0.10" || len(m) != 1 {
		t.Error(m)
	}
}

func TestTheRecordKeepsTheNewestAdditions(t *testing.T) {
	t.Parallel()
	r := &Record{}
	for i := range keep + 5 {
		r.Add(Added{Kind: Chart, Name: "a", Version: fmt.Sprintf("1.0.%d", i)})
	}
	if len(r.Added) != keep || r.Added[0].Version != fmt.Sprintf("1.0.%d", keep+4) {
		t.Errorf("%d, first %s", len(r.Added), r.Added[0].Version)
	}
	r.Withdraw("x")
	r.Withdraw("x")
	if !slices.Equal(r.Withdrawn, []string{"x"}) {
		t.Error(r.Withdrawn)
	}
}

func TestStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	// Another program writes first, once.
	conflicts := 1
	c := fake.NewClientBuilder().WithObjects(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "state"}}).
		WithInterceptorFuncs(interceptor.Funcs{Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if conflicts > 0 {
				conflicts--
				return apierrors.NewConflict(schema.GroupResource{Resource: "configmaps"}, obj.GetName(), nil)
			}
			return c.Update(ctx, obj, opts...)
		}}).Build()
	s := &Store{Client: c, Namespace: "ns", Name: "state"}
	if r, err := s.Load(ctx); err != nil || r.Applied != nil {
		t.Fatalf("%+v, %v", r, err)
	}
	now := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := s.Update(ctx, func(r *Record) { r.Applied = &now; Raise(&r.Charts, "a", "1.0.0") }); err != nil {
		t.Fatal(err)
	}
	r, err := s.Load(ctx)
	if err != nil || r.Applied == nil || !r.Applied.Equal(now) || r.Charts["a"] != "1.0.0" {
		t.Fatalf("%+v, %v", r, err)
	}

	// Without a store, or when somebody deleted the ConfigMap, nothing is remembered, and nothing stops.
	for name, s := range map[string]*Store{"none": nil, "deleted": {Client: c, Namespace: "ns", Name: "other"}} {
		if err := s.Update(ctx, func(r *Record) { r.LastError = "x" }); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if r, err := s.Load(ctx); err != nil || r.LastError != "" {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}

	// One that cannot be read does not become an empty one, which would bring back what was deleted.
	bad := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "bad"}, Data: map[string]string{Key: "{"}}
	if err := c.Create(ctx, bad); err != nil {
		t.Fatal(err)
	}
	s = &Store{Client: c, Namespace: "ns", Name: "bad"}
	if _, err := s.Load(ctx); err == nil {
		t.Error("a broken record was read")
	}
	if err := s.Update(ctx, func(*Record) {}); err == nil {
		t.Error("a broken record was written over")
	}
}
