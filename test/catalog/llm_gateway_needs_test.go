package catalog

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/petasus-ai/kaas-app-catalog/internal/catalog"
	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
)

func latestGateway(t *testing.T, values map[string]interface{}) []catalog.TaskRender {
	t.Helper()
	c := load(t)
	for _, tpl := range c.Templates {
		if tpl.Name() != "llm-gateway-1.0.16" {
			continue
		}
		rendered, err := c.RenderTemplate(tpl, catalog.SampleValues, values)
		if err != nil {
			t.Fatal(err)
		}
		return rendered
	}
	t.Fatal("no llm-gateway-1.0.16")
	return nil
}

func sum(t *testing.T, containers interface{}, kind, name string) string {
	total := resource.Quantity{}
	for _, c := range containers.([]interface{}) {
		if v, ok := at(t, c, "resources").(map[string]interface{}); ok {
			if of, ok := v[kind].(map[string]interface{}); ok && of[name] != nil {
				total.Add(resource.MustParse(fmt.Sprint(of[name])))
			}
		}
	}
	return total.String()
}

// TestLLMGatewayNeeds holds what the gateway asks of a cluster. The console says it before an install, from a table
// in kubesphere (pkg/models/modelstart/needs.go): whoever changes a line here changes it there.
func TestLLMGatewayNeeds(t *testing.T) {
	t.Parallel()
	var got []string
	for _, r := range latestGateway(t, nil) {
		for _, o := range r.Objects {
			line := func(replicas, containers, volume interface{}) {
				got = append(got, fmt.Sprintf("%s x%v cpu %s/%s memory %s/%s volume %v", o.Name(), replicas, sum(t, containers, "requests", "cpu"), sum(t, containers, "limits", "cpu"),
					sum(t, containers, "requests", "memory"), sum(t, containers, "limits", "memory"), volume))
			}
			switch o.Kind() {
			case "Deployment", "StatefulSet":
				var volume interface{} = "-"
				if claims, ok := at(t, o, "spec").(map[string]interface{})["volumeClaimTemplates"].([]interface{}); ok && len(claims) > 0 {
					volume = at(t, claims[0], "spec", "resources", "requests", "storage")
				}
				line(at(t, o, "spec").(map[string]interface{})["replicas"], at(t, o, "spec", "template", "spec", "containers"), volume)
			case "Cluster":
				line(at(t, o, "spec", "instances"), []interface{}{at(t, o, "spec")}, at(t, o, "spec", "storage", "size"))
			}
		}
	}
	sort.Strings(got)
	// How many of LiteLLM there are is its autoscaler's to say: gatewayMin.
	want := []string{
		"clickhouse x1 cpu 100m/0 memory 1Gi/4Gi volume 20Gi",
		"langfuse x1 cpu 100m/0 memory 768Mi/2Gi volume -",
		"langfuse-db x3 cpu 100m/0 memory 256Mi/1Gi volume 8Gi",
		"langfuse-db-metrics x1 cpu 10m/0 memory 32Mi/128Mi volume -",
		"langfuse-worker x1 cpu 100m/0 memory 640Mi/2Gi volume -",
		"litellm x<nil> cpu 100m/0 memory 1Gi/3Gi volume -",
		"litellm-db x3 cpu 100m/0 memory 256Mi/1Gi volume 8Gi",
		"litellm-db-metrics x1 cpu 10m/0 memory 32Mi/128Mi volume -",
		"seaweedfs x1 cpu 50m/0 memory 128Mi/1Gi volume 10Gi",
		"valkey x3 cpu 40m/0 memory 112Mi/704Mi volume 2Gi",
		"valkey-proxy x2 cpu 20m/0 memory 64Mi/256Mi volume -",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the gateway asks for\n%s", strings.Join(got, "\n"))
	}
}

// TestLLMGatewayEffects holds which pods a change of a parameter replaces, as the console says it before the change
// (kubesphere, pkg/models/modelstart/parameters.go).
func TestLLMGatewayEffects(t *testing.T) {
	t.Parallel()
	pods := func(values map[string]interface{}) map[string]string {
		found := map[string]string{}
		for _, r := range latestGateway(t, values) {
			for _, o := range r.Objects {
				var spec interface{}
				switch o.Kind() {
				case "Deployment", "StatefulSet":
					spec = at(t, o, "spec", "template")
				case "Cluster":
					c := map[string]interface{}{}
					for k, v := range at(t, o, "spec").(map[string]interface{}) {
						// The operator adds and takes away servers, and grows volumes, while the others run.
						if k != "instances" && k != "storage" && k != "postgresql" {
							c[k] = v
						}
					}
					spec = c
				default:
					continue
				}
				// Its password is made anew each time on paper, and kept in a cluster.
				if strings.HasSuffix(o.Name(), "-db-metrics") {
					continue
				}
				data, err := json.Marshal(spec)
				if err != nil {
					t.Fatal(err)
				}
				found[o.Name()] = string(data)
			}
		}
		return found
	}
	before := pods(nil)
	for _, tc := range []struct {
		name  string
		value interface{}
		want  []string
	}{
		{"publishApi", false, nil},
		{"publishLangfuse", false, []string{"langfuse", "langfuse-worker"}},
		{"hideMessages", false, []string{"litellm"}},
		{"tracing", false, []string{"litellm"}},
		{"traceDays", 30, nil},
		{"limitEgress", true, nil},
		{"budgetTimezone", "Asia/Seoul", []string{"litellm"}},
		{"signUp", true, []string{"langfuse"}},
		{"gatewayMin", 3, nil},
		{"gatewayMax", 6, nil},
		{"dbReplicas", 1, nil},
		{"valkeyReplicas", 1, []string{"valkey", "valkey-proxy"}},
		{"gatewayDbStorage", "16Gi", nil},
		{"traceDbStorage", "16Gi", nil},
	} {
		var changed []string
		after := pods(map[string]interface{}{tc.name: tc.value})
		for name, spec := range before {
			if after[name] != spec {
				changed = append(changed, name)
			}
		}
		for name := range after {
			if _, ok := before[name]; !ok {
				changed = append(changed, "+"+name)
			}
		}
		sort.Strings(changed)
		if !reflect.DeepEqual(changed, tc.want) {
			t.Errorf("%s replaces %q", tc.name, changed)
		}
	}
}

// TestLLMGatewayTracing holds that nothing deletes traces unless a number of days is given, and that without tracing
// everything else is still there: a task cannot be left out, and the console leads to Langfuse either way.
func TestLLMGatewayTracing(t *testing.T) {
	t.Parallel()
	names := func(rendered []catalog.TaskRender) (out []string) {
		for _, r := range rendered {
			for _, o := range r.Objects {
				out = append(out, o.Kind()+"/"+o.Name())
			}
		}
		return out
	}
	usual := latestGateway(t, nil)
	if off := latestGateway(t, map[string]interface{}{"tracing": false}); !reflect.DeepEqual(names(off), names(usual)) {
		t.Errorf("without tracing the gateway is %v", names(off))
	}
	callbacks := func(rendered []catalog.TaskRender) string {
		for _, r := range rendered {
			if o := named(r.Objects, "ConfigMap", "litellm"); r.Task.Name == "litellm" && o != nil {
				return fmt.Sprint(at(t, parse(t, at(t, o, "data", "config.yaml").(string)), "litellm_settings", "callbacks"))
			}
		}
		return ""
	}
	if got := callbacks(usual); !strings.Contains(got, "langfuse_otel") {
		t.Errorf("with tracing the callbacks are %s", got)
	}
	if got := callbacks(latestGateway(t, map[string]interface{}{"tracing": false})); got == "" || strings.Contains(got, "langfuse") {
		t.Errorf("without tracing the callbacks are %q", got)
	}
	for _, days := range []int{0, 30} {
		var job, script charts.Object
		for _, r := range latestGateway(t, map[string]interface{}{"traceDays": days}) {
			if r.Task.Name == "langfuse" {
				job, script = named(r.Objects, "CronJob", "langfuse-retention"), named(r.Objects, "ConfigMap", "langfuse-retention")
			}
		}
		if (job != nil) != (days > 0) || (script != nil) != (days > 0) {
			t.Errorf("%d days: a job %v, its script %v", days, job != nil, script != nil)
		}
		if job == nil {
			continue
		}
		pod := at(t, job, "spec", "jobTemplate", "spec", "template", "spec")
		if got := env(t, at(t, pod, "containers", 0))["TRACE_DAYS"]; got != fmt.Sprint(days) {
			t.Errorf("the job keeps %v days, want %d", got, days)
		}
	}
}
