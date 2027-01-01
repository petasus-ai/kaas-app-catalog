package catalog

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chartutil"
	"helm.sh/helm/v3/pkg/engine"

	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
)

var monitorKinds = []string{"ServiceMonitor", "PodMonitor"}

// renderKnowing renders a chart with its own values, for a cluster that knows the kinds of the Prometheus
// operator, or one that does not.
func renderKnowing(t *testing.T, ch *chart.Chart, monitors bool, set values) []charts.Object {
	t.Helper()
	caps := chartutil.DefaultCapabilities.Copy()
	caps.APIVersions = append(chartutil.VersionSet{}, caps.APIVersions...)
	if monitors {
		caps.APIVersions = append(caps.APIVersions, "monitoring.coreos.com/v1")
		for _, kind := range append([]string{"PrometheusRule"}, monitorKinds...) {
			caps.APIVersions = append(caps.APIVersions, "monitoring.coreos.com/v1/"+kind)
		}
	}
	if err := chartutil.ProcessDependenciesWithMerge(ch, set); err != nil {
		t.Fatal(err)
	}
	vals, err := chartutil.ToRenderValues(ch, set, chartutil.ReleaseOptions{Name: "m", Namespace: "p", IsInstall: true, Revision: 1}, caps)
	if err != nil {
		t.Fatal(err)
	}
	files, err := engine.Render(ch, vals)
	if err != nil {
		t.Skipf("does not render with its own values: %v", err)
	}
	var out []charts.Object
	for name, text := range files {
		if len(name) > 4 && name[len(name)-4:] == ".txt" {
			continue
		}
		objs, err := charts.ParseManifest(text, "p")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out = append(out, objs...)
	}
	return out
}

func labels(v interface{}) map[string]string {
	out := map[string]string{}
	m, _ := v.(map[string]interface{})
	for k, x := range m {
		out[k] = fmt.Sprint(x)
	}
	return out
}

func dig(v interface{}, path ...string) interface{} {
	for _, key := range path {
		switch m := v.(type) {
		case charts.Object:
			v = m[key]
		case map[string]interface{}:
			v = m[key]
		default:
			return nil
		}
	}
	return v
}

func list(v interface{}) []interface{} { l, _ := v.([]interface{}); return l }

// matches tells whether a selector takes these labels: matchLabels, and the operators In and NotIn.
func matches(selector interface{}, has map[string]string) bool {
	for k, v := range labels(dig(selector, "matchLabels")) {
		if has[k] != v {
			return false
		}
	}
	for _, e := range list(dig(selector, "matchExpressions")) {
		in := false
		for _, v := range list(dig(e, "values")) {
			in = in || has[fmt.Sprint(dig(e, "key"))] == fmt.Sprint(v)
		}
		if in == (dig(e, "operator") == "NotIn") {
			return false
		}
	}
	return true
}

// A monitor makes an install fail where the cluster does not know its kind, so a chart asks first.
func TestNoMonitorsWithoutTheirKinds(t *testing.T) {
	t.Parallel()
	for name, ch := range load(t).Charts {
		t.Run(name, func(t *testing.T) {
			for _, o := range renderKnowing(t, ch, false, values{}) {
				if o.Kind() == monitorKinds[0] || o.Kind() == monitorKinds[1] {
					t.Errorf("%s %s, though the cluster does not know the kind", o.Kind(), o.Name())
				}
			}
		})
	}
}

// Each ServiceMonitor finds a Service of the chart and its port, and the network policies let
// Prometheus reach the pods behind it.
func TestServiceMonitorsFindTheirServices(t *testing.T) {
	t.Parallel()
	for name, ch := range load(t).Charts {
		t.Run(name, func(t *testing.T) {
			objs := renderKnowing(t, ch, true, values{})
			for _, m := range objs {
				if m.Kind() != "ServiceMonitor" {
					continue
				}
				for _, e := range list(dig(m, "spec", "endpoints")) {
					found := 0
					for _, s := range objs {
						if s.Kind() != "Service" || !matches(dig(m, "spec", "selector"), labels(dig(s, "metadata", "labels"))) {
							continue
						}
						for _, p := range list(dig(s, "spec", "ports")) {
							if dig(p, "name") == dig(e, "port") {
								found++
								reachable(t, objs, labels(dig(s, "spec", "selector")))
							}
						}
					}
					// More than one Service with the port may be right, as volcano's scheduler and controllers.
					if found == 0 {
						t.Errorf("%s: no Service of its labels has the port %v", m.Name(), dig(e, "port"))
					}
				}
			}
		})
	}
}

// reachable wants every policy that guards these pods to let the platform's Prometheus in.
func reachable(t *testing.T, objs []charts.Object, pod map[string]string) {
	t.Helper()
	for _, o := range objs {
		if o.Kind() != "NetworkPolicy" || !matches(dig(o, "spec", "podSelector"), pod) {
			continue
		}
		open := false
		for _, rule := range list(dig(o, "spec", "ingress")) {
			peers := list(dig(rule, "from"))
			open = open || len(peers) == 0
			for _, p := range peers {
				open = open || matches(dig(p, "namespaceSelector"), map[string]string{"kubernetes.io/metadata.name": "monitoring-system"}) &&
					dig(p, "namespaceSelector") != nil && matches(dig(p, "podSelector"), map[string]string{"app.kubernetes.io/name": "prometheus"})
			}
		}
		if !open {
			t.Errorf("the NetworkPolicy %s keeps Prometheus out", o.Name())
		}
	}
}

// The apps whose metrics are collected as they come, for the dashboards of the platform.
func TestAppsWithMonitors(t *testing.T) {
	t.Parallel()
	want := map[string]int{
		"clickhouse": 1, "clickhouse-cluster": 2, "dynamo-model": 2, "kafka-cluster": 1, "kafka-ui": 1, "kai-scheduler": 1, "knative-operator": 1, "kubeai": 1, "kubeflow-trainer": 2,
		"kueue": 1, "litellm": 1, "llm-d": 2, "mariadb": 1, "mariadb-cluster": 1, "mongodb-cluster": 1, "mysql-cluster": 1,
		"opensearch-cluster": 1, "postgresql": 1, "postgresql-cluster": 1, "rabbitmq-cluster": 1, "ray-cluster": 1, "seaweedfs": 1, "slurm": 1, "valkey": 1, "valkey-cluster": 1,
		"vllm": 1, "volcano": 1,
	}
	got := map[string]int{}
	for name := range want {
		for _, o := range renderKnowing(t, load(t).Charts[name], true, values{}) {
			if o.Kind() == monitorKinds[0] || o.Kind() == monitorKinds[1] {
				got[name]++
			}
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	var off []string
	for name := range want {
		for _, o := range renderKnowing(t, load(t).Charts[name], true, values{"metrics": values{"enabled": false}}) {
			if o.Kind() == monitorKinds[0] || o.Kind() == monitorKinds[1] {
				off = append(off, name+"/"+o.Name())
			}
		}
	}
	if sort.Strings(off); len(off) != 0 {
		t.Errorf("monitors with metrics.enabled false: %v", off)
	}
}

// OpenSearch does not start with a plugin that is made for another version of it, so the chart leaves the
// plugin out then, and with it the metrics. hack/opensearch-exporter.sh fetches the one for the image.
func TestOpenSearchExporterIsForTheImage(t *testing.T) {
	t.Parallel()
	ch := load(t).Charts["opensearch-cluster"]
	tag := fmt.Sprint(dig(ch.Values, "image", "tag"))
	for _, f := range ch.Files {
		if f.Name == "files/exporter/plugin-descriptor.properties" {
			if !strings.Contains(string(f.Data), "\nopensearch.version="+tag+"\n") {
				t.Errorf("the plugin is not for OpenSearch %s: run hack/opensearch-exporter.sh", tag)
			}
			return
		}
	}
	t.Error("no plugin")
}
