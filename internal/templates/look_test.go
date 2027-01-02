package templates

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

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
