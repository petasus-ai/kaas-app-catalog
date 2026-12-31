package catalog

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
)

// renderValkey renders the chart valkey or valkey-cluster as the release v in the project p.
func renderValkey(t *testing.T, name, text string) ([]charts.Object, error) {
	t.Helper()
	ch := load(t).Charts[name]
	if ch == nil {
		t.Fatal("no chart " + name)
	}
	return charts.Render(ch, "v", "p", parse(t, text))
}

// What three servers have and one has not.
var threeAlone = []string{"ConfigMap v-proxy", "ConfigMap v-scripts", "Deployment v-proxy", "PodDisruptionBudget v", "PodDisruptionBudget v-proxy", "Service v-0", "Service v-1", "Service v-2"}

func TestValkeyClusterReplicas(t *testing.T) {
	t.Parallel()
	// A number that comes from a stack's parameter may be a text.
	for text, want := range map[string]struct {
		servers    int
		containers string
	}{
		"":              {3, "valkey sentinel metrics"},
		"replicas: '3'": {3, "valkey sentinel metrics"},
		"replicas: 1":   {1, "valkey metrics"},
		"replicas: '1'": {1, "valkey metrics"},
	} {
		objs, err := renderValkey(t, "valkey-cluster", text)
		if err != nil {
			t.Errorf("%q: %v", text, err)
			continue
		}
		set := one(t, objs, "StatefulSet")
		if got := fmt.Sprint(at(t, set, "spec", "replicas")); got != fmt.Sprint(want.servers) {
			t.Errorf("%q: %s servers, want %d", text, got, want.servers)
		}
		var names []string
		for _, c := range at(t, set, "spec", "template", "spec", "containers").([]interface{}) {
			names = append(names, at(t, c, "name").(string))
		}
		if got := strings.Join(names, " "); got != want.containers {
			t.Errorf("%q: containers %s, want %s", text, got, want.containers)
		}
		for _, other := range threeAlone {
			kind, name, _ := strings.Cut(other, " ")
			has := named(objs, kind, name) != nil
			if wants := want.servers == 3; has != wants {
				t.Errorf("%q: %s is there: %v, want %v", text, other, has, wants)
			}
		}
		// Programs reach the proxies, or the one server.
		to := labels(at(t, named(objs, "Service", "v"), "spec", "selector"))
		if proxied := to["app.kubernetes.io/name"] == "valkey-proxy"; proxied != (want.servers == 3) {
			t.Errorf("%q: the address leads to %v", text, to)
		}
	}
	for _, text := range []string{"replicas: 2", "replicas: 5", "replicas: 0"} {
		if _, err := renderValkey(t, "valkey-cluster", text); err == nil || !strings.Contains(err.Error(), "it can be 1 or 3") {
			t.Errorf("%s: %v", text, err)
		}
	}
}

// A release of the app valkey becomes one of valkey-cluster in place, as the stack llm-gateway does it.
// Kubernetes refuses a change of these fields of a StatefulSet, and programs keep the address, the Secret and
// how they learn of both.
func TestValkeyClusterTakesOverValkey(t *testing.T) {
	t.Parallel()
	before, err := renderValkey(t, "valkey", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"", "replicas: 1"} {
		after, err := renderValkey(t, "valkey-cluster", text)
		if err != nil {
			t.Fatal(err)
		}
		was, is := one(t, before, "StatefulSet"), one(t, after, "StatefulSet")
		if was.Name() != is.Name() {
			t.Errorf("%q: the StatefulSet is %s, it was %s", text, is.Name(), was.Name())
		}
		for _, field := range []string{"serviceName", "selector", "volumeClaimTemplates", "podManagementPolicy"} {
			if a, b := at(t, was, "spec", field), at(t, is, "spec", field); !reflect.DeepEqual(a, b) {
				t.Errorf("%q: %s is %v, it was %v", text, field, b, a)
			}
		}
		if a, b := at(t, was, "spec", "template", "spec", "securityContext"), at(t, is, "spec", "template", "spec", "securityContext"); !reflect.DeepEqual(a, b) {
			t.Errorf("%q: the files of the volume would have another owner: %v, it was %v", text, b, a)
		}
		if a, b := at(t, named(before, "ConfigMap", "v-connection"), "data"), at(t, named(after, "ConfigMap", "v-connection"), "data"); !reflect.DeepEqual(a, b) {
			t.Errorf("%q: how to connect is %v, it was %v", text, b, a)
		}
		if named(after, "Secret", "v") == nil || named(after, "Service", "v") == nil {
			t.Errorf("%q: no Secret or Service with the release's name", text)
		}
	}
}

// The password is in no command line and no ConfigMap, where others than the Secret's readers see it.
func TestValkeyClusterPassword(t *testing.T) {
	t.Parallel()
	objs, err := renderValkey(t, "valkey-cluster", "")
	if err != nil {
		t.Fatal(err)
	}
	password, _ := at(t, named(objs, "Secret", "v"), "stringData", "password").(string)
	if len(password) < 32 {
		t.Fatalf("a password of %d characters", len(password))
	}
	for _, o := range objs {
		if o.Kind() != "Secret" && strings.Contains(fmt.Sprint(o), password) {
			t.Errorf("%s %s holds the password", o.Kind(), o.Name())
		}
	}
}
