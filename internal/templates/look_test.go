package templates

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/petasus-ai/kaas-catalog/internal/apis/application/v1alpha1"
	"github.com/petasus-ai/kaas-catalog/internal/record"
)

func builtinTemplate(name, version, state string) unstructured.Unstructured {
	return unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "stacks.petasus.io/v1alpha1", "kind": "StackTemplate",
		"metadata": map[string]interface{}{"name": name + "-" + version, "labels": map[string]interface{}{LabelBuiltin: "true"}},
		"spec":     map[string]interface{}{"name": name, "version": version, "state": state},
	}}
}

// The templates are read to their end, in parts: each has all its manifests.
func TestLookReadsEveryPage(t *testing.T) {
	t.Parallel()
	pages := [][]unstructured.Unstructured{
		{builtinTemplate("shop", "1.0.0", "Suspended")}, {builtinTemplate("shop", "1.0.1", "Suspended"), builtinTemplate("wiki", "1.0.0", "Released")},
	}
	d := dynamicClient()
	n := 0
	d.PrependReactor("list", "stacktemplates", func(action k8stesting.Action) (bool, runtime.Object, error) {
		list := &unstructured.UnstructuredList{Object: map[string]interface{}{"apiVersion": "stacks.petasus.io/v1alpha1", "kind": "StackTemplateList"}, Items: pages[n]}
		if n++; n < len(pages) {
			list.SetContinue("more")
		}
		return true, list, nil
	})
	there, err := (&Syncer{Dynamic: d}).Look(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, version string
		want          record.Step
	}{
		{"shop", "1.0.1", record.Refresh}, {"shop", "1.0.2", record.Leave}, {"wiki", "1.0.1", record.Make}, {"blog", "1.0.0", record.Make},
	} {
		if got, why := there.Wants(tc.name, tc.version); got != tc.want {
			t.Errorf("%s %s: %v %q, want %v", tc.name, tc.version, got, why, tc.want)
		}
	}
	if n != len(pages) {
		t.Errorf("%d pages", n)
	}
}

// sync-templates of the image makes no template that somebody took away, and none older than what is there.
func TestSyncLeavesWhatWasTakenAway(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dynamicClient()
	newer := builtinTemplate("streaming", "1.0.1", "Released")
	if _, err := d.Resource(StackTemplates).Create(ctx, &newer, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	res, err := (&Syncer{Apps: appsClient(t), Dynamic: d}).Sync(ctx, writeTemplates(t, streaming))
	if err != nil || len(res.Made) != 0 || res.Skipped["streaming-1.0.0"] == "" {
		t.Errorf("%+v, %v", res, err)
	}
}

// The client of a cluster refuses a request that it would have to send after the deadline of its context, with an error of its
// own. That is the end of the wait, and the templates that lack nothing are made.
func TestTheEndOfTheWaitIsNoFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	lists := 0
	// The catalog's apps, without the store copies yet.
	coming := slices.Concat(catalogApp("app-pg", "postgresql", "1.0.0"), catalogApp("app-gitea", "gitea", "1.0.0"))
	apps := interceptor.NewClient(appsClient(t, coming...).(client.WithWatch), interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			lists++
			if _, ok := ctx.Deadline(); ok {
				return errors.New("client rate limiter Wait returned an error: rate: Wait(n=1) would exceed context deadline")
			}
			return c.List(ctx, list, opts...)
		}})
	other := strings.NewReplacer("git-server", "waits", "catalog.petasus.io/requires: shared-gateway", "mine: x").Replace(gitServer)
	list := writeTemplates(t, other, strings.ReplaceAll(llm, "catalog.petasus.io/requires: gpu", "mine: x"))
	res, err := (&Syncer{Apps: apps, Dynamic: dynamicClient(), Wait: 50 * time.Millisecond, Poll: 10 * time.Millisecond}).Sync(ctx, list)
	if err != nil || len(res.Made) != 1 || res.Skipped["waits-1.0.0"] == "" || lists < 4 {
		t.Errorf("%+v, %v, %d lists", res, err, lists)
	}

	// An app that is not on its way, as one that an administrator suspended, is not waited for.
	began := time.Now()
	s := &Syncer{Apps: appsClient(t, catalogApp("app-pg", "postgresql", "2.0.0")...), Dynamic: dynamicClient(), Wait: time.Minute, Poll: 10 * time.Millisecond}
	if res, err := s.Sync(ctx, list); err != nil || len(res.Made) != 1 || time.Since(began) > 30*time.Second {
		t.Errorf("%+v, %v, after %s", res, err, time.Since(began))
	}
}

// catalogApp is an app of the catalog's with an active version, without its store copy.
func catalogApp(id, name, version string) []client.Object {
	objs := storeApp(id, name, version, v1alpha1.StateActive)
	objs[0].SetName(id)
	return objs
}
