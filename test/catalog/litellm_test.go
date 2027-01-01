package catalog

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
)

// renderLiteLLM renders the chart as the release gw in the project p.
func renderLiteLLM(t *testing.T, text string) []charts.Object {
	t.Helper()
	ch := load(t).Charts["litellm"]
	if ch == nil {
		t.Fatal("no chart litellm")
	}
	objs, err := charts.Render(ch, "gw", "p", parse(t, text))
	if err != nil {
		t.Fatal(err)
	}
	return objs
}

func named(objs []charts.Object, kind, name string) charts.Object {
	for _, o := range objs {
		if o.Kind() == kind && o.Name() == name {
			return o
		}
	}
	return nil
}

// secretEnv is the variables of a container that come from Secrets, as <Secret>/<key>.
func secretEnv(t *testing.T, c interface{}) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, e := range at(t, c, "env").([]interface{}) {
		if at(t, e, "valueFrom") == nil {
			continue
		}
		ref := at(t, e, "valueFrom", "secretKeyRef")
		out[at(t, e, "name").(string)] = at(t, ref, "name").(string) + "/" + at(t, ref, "key").(string)
	}
	return out
}

func TestLiteLLMWithoutOptions(t *testing.T) {
	t.Parallel()
	objs := renderLiteLLM(t, "")
	for _, o := range objs {
		if o.Kind() == "CronJob" || o.Kind() == "NetworkPolicy" || o.Name() == "gw-registration-key" || o.Name() == "gw-management-key" {
			t.Errorf("%s %s, though nothing asks for it", o.Kind(), o.Name())
		}
	}
	data := at(t, named(objs, "ConfigMap", "gw-connection"), "data")
	if want := (values{"baseURL": "http://gw.p.svc:4000/v1", "apiKeySecret": "gw-api-key"}); !reflect.DeepEqual(data, want) {
		t.Errorf("connection %v, want %v", data, want)
	}
	job := at(t, one(t, objs, "Job"), "spec", "template", "spec", "containers", 0)
	want := map[string]string{
		"LITELLM_MASTER_KEY":  "gw/master-key",
		"LITELLM_API_KEY":     "gw-api-key/api-key",
		"LITELLM_METRICS_KEY": "gw-metrics-key/api-key",
	}
	if got := secretEnv(t, job); !reflect.DeepEqual(got, want) {
		t.Errorf("the Job reads %v, want %v", got, want)
	}
}

// The clients' key may call what the public address opens and nothing else, whether there is one or not. With no
// path at all, the key could call everything.
func TestLiteLLMClientsPaths(t *testing.T) {
	t.Parallel()
	paths := func(text string) []string {
		objs := renderLiteLLM(t, text)
		var got, open []string
		job := at(t, one(t, objs, "Job"), "spec", "template", "spec", "containers", 0)
		if err := yaml.Unmarshal([]byte(env(t, job)["LITELLM_API_PATHS"].(string)), &got); err != nil {
			t.Fatal(err)
		}
		if route := named(objs, "HTTPRoute", "gw"); route != nil {
			for _, m := range at(t, route, "spec", "rules", 0, "matches").([]interface{}) {
				open = append(open, strings.TrimPrefix(at(t, m, "path", "value").(string), "/litellm"))
			}
			if !reflect.DeepEqual(got, open) {
				t.Errorf("the key may call %v, and the address opens %v", got, open)
			}
		}
		return got
	}
	got := paths("{rootPath: /litellm, route: {hostname: gw.example.com}}")
	if !reflect.DeepEqual(got, paths("")) {
		t.Error("without an address, the key may call something else")
	}
	for _, p := range got {
		// LiteLLM takes a path for all below it, and a name without a slash for a group of paths.
		if !strings.HasPrefix(p, "/v1/") || len(p) < 8 {
			t.Errorf("the key may call %s", p)
		}
	}
	more := paths("{rootPath: /litellm, route: {hostname: gw.example.com, paths: [{type: PathPrefix, value: /v1/files}]}}")
	if !reflect.DeepEqual(more, []string{"/v1/files"}) {
		t.Errorf("with another list, the key may call %v", more)
	}
	if _, err := charts.Render(load(t).Charts["litellm"], "gw", "p", parse(t, "route: {paths: []}")); err == nil {
		t.Error("the key may call everything where the list is empty")
	}
}

// The metrics' callbacks stand beside those a site or a stack sets, and go with the metrics.
func TestLiteLLMMetricsCallbacks(t *testing.T) {
	t.Parallel()
	settings := func(text string) interface{} {
		config := at(t, named(renderLiteLLM(t, text), "ConfigMap", "gw"), "data", "config.yaml").(string)
		return at(t, parse(t, config), "litellm_settings")
	}
	got := settings("config: {litellm_settings: {num_retries: 2, callbacks: [langfuse_otel]}}")
	want := parse(t, `
callbacks: [petasus_errors.handler, petasus_hooks.handler, petasus_media.handler, petasus_guard.handler, langfuse_otel, petasus_counts.handler, prometheus]
service_callback: [prometheus_system]
prometheus_initialize_budget_metrics: true
num_retries: 2
`)
	if !reflect.DeepEqual(got, interface{}(want)) {
		t.Errorf("the settings are %v, want %v", got, want)
	}
	untraced := settings("tracing: {enabled: false}\nconfig: {litellm_settings: {callbacks: [langfuse_otel, langfuse, other]}}")
	if got := fmt.Sprint(at(t, untraced, "callbacks")); got != "[petasus_errors.handler petasus_hooks.handler petasus_media.handler petasus_guard.handler other petasus_counts.handler prometheus]" {
		t.Errorf("without tracing, the callbacks are %s", got)
	}
	off := "metrics: {enabled: false}"
	if got, want := settings(off), parse(t, "callbacks: [petasus_errors.handler, petasus_hooks.handler, petasus_media.handler, petasus_guard.handler]"); !reflect.DeepEqual(got, interface{}(want)) {
		t.Errorf("the settings without metrics are %v, want %v", got, want)
	}
	if named(renderLiteLLM(t, off), "Secret", "gw-metrics-key") != nil {
		t.Error("a key for the metrics that are off")
	}
}

func TestLiteLLMRegistrationKey(t *testing.T) {
	t.Parallel()
	objs := renderLiteLLM(t, "registration: {enabled: true}")
	secret := named(objs, "Secret", "gw-registration-key")
	if secret == nil {
		t.Fatal("no Secret for the registration key")
	}
	key, _ := at(t, secret, "stringData", "api-key").(string)
	if !strings.HasPrefix(key, "sk-") || len(key) != 43 {
		t.Errorf("the key has %d characters, or not the start LiteLLM asks for", len(key))
	}
	if key == at(t, named(objs, "Secret", "gw-api-key"), "stringData", "api-key") {
		t.Error("the registration key is the clients'")
	}
	if got := at(t, named(objs, "ConfigMap", "gw-connection"), "data", "registrationKeySecret"); got != "gw-registration-key" {
		t.Errorf("the connection names %v", got)
	}

	job := at(t, one(t, objs, "Job"), "spec", "template", "spec", "containers", 0)
	want := map[string]string{
		"LITELLM_MASTER_KEY":       "gw/master-key",
		"LITELLM_API_KEY":          "gw-api-key/api-key",
		"LITELLM_METRICS_KEY":      "gw-metrics-key/api-key",
		"LITELLM_REGISTRATION_KEY": "gw-registration-key/api-key",
	}
	if got := secretEnv(t, job); !reflect.DeepEqual(got, want) {
		t.Errorf("the Job reads %v, want %v", got, want)
	}
	// A clients' key the administrator has deleted must not come back every five minutes.
	cron := at(t, one(t, objs, "CronJob"), "spec", "jobTemplate", "spec", "template", "spec", "containers", 0)
	delete(want, "LITELLM_API_KEY")
	delete(want, "LITELLM_METRICS_KEY")
	if got := secretEnv(t, cron); !reflect.DeepEqual(got, want) {
		t.Errorf("the CronJob reads %v, want %v", got, want)
	}
	noServiceTo(t, objs)
}

// noServiceTo checks that the Service sends no requests to the pods of the Job and the CronJob.
func noServiceTo(t *testing.T, objs []charts.Object) {
	t.Helper()
	selector := at(t, one(t, objs, "Service"), "spec", "selector", "app.kubernetes.io/name")
	for _, labels := range []interface{}{
		at(t, one(t, objs, "Job"), "spec", "template", "metadata", "labels"),
		at(t, one(t, objs, "CronJob"), "spec", "jobTemplate", "spec", "template", "metadata", "labels"),
	} {
		if at(t, labels, "app.kubernetes.io/name") == selector {
			t.Errorf("the Service selects the pods with %v", labels)
		}
	}
}

// The program that keeps teams and their keys has a key of its own, and learns what its keys are to call.
func TestLiteLLMManagementKey(t *testing.T) {
	t.Parallel()
	for text, more := range map[string]map[string]string{
		"management: {enabled: true}":                                {},
		"registration: {enabled: true}\nmanagement: {enabled: true}": {"LITELLM_REGISTRATION_KEY": "gw-registration-key/api-key"},
	} {
		objs := renderLiteLLM(t, text)
		secret := named(objs, "Secret", "gw-management-key")
		if secret == nil {
			t.Fatal("no Secret for the management key")
		}
		key, _ := at(t, secret, "stringData", "api-key").(string)
		if !strings.HasPrefix(key, "sk-") || len(key) != 43 {
			t.Errorf("the key has %d characters, or not the start LiteLLM asks for", len(key))
		}
		if at(t, secret, "metadata", "annotations") != nil {
			t.Error("the management key stays when the release goes")
		}
		data := at(t, named(objs, "ConfigMap", "gw-connection"), "data")
		if got := at(t, data, "managementKeySecret"); got != "gw-management-key" {
			t.Errorf("the connection names %v", got)
		}
		if got := at(t, data, "requestLogDays"); got != "30" {
			t.Errorf("the connection says that the log of calls goes back %v days", got)
		}
		job := at(t, one(t, objs, "Job"), "spec", "template", "spec", "containers", 0)
		if got := at(t, data, "apiPaths"); got == nil || got != env(t, job)["LITELLM_API_PATHS"] {
			t.Errorf("the program's keys are to call %v, and the clients' key may call %v", got, env(t, job)["LITELLM_API_PATHS"])
		}
		want := map[string]string{"LITELLM_MASTER_KEY": "gw/master-key", "LITELLM_MANAGEMENT_KEY": "gw-management-key/api-key"}
		for k, v := range more {
			want[k] = v
		}
		cron := at(t, one(t, objs, "CronJob"), "spec", "jobTemplate", "spec", "template", "spec", "containers", 0)
		if got := secretEnv(t, cron); !reflect.DeepEqual(got, want) {
			t.Errorf("the CronJob reads %v, want %v", got, want)
		}
		want["LITELLM_API_KEY"], want["LITELLM_METRICS_KEY"] = "gw-api-key/api-key", "gw-metrics-key/api-key"
		if got := secretEnv(t, job); !reflect.DeepEqual(got, want) {
			t.Errorf("the Job reads %v, want %v", got, want)
		}
		noServiceTo(t, objs)
	}
}

// The program for the records has a key that LiteLLM does not know: no Job makes it there, and the gateway reads it from a
// file. Without the option nothing of it is there, and with it nothing is kept yet (images/litellm/bodies.py).
func TestLiteLLMRecordsKey(t *testing.T) {
	t.Parallel()
	const on = "guardrails: {enabled: true}\nregistration: {enabled: true}\nrecords: {enabled: true}\n"
	objs := renderLiteLLM(t, on)
	secret := named(objs, "Secret", "gw-records-key")
	if secret == nil {
		t.Fatal("no Secret for the records key")
	}
	if key, _ := at(t, secret, "stringData", "api-key").(string); len(key) != 48 {
		t.Errorf("the key has %d characters", len(key))
	}
	if got := at(t, named(objs, "ConfigMap", "gw-connection"), "data", "recordsKeySecret"); got != "gw-records-key" {
		t.Errorf("the connection names %v", got)
	}
	// The platform offers to keep texts as they were only where the gateway says that it can.
	if got := at(t, named(objs, "ConfigMap", "gw-connection"), "data", "recordsPersonal"); got != "Mask,Skip,Keep" {
		t.Errorf("what is personal can be %v", got)
	}
	all, err := yaml.Marshal([]interface{}{one(t, objs, "Job"), one(t, objs, "CronJob")})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(all), "records-key") {
		t.Error("LiteLLM is given the key, and its administrator could make another")
	}
	pod, err := yaml.Marshal(at(t, one(t, objs, "Deployment"), "spec", "template", "spec"))
	if err != nil {
		t.Fatal(err)
	}
	guard := at(t, named(objs, "ConfigMap", "gw"), "data", "petasus_guard.py").(string)
	if !strings.Contains(string(pod), "mountPath: /etc/petasus-records") || !strings.Contains(guard, `RECORDS_KEY = "/etc/petasus-records/api-key"`) {
		t.Error("the gateway does not find the key")
	}
	for _, o := range renderLiteLLM(t, "guardrails: {enabled: true}") {
		y, err := yaml.Marshal(o)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(y), "records-key") || strings.Contains(string(y), "recordsKeySecret") {
			t.Errorf("%s %s has the key without the option", o.Kind(), o.Name())
		}
	}
	if _, err := charts.Render(load(t).Charts["litellm"], "gw", "p", parse(t, "records: {enabled: true}")); err == nil {
		t.Error("the records without the database they wait in")
	}
}

// Each callback of the chart is where LiteLLM looks for it, beside its configuration, and is in its list, or the gateway
// would start without one. An error has the number of its call. images/litellm/errors.py and hooks.py test what they do.
func TestLiteLLMPlugins(t *testing.T) {
	t.Parallel()
	objs := renderLiteLLM(t, "")
	files := at(t, named(objs, "ConfigMap", "gw"), "data").(map[string]interface{})
	config := parse(t, at(t, files, "config.yaml").(string))
	if got := at(t, config, "general_settings", "include_call_id_in_error_body"); got != true {
		t.Errorf("include_call_id_in_error_body is %v", got)
	}
	pod := at(t, one(t, objs, "Deployment"), "spec", "template", "spec")
	volumes, err := yaml.Marshal(at(t, pod, "volumes"))
	if err != nil {
		t.Fatal(err)
	}
	inList := map[string]bool{}
	for _, c := range at(t, config, "litellm_settings", "callbacks").([]interface{}) {
		if name, ours := strings.CutPrefix(c.(string), "petasus_"); ours {
			inList["petasus_"+strings.TrimSuffix(name, ".handler")+".py"] = true
		}
	}
	paths, err := filepath.Glob("../../charts/litellm/files/petasus_*.py")
	// A part of another one, which imports it.
	const part = "petasus_guard_scan.py"
	if !strings.Contains(files["petasus_guard.py"].(string), "\nimport petasus_guard_scan as scan") || !strings.Contains(string(volumes), "path: "+part) {
		t.Errorf("petasus_guard.py does not find %s", part)
	}
	paths = slices.DeleteFunc(paths, func(p string) bool { return filepath.Base(p) == part })
	if err != nil || len(paths) < 2 || len(paths) != len(inList) {
		t.Fatalf("the files are %v, and the callbacks %v (%v)", paths, inList, err)
	}
	for _, p := range paths {
		name := filepath.Base(p)
		if plugin, _ := files[name].(string); !strings.Contains(plugin, "\nhandler = ") {
			t.Errorf("no handler in %s:\n%s", name, plugin)
		}
		if !inList[name] || !strings.Contains(string(volumes), "path: "+name) {
			t.Errorf("LiteLLM does not load %s: callbacks %v, volumes %s", name, inList, volumes)
		}
	}
	// Without the key of the salts, no vLLM server gets a call.
	env, err := yaml.Marshal(at(t, pod, "containers"))
	if err != nil {
		t.Fatal(err)
	}
	key, _ := at(t, named(objs, "Secret", "gw"), "stringData", "cache-salt-key").(string)
	// The console reads it, to know that a service can have a part of its own of the AI storage.
	if by, _ := at(t, named(objs, "Secret", "gw"), "stringData", "cache-salt-by-service").(string); by != "1" {
		t.Errorf("the gateway does not say that it keeps services apart: %q", by)
	}
	if len(key) != 64 || !strings.Contains(string(env), "key: cache-salt-key") {
		t.Errorf("the key of the salts has %d characters, and the container has %s", len(key), env)
	}
}

// A call that the model's server does not know, which it answers with 404, does not keep the model from other callers.
func TestLiteLLMPausesNoModelForAWrongCall(t *testing.T) {
	t.Parallel()
	policy := func(values string) map[string]any {
		t.Helper()
		files := at(t, named(renderLiteLLM(t, values), "ConfigMap", "gw"), "data")
		return at(t, parse(t, at(t, files, "config.yaml").(string)), "router_settings").(map[string]any)
	}
	if got := fmt.Sprint(at(t, policy(""), "allowed_fails_policy", "NotFoundErrorAllowedFails")); got != "1000000" && got != "1e+06" {
		t.Errorf("%s answers of 404 pause a model", got)
	}
	// The settings of config go beside it, and beside the one that keeps a long request from a short model.
	got := policy("config: {router_settings: {num_retries: 1}}")
	if got["num_retries"] == nil || got["allowed_fails_policy"] == nil || got["enable_pre_call_checks"] != true {
		t.Errorf("router_settings is %v", got)
	}
}

// The callback that keeps addresses from the models' servers is where LiteLLM looks for it. images/litellm/media.py tests
// what it does.
func TestLiteLLMMedia(t *testing.T) {
	t.Parallel()
	objs := renderLiteLLM(t, "")
	plugin, _ := at(t, named(objs, "ConfigMap", "gw"), "data", "petasus_media.py").(string)
	if !strings.Contains(plugin, "\nhandler = Media()\n") {
		t.Errorf("the callback petasus_media.handler is not in\n%s", plugin)
	}
	volumes, err := yaml.Marshal(at(t, one(t, objs, "Deployment"), "spec", "template", "spec", "volumes"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(volumes), "path: petasus_media.py") {
		t.Errorf("the pod does not get the callback: %s", volumes)
	}
}

// The log of calls ends somewhere, or the database grows for ever, and does so as the connection says.
func TestLiteLLMRequestLog(t *testing.T) {
	t.Parallel()
	const setting = "maximum_spend_logs_retention_period: 30d"
	for text, want := range map[string]bool{"": true, "requestLog: {days: 0}": false} {
		config, _ := at(t, named(renderLiteLLM(t, text), "ConfigMap", "gw"), "data", "config.yaml").(string)
		if strings.Contains(config, setting) != want || !want && strings.Contains(config, "retention") {
			t.Errorf("%q: the configuration is\n%s", text, config)
		}
	}
	kept := at(t, named(renderLiteLLM(t, "management: {enabled: true}\nrequestLog: {days: 0}"), "ConfigMap", "gw-connection"), "data", "requestLogDays")
	if kept != "0" {
		t.Errorf("a log without an end is said to go back %v days", kept)
	}
}

func TestLiteLLMEgress(t *testing.T) {
	t.Parallel()
	objs := renderLiteLLM(t, `
networkPolicy:
  egress:
    enabled: true
    rules:
    - to: [{ipBlock: {cidr: 203.0.113.0/24}}]
      ports: [{port: 443}]
`)
	policy := one(t, objs, "NetworkPolicy")
	selector := at(t, policy, "spec", "podSelector", "matchLabels")
	if want := at(t, one(t, objs, "Service"), "spec", "selector"); !reflect.DeepEqual(selector, want) {
		t.Errorf("the policy holds for %v, not for LiteLLM's pods, %v", selector, want)
	}
	if got := at(t, policy, "spec", "policyTypes"); !reflect.DeepEqual(got, []interface{}{"Egress"}) {
		t.Errorf("the policy limits %v", got)
	}
	data, err := yaml.Marshal(at(t, policy, "spec"))
	if err != nil {
		t.Fatal(err)
	}
	want := parse(t, `
egress:
- to: [{podSelector: {}}]
- ports: [{port: 53, protocol: UDP}, {port: 53, protocol: TCP}]
- to:
  - {namespaceSelector: {}, podSelector: {matchExpressions: [{key: app.kubernetes.io/name, operator: In, values: [vllm, vllm-b]}]}}
  - {namespaceSelector: {}, podSelector: {matchLabels: {nvidia.com/dynamo-component-type: frontend}}}
  ports: [{port: 8000}]
- to:
  - namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: petasus-system}}
    podSelector: {matchLabels: {app: model-egress}}
  ports: [{port: 8080}]
- to: [{ipBlock: {cidr: 203.0.113.0/24}}]
  ports: [{port: 443}]
`)["egress"]
	if got := parse(t, string(data))["egress"]; !reflect.DeepEqual(got, want) {
		t.Errorf("egress %v, want %v", got, want)
	}
}

// A CronJob's name has 52 characters at most, and a release's may have 53.
func TestLiteLLMLongName(t *testing.T) {
	t.Parallel()
	objs, err := charts.Render(load(t).Charts["litellm"], strings.Repeat("a", 34)+"-"+strings.Repeat("b", 18), "p",
		parse(t, "registration: {enabled: true}"))
	if err != nil {
		t.Fatal(err)
	}
	if name := one(t, objs, "CronJob").Name(); len(name) > 52 || strings.Contains(name, "--") {
		t.Errorf("the CronJob's name is %s, of %d characters", name, len(name))
	}
}

// The chart's image is the one images/litellm makes, of the version the chart says, and not the official
// one, which holds code that a site may not mirror.
func TestLiteLLMImage(t *testing.T) {
	t.Parallel()
	ch := load(t).Charts["litellm"]
	data, err := os.ReadFile(filepath.Join(root, "images", "litellm", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	version := "v" + ch.Metadata.AppVersion
	for _, want := range []string{
		"ARG OFFICIAL=ghcr.io/berriai/litellm:" + version + "@sha256:",
		" LITELLM_RELEASE_TAG=" + version + " ",
		`org.opencontainers.image.base.name="ghcr.io/berriai/litellm:` + version + `"`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("images/litellm/Dockerfile does not have %s", want)
		}
	}
	image := regexp.MustCompile(`^quay\.io/petasus-ai/litellm:` + regexp.QuoteMeta(version) + `-oss\.[1-9][0-9]*$`)
	images := charts.Images(renderLiteLLM(t, "registration: {enabled: true}"))
	if len(images) == 0 {
		t.Error("the chart has no image")
	}
	for _, img := range images {
		if !image.MatchString(img) {
			t.Errorf("the chart runs %s", img)
		}
	}
}

// One pod, as ever, where nobody asks for more.
func TestLiteLLMOnePod(t *testing.T) {
	t.Parallel()
	objs := renderLiteLLM(t, "")
	for _, kind := range []string{"HorizontalPodAutoscaler", "PodDisruptionBudget"} {
		if named(objs, kind, "gw") != nil {
			t.Errorf("a %s for one pod", kind)
		}
	}
	d := one(t, objs, "Deployment")
	if n, s := at(t, d, "spec", "replicas"), at(t, d, "spec", "strategy", "type"); fmt.Sprint(n) != "1" || s != "Recreate" {
		t.Errorf("%v pods, %v", n, s)
	}
	// A pod that goes slowly would keep the next one from starting.
	if at(t, d, "spec", "template", "spec", "terminationGracePeriodSeconds") != nil {
		t.Error("the one pod has longer to go")
	}
}

func TestLiteLLMAutoscaling(t *testing.T) {
	t.Parallel()
	// A stack gives numbers as strings.
	const on = `
valkey: {host: valkey}
autoscaling: {enabled: true, minReplicas: "3", maxReplicas: "4"}
`
	objs := renderLiteLLM(t, on)
	hpa, d := one(t, objs, "HorizontalPodAutoscaler"), one(t, objs, "Deployment")
	if lo, hi := at(t, hpa, "spec", "minReplicas"), at(t, hpa, "spec", "maxReplicas"); fmt.Sprint(lo, hi) != "3 4" {
		t.Errorf("from %v to %v pods", lo, hi)
	}
	if got := at(t, hpa, "spec", "scaleTargetRef", "name"); got != d.Name() {
		t.Errorf("it scales %v", got)
	}
	// A pod can use one CPU: with a target above it, there would never be more pods.
	if got := at(t, hpa, "spec", "metrics", 0, "resource", "target"); !reflect.DeepEqual(got, map[string]interface{}{"type": "AverageValue", "averageValue": "700m"}) {
		t.Errorf("it aims at %v", got)
	}
	if n := at(t, d, "spec", "replicas"); n != nil {
		t.Errorf("an upgrade sets %v pods, whatever the autoscaler has made of them", n)
	}
	if got := at(t, d, "spec", "strategy", "rollingUpdate", "maxUnavailable"); fmt.Sprint(got) != "0" {
		t.Errorf("an upgrade takes %v pods away before the new ones are there", got)
	}
	pod := at(t, d, "spec", "template")
	selector := at(t, one(t, objs, "PodDisruptionBudget"), "spec", "selector", "matchLabels")
	if has := at(t, pod, "metadata", "labels"); !matches(values{"matchLabels": selector}, labels(has)) {
		t.Errorf("the budget is for %v, the pods have %v", selector, has)
	}
	// Kubernetes kills the pod before LiteLLM is through, unless its time is the longer one.
	drain, _ := strconv.Atoi(fmt.Sprint(env(t, at(t, pod, "spec", "containers", 0))["GRACEFUL_SHUTDOWN_TIMEOUT"]))
	grace, _ := strconv.Atoi(fmt.Sprint(at(t, pod, "spec", "terminationGracePeriodSeconds")))
	if drain < 60 || grace < drain+10 {
		t.Errorf("LiteLLM has %d seconds to end its answers, and the pod %d", drain, grace)
	}
	// As the process 1, LiteLLM does not hear that it has to go while it starts, and would stay for all of that time.
	if at(t, pod, "spec", "shareProcessNamespace") != true {
		t.Error("LiteLLM is the process 1 of its container")
	}
	// A busy pod answers its health check late. A restart would end all of its calls.
	live := at(t, pod, "spec", "containers", 0, "livenessProbe")
	if wait := at(t, live, "timeoutSeconds"); fmt.Sprint(wait) != "60" {
		t.Errorf("the health check waits %v seconds", wait)
	}
}

func TestLiteLLMAutoscalingRefuses(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"autoscaling: {enabled: true}":                                                                                         "valkey.host",
		"{valkey: {host: v}, autoscaling: {enabled: true, minReplicas: 5}}":                                                    "minReplicas is 5",
		"{valkey: {host: v}, autoscaling: {enabled: true, minReplicas: 0}}":                                                    "minReplicas is 0",
		"{valkey: {host: v}, autoscaling: {enabled: true, maxReplicas: 5}}":                                                    "connections for 4",
		"{valkey: {host: v}, autoscaling: {enabled: true, maxReplicas: 10}, database: {maxConnections: '200'}}":                "connections for 9",
		"{valkey: {host: v}, autoscaling: {enabled: true, maxReplicas: 9}, database: {maxConnections: '200'}}":                 "",
		"{valkey: {host: v}, autoscaling: {enabled: true, maxReplicas: 9}, database: {maxConnections: 100, poolLimit: 5}}":     "",
		"{valkey: {host: v}, autoscaling: {enabled: false, maxReplicas: 90}, database: {maxConnections: 100, poolLimit: '5'}}": "",
	} {
		_, err := charts.Render(load(t).Charts["litellm"], "gw", "p", parse(t, text))
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v, want %q", text, err, want)
		}
	}
}

// The guardrails have a database of their own beside LiteLLM's, and each pod a connection for it.
func TestLiteLLMGuardrails(t *testing.T) {
	t.Parallel()
	const on = "guardrails: {enabled: true, cluster: gw-db}\n"
	db := one(t, renderLiteLLM(t, on), "Database")
	want := parse(t, "{name: guardrails, owner: litellm, cluster: {name: gw-db}, databaseReclaimPolicy: retain}")
	if got := at(t, db, "spec"); !reflect.DeepEqual(got, interface{}(want)) {
		t.Errorf("the database is %v, want %v", got, want)
	}
	name := func(text string) bool {
		y, err := yaml.Marshal(at(t, one(t, renderLiteLLM(t, text), "Deployment"), "spec", "template", "spec", "containers"))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Contains(string(y), "name: PETASUS_GUARD_DATABASE")
	}
	if !name(on) || name("") {
		t.Errorf("LiteLLM knows the database: %v with the guardrails, %v without", name(on), name(""))
	}
	const nine = "valkey: {host: v}\nautoscaling: {enabled: true, maxReplicas: 9}\n"
	for text, fits := range map[string]bool{
		nine + "database: {maxConnections: 200}":      true,
		nine + on + "database: {maxConnections: 200}": false,
		nine + on + "database: {maxConnections: 220}": true,
	} {
		if _, err := charts.Render(load(t).Charts["litellm"], "gw", "p", parse(t, text)); (err == nil) != fits {
			t.Errorf("%s\nfits: %v (%v), want %v", text, err == nil, err, fits)
		}
	}
}
