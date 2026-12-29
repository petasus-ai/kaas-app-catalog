package catalog

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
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
	objs := renderLiteLLM(t, "")
	for _, o := range objs {
		if o.Kind() == "CronJob" || o.Kind() == "NetworkPolicy" || o.Name() == "gw-registration-key" {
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

// The metrics' callbacks stand beside those a site or a stack sets, and go with the metrics.
func TestLiteLLMMetricsCallbacks(t *testing.T) {
	settings := func(text string) interface{} {
		config := at(t, named(renderLiteLLM(t, text), "ConfigMap", "gw"), "data", "config.yaml").(string)
		return at(t, parse(t, config), "litellm_settings")
	}
	got := settings("config: {litellm_settings: {num_retries: 2, callbacks: [langfuse_otel]}}")
	want := parse(t, `
callbacks: [langfuse_otel, prometheus]
service_callback: [prometheus_system]
prometheus_initialize_budget_metrics: true
num_retries: 2
`)
	if !reflect.DeepEqual(got, interface{}(want)) {
		t.Errorf("the settings are %v, want %v", got, want)
	}
	off := "metrics: {enabled: false}"
	if got := settings(off); got != nil {
		t.Errorf("settings without metrics: %v", got)
	}
	if named(renderLiteLLM(t, off), "Secret", "gw-metrics-key") != nil {
		t.Error("a key for the metrics that are off")
	}
}

func TestLiteLLMRegistrationKey(t *testing.T) {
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
	// The Service must not send requests to the pods of the Job and the CronJob.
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

func TestLiteLLMEgress(t *testing.T) {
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
- to: [{namespaceSelector: {}, podSelector: {matchLabels: {app.kubernetes.io/name: vllm}}}]
  ports: [{port: 8000}]
- to: [{ipBlock: {cidr: 203.0.113.0/24}}]
  ports: [{port: 443}]
`)["egress"]
	if got := parse(t, string(data))["egress"]; !reflect.DeepEqual(got, want) {
		t.Errorf("egress %v, want %v", got, want)
	}
}

// A CronJob's name has 52 characters at most, and a release's may have 53.
func TestLiteLLMLongName(t *testing.T) {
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
