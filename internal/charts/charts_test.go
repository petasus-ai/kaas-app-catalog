package charts

import (
	"reflect"
	"strings"
	"testing"

	"helm.sh/helm/v3/pkg/chart"
)

func TestBitnamiFindsTheBundledChartsAtAnyDepth(t *testing.T) {
	gitea := &chart.Chart{Metadata: &chart.Metadata{Name: "gitea", Version: "12.7.0", APIVersion: "v2"}}
	parent := &chart.Chart{Metadata: &chart.Metadata{Name: "gitea", Version: "1.0.0", APIVersion: "v2"}}
	parent.AddDependency(gitea)
	if found := Bitnami(parent); len(found) != 0 {
		t.Fatalf("a clean chart: %v", found)
	}

	pg := &chart.Chart{Metadata: &chart.Metadata{Name: "postgresql", Version: "16.7.27", APIVersion: "v2", Sources: []string{"https://github.com/bitnami/charts"}}}
	gitea.AddDependency(pg)
	gitea.Metadata.Dependencies = []*chart.Dependency{{Name: "postgresql", Repository: "oci://registry-1.docker.io/bitnamicharts"}}
	found := Bitnami(parent)
	want := []string{
		"gitea/charts/gitea: depends on postgresql from oci://registry-1.docker.io/bitnamicharts",
		"gitea/charts/gitea: the subchart postgresql",
		"gitea/charts/gitea/charts/postgresql: names https://github.com/bitnami/charts",
	}
	if !reflect.DeepEqual(found, want) {
		t.Fatalf("found\n%s\nwant\n%s", strings.Join(found, "\n"), strings.Join(want, "\n"))
	}
}

func TestImagesReadsEveryPodTemplate(t *testing.T) {
	container := func(img string) map[string]interface{} { return map[string]interface{}{"name": "c", "image": img} }
	pod := func(images ...string) map[string]interface{} {
		cs := []interface{}{}
		for _, i := range images {
			cs = append(cs, container(i))
		}
		return map[string]interface{}{"initContainers": []interface{}{container("init:1")}, "containers": cs}
	}
	objs := []Object{
		{"kind": "Deployment", "spec": map[string]interface{}{"template": map[string]interface{}{"spec": pod("a:1", "b:1")}}},
		{"kind": "StatefulSet", "spec": map[string]interface{}{"template": map[string]interface{}{"spec": pod("a:1")}}},
		{"kind": "CronJob", "spec": map[string]interface{}{"jobTemplate": map[string]interface{}{"spec": map[string]interface{}{"template": map[string]interface{}{"spec": pod("c:1")}}}}},
		{"kind": "Pod", "spec": pod("d:1")},
		{"kind": "ConfigMap", "data": map[string]interface{}{"image": "not:an-image"}},
	}
	got := Images(objs)
	want := []string{"a:1", "b:1", "c:1", "d:1", "init:1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRenderPutsObjectsInTheReleasesProject(t *testing.T) {
	c := &chart.Chart{Metadata: &chart.Metadata{Name: "app", Version: "1.0.0", APIVersion: "v2"}, Templates: []*chart.File{
		{Name: "templates/a.yaml", Data: []byte("kind: Service\nmetadata: {name: a}\n---\nkind: Service\nmetadata: {name: b, namespace: other}\n")},
	}}
	objs, err := Render(c, "app", "p", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(objs) != 2 || objs[0].Namespace() != "p" || objs[1].Namespace() != "other" {
		t.Fatalf("got %v", objs)
	}
}

func TestParseManifestPutsObjectsInTheProject(t *testing.T) {
	objs, err := ParseManifest("apiVersion: v1\nkind: ConfigMap\nmetadata: {name: a}\n---\napiVersion: v1\nkind: ConfigMap\nmetadata: {name: b, namespace: other}\n", "p")
	if err != nil {
		t.Fatal(err)
	}
	if len(objs) != 2 || objs[0].Namespace() != "p" || objs[1].Namespace() != "other" {
		t.Fatalf("%v", objs)
	}
}

// A subchart of the catalog's own may have the name of one of Bitnami's.
func TestBitnamiLeavesTheCatalogsOwnCharts(t *testing.T) {
	parent := &chart.Chart{Metadata: &chart.Metadata{Name: "dify", Version: "1.0.0", APIVersion: "v2"}}
	parent.AddDependency(&chart.Chart{Metadata: &chart.Metadata{Name: "postgresql", Version: "1.0.0", APIVersion: "v2", Sources: []string{Repository}}})
	if found := Bitnami(parent); len(found) != 0 {
		t.Fatalf("found %v", found)
	}
	parent.AddDependency(&chart.Chart{Metadata: &chart.Metadata{Name: "redis", Version: "1.0.0", APIVersion: "v2"}})
	if found := Bitnami(parent); len(found) != 1 {
		t.Fatalf("found %v, want redis", found)
	}
}

func TestNamedFindsTheImagesAnOperatorStarts(t *testing.T) {
	digest := "@sha256:" + strings.Repeat("a", 64)
	objs := []Object{
		{"kind": "Deployment", "spec": map[string]interface{}{"template": map[string]interface{}{"spec": map[string]interface{}{
			"containers": []interface{}{map[string]interface{}{
				"image": "quay.io/x/operator:1",
				"args":  []interface{}{"--runner=ghcr.io/x/runner:2.0", "--url=https://example.org/x:1", "quay.io/x/operator:1"},
				"env":   []interface{}{map[string]interface{}{"name": "KAFKA", "value": "4.1.0=quay.io/x/kafka:1-kafka-4.1.0\n4.2.0=quay.io/x/kafka:1-kafka-4.2.0"}},
			}},
		}}}},
		{"kind": "ConfigMap", "data": map[string]interface{}{"config": "image: \"docker.io/library/busybox:1.37\"\nother: registry.example:5000/a/b" + digest + "\nplain: busybox:1"}},
		{"kind": "Cluster", "spec": map[string]interface{}{"imageName": "ghcr.io/x/postgres:18", "description": "such as ghcr.io/x/no:1"}},
		{"kind": "CustomResourceDefinition", "spec": map[string]interface{}{"text": "as ghcr.io/x/example:1"}},
	}
	want := []string{"docker.io/library/busybox:1.37", "ghcr.io/x/runner:2.0", "quay.io/x/kafka:1-kafka-4.1.0", "quay.io/x/kafka:1-kafka-4.2.0", "registry.example:5000/a/b" + digest}
	if got := Named(objs, "ghcr.io/x/postgres:18"); !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
