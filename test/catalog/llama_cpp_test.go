package catalog

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"helm.sh/helm/v3/pkg/chart"

	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
)

func llamaCpp(t *testing.T) *chart.Chart {
	t.Helper()
	ch := load(t).Charts["llama-cpp"]
	if ch == nil {
		t.Fatal("no chart llama-cpp")
	}
	return ch
}

func renderedLlamaCpp(t *testing.T, text string, objects ...string) []charts.Object {
	t.Helper()
	objs, err := renderChartOn(t, llamaCpp(t), text, false, objects...)
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return objs
}

func volumeOf(t *testing.T, objs []charts.Object) map[string]interface{} {
	t.Helper()
	return at(t, one(t, objs, "Deployment"), "spec", "template", "spec", "volumes", 0).(map[string]interface{})
}

func TestLlamaCppArguments(t *testing.T) {
	t.Parallel()
	chat := strings.Join(argsOf(t, renderedLlamaCpp(t, "cpu: 8\nmodel: {servedName: o/m}\nextraArgs: [--seed, 7]"), "m"), " ")
	for _, want := range []string{"--alias o/m", "--threads 8", "--metrics", "--reasoning off", "--cache-ram 256", "--kv-unified", "--seed 7"} {
		if !strings.Contains(chat, want) {
			t.Errorf("a chat model has no %s: %s", want, chat)
		}
	}
	if strings.Contains(chat, "--embedding") {
		t.Errorf("a chat model makes vectors: %s", chat)
	}
	if got := strings.Join(argsOf(t, renderedLlamaCpp(t, "reasoningByDefault: true"), "m"), " "); strings.Contains(got, "--reasoning") {
		t.Errorf("it is to reason, and has %s", got)
	}
	vectors := strings.Join(argsOf(t, renderedLlamaCpp(t, "model: {kind: embedding}\npooling: cls\nbatchSize: 4096"), "m"), " ")
	if !strings.Contains(vectors, "--embedding --ubatch-size 4096 --pooling cls") || strings.Contains(vectors, "--reasoning") {
		t.Errorf("a model that makes vectors has %s", vectors)
	}
}

// A profile is a size, and overrides change it. A thread for each core: more would wait for one another.
func TestLlamaCppProfiles(t *testing.T) {
	t.Parallel()
	const sizes = "profile: cpu-2\nprofiles: {cpu-2: {cpu: 2, memory: 2Gi}, cpu-8: {cpu: 8, memory: 4Gi}}\nmodelDefaults: {contextLength: 1024}\noverrides: {memory: 3Gi}\n"
	objs := renderedLlamaCpp(t, sizes)
	want := map[string]interface{}{"requests": map[string]interface{}{"cpu": "2", "memory": "3Gi"}, "limits": map[string]interface{}{"cpu": "2", "memory": "3Gi"}}
	if got := at(t, container(t, objs), "resources"); !reflect.DeepEqual(got, want) {
		t.Errorf("the pod gets %v", got)
	}
	if got := strings.Join(argsOf(t, objs, "m"), " "); !strings.Contains(got, "--threads 2") || !strings.Contains(got, "--ctx-size 1024") {
		t.Errorf("it starts with %s", got)
	}
	for _, text := range []string{
		strings.Replace(sizes, "profile: cpu-2", "profile: cpu-4", 1), strings.Replace(sizes, "overrides: {memory", "overrides: {ram", 1),
		"cpu: 1.5", "parallel: 0", "pooling: max", "model: {kind: rerank}", "model: {id: ../x}", "model: {file: 'a b.gguf'}",
		"extraArgs: [--api-key, x]", "extraArgs: [--ctx_size=5]", "extraArgs: [-m, /etc/passwd]", "extraArgs: [--tools, all]",
		"autoscaling: {enabled: true}\nmetrics: {enabled: false}", "autoscaling: {enabled: true, minReplicas: 5}", "replicas: 2\nmodel: {download: false}",
	} {
		if _, err := renderChartOn(t, llamaCpp(t), text, false); err == nil {
			t.Errorf("%s is taken", text)
		}
	}
}

// One pod has the volume that stays. Of several without a storage class that nodes share, each has its own, as no node could
// mount the claim of another.
func TestLlamaCppVolumes(t *testing.T) {
	t.Parallel()
	alone := renderedLlamaCpp(t, "")
	if claim := one(t, alone, "PersistentVolumeClaim"); at(t, claim, "metadata", "annotations", "helm.sh/resource-policy") != "keep" ||
		at(t, volumeOf(t, alone), "persistentVolumeClaim", "claimName") != claim.Name() {
		t.Errorf("one pod has %v", volumeOf(t, alone))
	}
	for _, text := range []string{"replicas: 2", "autoscaling: {enabled: true}"} {
		objs := renderedLlamaCpp(t, text)
		if at(t, volumeOf(t, objs), "ephemeral", "volumeClaimTemplate", "spec", "accessModes", 0) != "ReadWriteOnce" {
			t.Errorf("%s: each pod has %v", text, volumeOf(t, objs))
		}
		for _, o := range objs {
			if o.Kind() == "PersistentVolumeClaim" {
				t.Errorf("%s: there is a claim that no pod mounts", text)
			}
		}
		shared := renderedLlamaCpp(t, text+"\npersistence: {sharedStorageClass: nfs}")
		if claim := one(t, shared, "PersistentVolumeClaim"); at(t, claim, "spec", "accessModes", 0) != "ReadWriteMany" || at(t, volumeOf(t, shared), "persistentVolumeClaim", "claimName") != claim.Name() {
			t.Errorf("%s with a class that nodes share: %v", text, volumeOf(t, shared))
		}
	}
	const claim = "apiVersion: v1\nkind: PersistentVolumeClaim\nmetadata: {name: m-models, namespace: p, annotations: {models.petasus.io/models: a/b}}\nspec: {resources: {requests: {storage: 20Gi}}}"
	if _, err := renderChartOn(t, llamaCpp(t), "", true, claim); err == nil {
		t.Error("it puts its model beside another's unasked")
	}
	kept := one(t, renderedLlamaCpp(t, "", claim), "PersistentVolumeClaim")
	if at(t, kept, "spec", "resources", "requests", "storage") != "20Gi" {
		t.Error("a volume becomes smaller")
	}
}

// The gateway and the platform find a model server by the same things, whatever its engine is.
func TestLlamaCppIsFoundAsVLLMIs(t *testing.T) {
	t.Parallel()
	const text = "gateway: {register: true}\nnetworkPolicy: {sameProject: false}\n"
	ours, theirs := renderedLlamaCpp(t, text), rendered(t, text)
	mine, other := named(ours, "ConfigMap", "m-connection"), named(theirs, "ConfigMap", "m-connection")
	for _, key := range []string{"baseURL", "apiKeySecret", "kind"} {
		if at(t, mine, "data", key) != at(t, other, "data", key) {
			t.Errorf("%s is %v, and vLLM's %v", key, at(t, mine, "data", key), at(t, other, "data", key))
		}
	}
	if at(t, mine, "metadata", "labels", "models.petasus.io/register") != "true" {
		t.Error("the platform does not register it")
	}
	if got, want := at(t, one(t, ours, "NetworkPolicy"), "spec", "ingress"), at(t, one(t, theirs, "NetworkPolicy"), "spec", "ingress"); !reflect.DeepEqual(got, want) {
		t.Errorf("it lets in %v, and vLLM %v", got, want)
	}
}

// llama.cpp asks for the key at /metrics too, and the platform reads its figures by vLLM's names.
func TestLlamaCppMetrics(t *testing.T) {
	t.Parallel()
	objs := renderedLlamaCpp(t, "apiKeySecret: {name: shared}\nautoscaling: {enabled: true, waitingPerReplica: 3}\nparallel: 6")
	auth := at(t, one(t, objs, "ServiceMonitor"), "spec", "endpoints", 0, "authorization", "credentials")
	if !reflect.DeepEqual(auth, map[string]interface{}{"name": "shared", "key": "api-key"}) {
		t.Errorf("Prometheus asks with %v", auth)
	}
	var names []string
	rules := at(t, one(t, objs, "PrometheusRule"), "spec", "groups", 0, "rules").([]interface{})
	for _, rule := range rules {
		names = append(names, at(t, rule, "record").(string))
	}
	slices.Sort(names)
	if want := []string{"hpa_vllm_load", "vllm:generation_tokens_total", "vllm:num_requests_running", "vllm:num_requests_waiting", "vllm:prompt_tokens_cached_total", "vllm:prompt_tokens_total"}; !reflect.DeepEqual(names, want) {
		t.Errorf("the rules make %v", names)
	}
	load := rules[len(rules)-1]
	hpa := one(t, objs, "HorizontalPodAutoscaler")
	if metric := at(t, hpa, "spec", "metrics", 0, "external", "metric"); at(t, metric, "name") != at(t, load, "record") ||
		at(t, metric, "selector", "matchLabels", "service") != at(t, load, "labels", "service") {
		t.Errorf("the autoscaler asks for %v", metric)
	}
	if expr := at(t, load, "expr").(string); !strings.Contains(expr, " / 3) > 1") || !strings.Contains(expr, "0.5 * 6 *") {
		t.Errorf("it goes by %s", expr)
	}
	for _, o := range renderedLlamaCpp(t, "metrics: {enabled: false}") {
		if o.Kind() == "ServiceMonitor" || o.Kind() == "PrometheusRule" {
			t.Errorf("without metrics there is a %s", o.Kind())
		}
	}
}

// The download goes on where it stopped, takes no file with another sum, and asks nobody for one that is there.
func TestLlamaCppDownload(t *testing.T) {
	t.Parallel()
	script, err := os.ReadFile(filepath.Join(root, "charts", "llama-cpp", "files", "download.sh"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	// A curl that writes what the server has, a flock for a system without one, and what the image has.
	for name, text := range map[string]string{
		"curl":      "#!/bin/bash\necho asked >> \"$LOG\"\nwhile [ $# -gt 0 ]; do [ \"$1\" = -o ] && out=$2; shift; done\nprintf 'model' > \"$out\"\n",
		"flock":     "#!/bin/bash\nexit 0\n",
		"sha256sum": "#!/bin/bash\nif command -v shasum > /dev/null; then shasum -a 256 \"$@\"; else exec /usr/bin/sha256sum \"$@\"; fi\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// The sum of the five letters that this curl writes.
	const sum = "9372c470eeadd5ecd9c3c74c2b3cb633f8e2f2fad799250a0f70d652b6b825e4"
	text := strings.ReplaceAll(strings.ReplaceAll(string(script), "/models/", dir+"/models/"), "/dev/termination-log", dir+"/why")
	run := func(revision, sha string) (string, error) {
		cmd := exec.Command("bash", "-euc", text)
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "LOG="+dir+"/asked", "MODEL_ID=o/m", "MODEL_FILE=m.gguf", "MODEL_REVISION="+revision,
			"MODEL_SHA256="+sha, "HF_ENDPOINT=http://hf", "PROGRESS=", "HF_TOKEN=")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	asked := func() int {
		data, _ := os.ReadFile(filepath.Join(dir, "asked"))
		return strings.Count(string(data), "asked")
	}
	if out, err := run("one", sum); err != nil || asked() != 1 {
		t.Fatalf("the first start: %v, asked %d times\n%s", err, asked(), out)
	}
	if out, err := run("one", sum); err != nil || asked() != 1 || !strings.Contains(out, "is on the volume") {
		t.Errorf("the next start: %v, asked %d times\n%s", err, asked(), out)
	}
	if out, err := run("two", sum); err != nil || asked() != 2 {
		t.Errorf("another revision: %v, asked %d times\n%s", err, asked(), out)
	}
	if out, err := run("three", strings.Repeat("0", 64)); err == nil || !strings.Contains(out, "is not the file with the sum") {
		t.Errorf("a file with another sum is taken: %v\n%s", err, out)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "models", "o", "m", "m.gguf")); err != nil || string(data) != "model" {
		t.Errorf("the model that was there is gone: %v", err)
	}
}

// An app for a GPU or for processors alone installs one engine, and says so before it makes anything.
func TestAModelHasOneEngine(t *testing.T) {
	t.Parallel()
	ch := load(t).Charts["bge-m3"]
	if ch == nil {
		t.Fatal("no app bge-m3")
	}
	for text, want := range map[string]string{
		"": "vllm",
		"vllm: {enabled: false}\nllama-cpp: {enabled: true, profile: cpu-2}": "llama-cpp",
	} {
		objs, err := charts.Render(ch, "m", "p", parse(t, text))
		if err != nil {
			t.Fatal(err)
		}
		if got := at(t, container(t, objs), "name"); got != want {
			t.Errorf("%q runs %v, not %s", text, got, want)
		}
		if got := at(t, named(objs, "ConfigMap", "m-connection"), "data", "model"); got != "BAAI/bge-m3" {
			t.Errorf("%q gives the model the name %v", text, got)
		}
	}
	for _, text := range []string{"vllm: {enabled: false}", "llama-cpp: {enabled: true}"} {
		if _, err := charts.Render(ch, "m", "p", parse(t, text)); err == nil {
			t.Errorf("%s is taken", text)
		}
	}
}
