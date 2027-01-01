package catalog

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chartutil"
	"helm.sh/helm/v3/pkg/engine"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/dynamic/fake"

	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
)

// These are the values of vllm 1.5.0: several pods, engine settings, adapters, two versions
// (docs/model-server-values.md).

// clusterOf is a cluster for Helm's lookup.
type clusterOf struct{ client dynamic.Interface }

func (c clusterOf) GetClientFor(apiVersion, kind string) (dynamic.NamespaceableResourceInterface, bool, error) {
	gv, err := schema.ParseGroupVersion(apiVersion)
	if err != nil {
		return nil, false, err
	}
	resource := map[string]string{"PriorityClass": "priorityclasses"}[kind]
	if resource == "" {
		resource = strings.ToLower(kind) + "s"
	}
	return c.client.Resource(gv.WithResource(resource)), kind != "PriorityClass", nil
}

// renderOn renders the chart where the cluster has these objects, as an upgrade or an install.
func renderOn(t *testing.T, text string, install bool, objects ...string) ([]charts.Object, error) {
	t.Helper()
	return renderChartOn(t, vllm(t), text, install, objects...)
}

func renderChartOn(t *testing.T, ch *chart.Chart, text string, install bool, objects ...string) ([]charts.Object, error) {
	t.Helper()
	files, err := renderFilesOn(t, ch, text, install, objects...)
	if err != nil {
		return nil, err
	}
	return charts.ParseManifest(files[ch.Name()+"/templates/"+ch.Name()+".yaml"], "p")
}

func renderFilesOn(t *testing.T, ch *chart.Chart, text string, install bool, objects ...string) (map[string]string, error) {
	t.Helper()
	var have []runtime.Object
	for _, o := range objects {
		have = append(have, &unstructured.Unstructured{Object: parse(t, o)})
	}
	client := fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		{Version: "v1", Resource: "secrets"}:                                          "SecretList",
		{Version: "v1", Resource: "persistentvolumeclaims"}:                           "PersistentVolumeClaimList",
		{Group: "apps", Version: "v1", Resource: "deployments"}:                       "DeploymentList",
		{Group: "autoscaling", Version: "v2", Resource: "horizontalpodautoscalers"}:   "HorizontalPodAutoscalerList",
		{Version: "v1", Resource: "services"}:                                         "ServiceList",
		{Group: "scheduling.k8s.io", Version: "v1", Resource: "priorityclasses"}:      "PriorityClassList",
		{Group: "nvidia.com", Version: "v1beta1", Resource: "dynamographdeployments"}: "DynamoGraphDeploymentList",
	}, have...)
	caps := chartutil.DefaultCapabilities.Copy()
	caps.APIVersions = append(append(chartutil.VersionSet{}, caps.APIVersions...),
		"monitoring.coreos.com/v1/ServiceMonitor", "monitoring.coreos.com/v1/PodMonitor", "monitoring.coreos.com/v1/PrometheusRule")
	vals, err := chartutil.ToRenderValues(ch, parse(t, text),
		chartutil.ReleaseOptions{Name: "m", Namespace: "p", IsInstall: install, IsUpgrade: !install}, caps)
	if err != nil {
		return nil, err
	}
	return engine.RenderWithClientProvider(ch, vals, clusterOf{client})
}

func rendered(t *testing.T, text string, objects ...string) []charts.Object {
	t.Helper()
	objs, err := renderOn(t, text, false, objects...)
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return objs
}

func podTemplate(t *testing.T, objs []charts.Object, deployment string) string {
	t.Helper()
	data, err := json.Marshal(at(t, named(objs, "Deployment", deployment), "spec", "template"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func argsOf(t *testing.T, objs []charts.Object, deployment string) []string {
	t.Helper()
	var out []string
	for _, a := range at(t, named(objs, "Deployment", deployment), "spec", "template", "spec", "containers", 0, "args").([]interface{}) {
		out = append(out, a.(string))
	}
	return out
}

// These are the sums of the pods of vllm 1.5.0, which 1.6.0 has too. A change that gives other sums has every model that runs
// start again at the upgrade, and docs/model-server-values.md has to say so.
func TestVLLMPodsAreThoseOf150(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"": "a657aca7b15d8db8ce52b3583ab2524b8f705aa9fa19f9a167de60e886f3aafe",
		"model: {id: zai/Own, trustRemoteCode: true, revision: " + commit + "}": "1cdda0920b81ba96e1f652094c337819ae3afb55e0ec9eb6b6844a14abe44f6a",
		"model: {image: 'h.example/m/q:1'}\ngpu: {request: extended, count: 4}": "9af774c9289a76a85811b376affe64fa7fb1ba4139bde4fea9dfb404c556990d",
	} {
		got := fmt.Sprintf("%x", sha256.Sum256([]byte(podTemplate(t, rendered(t, text), "m"))))
		if got != want {
			t.Errorf("%q: the pod has another template, %s", text, got)
		}
	}
	// Nor does what is outside of the pod.
	const shared = "persistence: {sharedStorageClass: fast}\n"
	base := podTemplate(t, rendered(t, shared), "m")
	for _, text := range []string{"replicas: 3", "keepReplicas: true", "autoscaling: {enabled: true}", "headlessService: {enabled: true}",
		"versions: {other: {enabled: true, values: {maxNumSeqs: 8}}}"} {
		if podTemplate(t, rendered(t, shared+text), "m") != base {
			t.Errorf("%s restarts the pods", text)
		}
	}
}

func TestVLLMSeveralPods(t *testing.T) {
	t.Parallel()
	const shared = "persistence: {sharedStorageClass: fast}\n"
	claim := func(name, mode string) string {
		return "apiVersion: v1\nkind: PersistentVolumeClaim\nmetadata: {name: " + name + ", namespace: p}\nspec: {accessModes: [" + mode + "], resources: {requests: {storage: 40Gi}}}"
	}
	for _, tc := range []struct{ values, have, refusal string }{
		{"replicas: 2", "", "persistence.sharedStorageClass"},
		{"autoscaling: {enabled: true}", "", "persistence.sharedStorageClass"},
		{"autoscaling: {enabled: true, maxReplicas: 1}", "", ""},
		{"replicas: 2\npersistence: {existingClaim: mine}", "", "persistence.perRevision"},
		{"replicas: 2\npersistence: {existingClaim: mine, perRevision: true}", claim("mine", "ReadWriteOnce"), "is ReadWriteOnce"},
		{"replicas: 2\npersistence: {existingClaim: mine, perRevision: true}", claim("mine", "ReadWriteMany"), ""},
		{"replicas: 2\npersistence: {existingClaim: mine}\nmodel: {download: false}", claim("mine", "ReadOnlyMany"), ""},
		{"replicas: 2\nmodel: {image: 'r/m:1'}", "", ""},
		{"replicas: 2\nmodel: {image: 'r/m:1'}\nadapters: {claim: a, list: [{name: x, path: x}]}", claim("a", "ReadWriteOnce"), "the volume a is ReadWriteOnce"},
		{shared + "replicas: 2", "", ""},
	} {
		var have []string
		if tc.have != "" {
			have = []string{tc.have}
		}
		objs, err := renderOn(t, tc.values, false, have...)
		if tc.refusal != "" {
			if err == nil || !strings.Contains(err.Error(), tc.refusal) {
				t.Errorf("%s: %v, want %q", tc.values, err, tc.refusal)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.values, err)
			continue
		}
		if got := at(t, named(objs, "Deployment", "m"), "spec", "strategy", "type"); got != "RollingUpdate" {
			t.Errorf("%s: the strategy is %v", tc.values, got)
		}
	}
	objs := rendered(t, shared+"replicas: 2\nmodel: {revision: v1}")
	pvc := one(t, objs, "PersistentVolumeClaim")
	if pvc.Name() != "m-models-fast" || at(t, pvc, "spec", "accessModes", 0) != "ReadWriteMany" || at(t, pvc, "spec", "storageClassName") != "fast" {
		t.Errorf("the claim is %v", pvc)
	}
	if got := argsOf(t, objs, "m")[0]; got != "/models/Qwen/Qwen3-8B@v1" {
		t.Errorf("the model is at %s", got)
	}
	if got := at(t, one(t, objs, "PodDisruptionBudget"), "spec", "maxUnavailable"); got != float64(1) {
		t.Errorf("maintenance takes %v pods", got)
	}
}

// Helm has Kubernetes put 1 where it takes the field away, so the chart writes the number that is there.
func TestVLLMTokenizerInADirectoryOfItsOwn(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"model: {tokenizer: compat}":                                                  "/models/Qwen/Qwen3-8B/compat",
		"model: {tokenizer: a/b-1}\npersistence: {sharedStorageClass: fast}":          "/models/Qwen/Qwen3-8B@main/a/b-1",
		"model: {tokenizer: compat, image: 'r/m:1'}":                                  "/image/models/compat",
		"model: {tokenizer: compat, trustRemoteCode: true, revision: " + commit + "}": "/approved/Qwen/Qwen3-8B/compat",
	} {
		objs := rendered(t, text)
		if args := argsOf(t, objs, "m"); !slices.Contains(args, "--tokenizer="+want) {
			t.Errorf("%s: vLLM gets %v", text, args)
		}
		// The check before the start is of the same tokenizer.
		checks := at(t, named(objs, "Deployment", "m"), "spec", "template", "spec", "initContainers").([]interface{})
		if last := fmt.Sprint(checks[len(checks)-1]); !strings.Contains(last, "--tokenizer="+want) {
			t.Errorf("%s: the check has no such tokenizer", text)
		}
	}
	for _, bad := range []string{"../other", "/etc", "a/../../b", "a b", "$(HOME)"} {
		if _, err := renderOn(t, fmt.Sprintf("model: {tokenizer: %q}", bad), false); err == nil || !strings.Contains(err.Error(), "model.tokenizer is a directory") {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestVLLMKeepsTheNumberOfPods(t *testing.T) {
	t.Parallel()
	live := func(name string, n int) string {
		return fmt.Sprintf("apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: %s, namespace: p}\nspec: {replicas: %d}", name, n)
	}
	const shared = "persistence: {sharedStorageClass: fast}\n"
	for _, tc := range []struct {
		values     string
		have       []string
		deployment string
		want       float64
	}{
		{"", []string{live("m", 3)}, "m", 1},
		{shared + "autoscaling: {enabled: true}", []string{live("m", 3)}, "m", 3},
		{shared + "autoscaling: {enabled: true, minReplicas: 2}", nil, "m", 2},
		{shared + "keepReplicas: true\nreplicas: 2", []string{live("m", 3)}, "m", 3},
		{shared + "keepReplicas: true\nreplicas: 2", nil, "m", 2},
		{"keepReplicas: true", []string{live("m", 0)}, "m", 0},
		{shared + "keepReplicas: true\nreplicas: 4\nversions: {other: {enabled: true}}", []string{live("m", 3)}, "m-b", 1},
		{shared + "keepReplicas: true\nreplicas: 4\nversions: {slot: b, other: {enabled: true}}", []string{live("m", 3), live("m-b", 2)}, "m-b", 2},
		{shared + "autoscaling: {enabled: true}\nversions: {slot: b, other: {enabled: true}}", []string{live("m", 3), live("m-b", 2)}, "m", 3},
	} {
		if got := at(t, named(rendered(t, tc.values, tc.have...), "Deployment", tc.deployment), "spec", "replicas"); got != tc.want {
			t.Errorf("%s: %v pods of %s, want %v", tc.values, got, tc.deployment, tc.want)
		}
	}
}

// TestVLLMSaysWhichPictures tells the gateway what it is to let through.
func TestVLLMSaysWhichPictures(t *testing.T) {
	t.Parallel()
	for values, want := range map[string]interface{}{
		"": `{"maxMegabytes":0,"maxSidePixels":0,"offered":false}`,
		"imageInput: {offered: true, enabled: true, maxMegabytes: 10, maxSidePixels: 2048}": `{"maxMegabytes":10,"maxSidePixels":2048,"offered":true}`,
		"model: {kind: embedding}": nil,
	} {
		if got := at(t, named(rendered(t, values), "ConfigMap", "m-connection"), "data", "images"); got != want {
			t.Errorf("%q: the gateway is told %v, want %v", values, got, want)
		}
	}
}

func TestVLLMMarksTheVolume(t *testing.T) {
	t.Parallel()
	const mark = "models.petasus.io/models"
	old := func(models string) string {
		return "apiVersion: v1\nkind: PersistentVolumeClaim\nmetadata: {name: m-models, namespace: p, annotations: {" + models + "}}\nspec: {accessModes: [ReadWriteOnce], resources: {requests: {storage: 40Gi}}}"
	}
	for _, tc := range []struct {
		values, have string
		install      bool
		want         string
	}{
		{"", "", true, "Qwen/Qwen3-8B"},
		{"", old("a: b"), true, "Qwen/Qwen3-8B"},
		{"", old(mark + ": Qwen/Qwen3-8B"), true, "Qwen/Qwen3-8B"},
		{"", old(mark + ": a/b"), true, ""},
		{"persistence: {allowOtherModel: true}", old(mark + ": a/b"), true, "a/b,Qwen/Qwen3-8B"},
		{"", old(mark + ": a/b"), false, "a/b,Qwen/Qwen3-8B"},
	} {
		var have []string
		if tc.have != "" {
			have = []string{tc.have}
		}
		objs, err := renderOn(t, tc.values, tc.install, have...)
		if tc.want == "" {
			if err == nil || !strings.Contains(err.Error(), "has the model a/b, and not Qwen/Qwen3-8B") {
				t.Errorf("another model's volume: %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if got := at(t, one(t, objs, "PersistentVolumeClaim"), "metadata", "annotations", mark); got != tc.want {
			t.Errorf("%s on %q: the mark is %v, want %s", tc.values, tc.have, got, tc.want)
		}
	}
}

func TestVLLMPriorityClass(t *testing.T) {
	t.Parallel()
	class := func(name string) string {
		return "apiVersion: scheduling.k8s.io/v1\nkind: PriorityClass\nmetadata: {name: " + name + "}\nvalue: 100"
	}
	live := func(name, chart, class string) string {
		return "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: " + name + ", namespace: p, labels: {helm.sh/chart: " + chart + "}}\n" +
			"spec: {replicas: 1, template: {spec: {priorityClassName: '" + class + "'}}}"
	}
	const platforms, two = "petasus-model-server", "versions: {other: {enabled: true}}"
	now := "vllm-" + vllm(t).Metadata.Version
	for _, tc := range []struct {
		what, values string
		have         []string
		m, b         interface{}
	}{
		{"one of the values", "priorityClassName: inference", []string{class("inference"), class(platforms)}, "inference", nil},
		// Who may not read the classes sees none.
		{"one that cannot be seen", "priorityClassName: other", nil, "other", nil},
		{"a cluster without the platform's", "", []string{class("inference")}, nil, nil},
		{"an install", "", []string{class(platforms)}, platforms, nil},
		{"the next change of a model that has none", "replicas: 1", []string{class(platforms), live("m", now, "")}, nil, nil},
		{"the next change of one that has it", "replicas: 1", []string{class(platforms), live("m", now, platforms)}, platforms, nil},
		{"an upgrade, which starts the pods anew", "", []string{class(platforms), live("m", "vllm-1.3.0", "")}, platforms, nil},
		{"a class that is gone, which new pods could not have", "", []string{class("inference"), live("m", now, platforms)}, nil, nil},
		{"a new version beside one that has none", two, []string{class(platforms), live("m", "vllm-1.4.0", "")}, nil, platforms},
	} {
		objs := rendered(t, tc.values, tc.have...)
		if got := at(t, named(objs, "Deployment", "m"), "spec", "template", "spec", "priorityClassName"); got != tc.m {
			t.Errorf("%s: the class is %v, want %v", tc.what, got, tc.m)
		}
		if b := named(objs, "Deployment", "m-b"); b != nil {
			if got := at(t, b, "spec", "template", "spec", "priorityClassName"); got != tc.b {
				t.Errorf("%s: the class of the new version is %v, want %v", tc.what, got, tc.b)
			}
		}
	}
	if _, err := renderOn(t, "priorityClassName: other", false, class("inference")); err == nil || !strings.Contains(err.Error(), "no PriorityClass other") {
		t.Errorf("a class that is not there: %v", err)
	}
}

// A gateway keeps the calls of one conversation at one pod by the Service of the pods. It is there with several pods,
// and stays with one again until the gateway goes by the other one.
func TestVLLMServiceOfThePods(t *testing.T) {
	t.Parallel()
	const shared = "persistence: {sharedStorageClass: fast}\n"
	service := func(app string) string {
		return "apiVersion: v1\nkind: Service\nmetadata: {name: m-pods, namespace: p, labels: {app.kubernetes.io/instance: " + app + "}}"
	}
	for _, tc := range []struct {
		values         string
		have           []string
		service, named bool
	}{
		{"", nil, false, false},
		{"headlessService: {enabled: true}", nil, true, true},
		{shared + "replicas: 2", nil, true, true},
		{shared + "replicas: 2\nsameReplica: false", nil, true, false},
		{shared + "autoscaling: {enabled: true}", nil, true, true},
		{"autoscaling: {enabled: true, maxReplicas: 1}", nil, false, false},
		{shared + "keepReplicas: true", []string{"apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: m, namespace: p}\nspec: {replicas: 2}"}, true, true},
		{"", []string{service("m")}, true, false},
		{"", []string{service("another")}, false, false},
		{shared + "replicas: 2\nversions: {slot: b, other: {enabled: true}}", nil, true, true},
	} {
		objs := rendered(t, tc.values, tc.have...)
		svc := named(objs, "Service", "m-pods")
		if (svc != nil) != tc.service {
			t.Errorf("%q with %v: the Service of the pods: %v", tc.values, tc.have, svc)
		}
		address := at(t, named(objs, "ConfigMap", "m-connection"), "data", "podsURL")
		if (address == "http://m-pods.p.svc:8000/v1") != tc.named || !tc.named && address != nil {
			t.Errorf("%q with %v: podsURL is %v", tc.values, tc.have, address)
		}
	}
}

func TestVLLMEngineSettings(t *testing.T) {
	t.Parallel()
	const settings = `maxNumSeqs: 128
maxNumBatchedTokens: 1048576
priorityScheduling: true
gpuMemoryUtilization: 0.85
speculativeConfig: {method: ngram, num_speculative_tokens: 4, prompt_lookup_max: 4}
weightLoading: {streamer: true, concurrency: 8}`
	want := []string{"--max-num-seqs=128", "--max-num-batched-tokens=1048576", "--scheduling-policy=priority", "--gpu-memory-utilization=0.85",
		`--speculative-config={"method":"ngram","num_speculative_tokens":4,"prompt_lookup_max":4}`,
		"--load-format=runai_streamer", `--model-loader-extra-config={"concurrency":8}`}
	for name, text := range map[string]string{
		"at the top":   settings,
		"in overrides": profiles + "profile: long\noverrides:\n  " + strings.ReplaceAll(settings, "\n", "\n  "),
	} {
		args := argsOf(t, rendered(t, text), "m")
		for _, w := range want {
			if !slices.Contains(args, w) {
				t.Errorf("%s: no %s in %v", name, w, args)
			}
		}
	}
	// One's own change takes back what a profile has.
	off := argsOf(t, rendered(t, "profiles: {a: {maxNumSeqs: 8, speculativeConfig: {method: ngram, num_speculative_tokens: 4}, kvOffload: {sizeGiB: 9}}}\n"+
		"profile: a\noverrides: {maxNumSeqs: 0, speculativeConfig: {}, kvOffload: {sizeGiB: 0}}"), "m")
	for _, a := range off {
		if strings.HasPrefix(a, "--max-num-seqs") || strings.HasPrefix(a, "--spec") || strings.HasPrefix(a, "--scheduling") || strings.HasPrefix(a, "--kv") {
			t.Errorf("vLLM still gets %s", a)
		}
	}
	for _, values := range []string{"speculativeConfig: {method: suffix, num_speculative_tokens: 4}", "speculativeConfig: {method: ngram}",
		"speculativeConfig: {method: ngram, num_speculative_tokens: 4, model: a/b}", "gpuMemoryUtilization: 1.5", "maxNumSeqs: -1",
		"overrides: {maxNumSeqs: many}", "priorityScheduling: urgent", "replicas: 0"} {
		if _, err := renderVLLM(t, values); err == nil {
			t.Errorf("%s is taken", values)
		}
	}
}

func TestVLLMKVCacheOutsideTheGPU(t *testing.T) {
	t.Parallel()
	objs := rendered(t, "kvOffload: {sizeGiB: 256}")
	args := argsOf(t, objs, "m")
	if !slices.Contains(args, "--kv-offloading-size=256") || !slices.Contains(args, "--kv-offloading-backend=native") {
		t.Errorf("vLLM gets %v", args)
	}
	pod := at(t, named(objs, "Deployment", "m"), "spec", "template", "spec")
	resources, _ := json.Marshal(at(t, pod, "containers", 0, "resources"))
	if !strings.Contains(string(resources), `"limits":{"memory":"288Gi"}`) || !strings.Contains(string(resources), `"memory":"264Gi"`) {
		t.Errorf("the container has %s", resources)
	}
	if volumes, _ := json.Marshal(at(t, pod, "volumes")); !strings.Contains(string(volumes), `"sizeLimit":"264Gi"`) {
		t.Errorf("/dev/shm is not 264Gi: %s", volumes)
	}
	// With AI storage the memory is that of LMCache's server.
	storage := rendered(t, "kvOffload: {sizeGiB: 256, storage: {enabled: true, address: 'tcp://lmcache.ai.svc', extraArgs: [--mamba-cache-mode=align]}}")
	args = argsOf(t, storage, "m")
	i := slices.IndexFunc(args, func(a string) bool { return strings.HasPrefix(a, "--kv-transfer-config=") })
	if i < 0 || !strings.Contains(args[i], `"lmcache.mp.host":"tcp://lmcache.ai.svc"`) || !slices.Contains(args, "--mamba-cache-mode=align") ||
		slices.Contains(args, "--kv-offloading-size=256") {
		t.Errorf("vLLM gets %v", args)
	}
	for _, want := range []string{`"kv_load_failure_policy":"recompute"`, `"kv_connector_module_path":"petasus_lmcache"`} {
		if !strings.Contains(args[i], want) {
			t.Errorf("the connector has no %s: %s", want, args[i])
		}
	}
	// The script that starts vLLM leaves the connector out when its server is not there, so that the model answers.
	server := at(t, named(storage, "Deployment", "m"), "spec", "template", "spec", "containers", 0)
	if command, _ := json.Marshal(at(t, server, "command")); string(command) != `["python3","-P","/petasus/petasus_lmcache_start.py"]` {
		t.Errorf("the container runs %s", command)
	}
	env, _ := json.Marshal(at(t, server, "env"))
	if !strings.Contains(string(env), `{"name":"LMCACHE_API_KEY","valueFrom":{"secretKeyRef":{"key":"engine-key","name":"petasus-ai-storage","optional":true}}}`) ||
		!strings.Contains(string(env), `{"name":"LMCACHE_TRACK_USAGE","value":"false"}`) {
		t.Errorf("the container has %s", env)
	}
	if strings.Contains(string(env), "PETASUS_CACHE_") {
		t.Errorf("a model that shares with its workspace says more than before: %s", env)
	}
	for values, want := range map[string]string{
		"scope: service":                     `{"name":"PETASUS_CACHE_SCOPE","value":"p/m"},{"name":"PETASUS_CACHE_DAYS","value":"0"}`,
		"scope: project, retentionDays: 7":   `{"name":"PETASUS_CACHE_SCOPE","value":"p"},{"name":"PETASUS_CACHE_DAYS","value":"7"}`,
		"scope: workspace, retentionDays: 1": `{"name":"PETASUS_CACHE_SCOPE","value":""},{"name":"PETASUS_CACHE_DAYS","value":"1"}`,
	} {
		scoped := rendered(t, "kvOffload: {storage: {enabled: true, address: 'tcp://lmcache.ai.svc', "+values+"}}")
		env, _ := json.Marshal(at(t, named(scoped, "Deployment", "m"), "spec", "template", "spec", "containers", 0, "env"))
		if !strings.Contains(string(env), want) {
			t.Errorf("%s: %s", values, env)
		}
	}
	if code, _ := at(t, named(storage, "ConfigMap", "m-files"), "data", "petasus_lmcache_start.py").(string); !strings.Contains(code, `os.execvp("vllm", ["vllm", "serve", *args])`) {
		t.Error("the script is not in the ConfigMap")
	}
	if without, _ := json.Marshal(at(t, named(objs, "Deployment", "m"), "spec", "template")); strings.Contains(strings.ToLower(string(without)), "lmcache") {
		t.Errorf("a model without AI storage has something of it: %s", without)
	}
	limits, _ := json.Marshal(at(t, named(storage, "Deployment", "m"), "spec", "template", "spec", "containers", 0, "resources", "limits"))
	if string(limits) != `{"memory":"32Gi"}` {
		t.Errorf("the container has %s", limits)
	}
	for values, refusal := range map[string]string{
		"kvOffload: {storage: {enabled: true}}":                                               "kvOffload.storage.address",
		"kvOffload: {sizeGiB: 1}\nshmSize: 512Mi":                                             "shmSize is in Gi or Ti",
		"kvOffload: {storage: {enabled: true, address: 'tcp://a', extraArgs: [--api-key=x]}}": "kvOffload.storage.extraArgs has --api-key",
	} {
		if _, err := renderVLLM(t, values); err == nil || !strings.Contains(err.Error(), refusal) {
			t.Errorf("%s: %v, want %q", values, err, refusal)
		}
	}
}

func TestVLLMPictures(t *testing.T) {
	t.Parallel()
	const model = "modelDefaults: {extraArgs: [--language-model-only]OFFERED}\nprofiles: {a: {maxModelLen: 1024}}\nprofile: a\noverrides: {imageInput: {enabled: true}}"
	if _, err := renderVLLM(t, strings.Replace(model, "OFFERED", "", 1)); err == nil || !strings.Contains(err.Error(), "has not passed its test with pictures") {
		t.Errorf("a model that is not tested: %v", err)
	}
	args := argsOf(t, rendered(t, strings.Replace(model, "OFFERED", ", imageInput: {offered: true}", 1)), "m")
	// vLLM takes the last of two.
	want := []string{"--language-model-only", "--no-language-model-only", `--limit-mm-per-prompt={"audio":0,"image":4,"video":0}`, "--allowed-media-domains=nowhere.invalid"}
	if !slices.Equal(args[len(args)-4:], want) {
		t.Errorf("vLLM gets %v", args)
	}
	if _, err := renderVLLM(t, "imageInput: {enabled: true}\nextraArgs: --allowed-media-domains=a.com"); err == nil {
		t.Error("an address outside is allowed again")
	}
	// Without the chart's pictures, a limit of one's own stays.
	rendered(t, "extraArgs: --allowed-media-domains=a.com")
}

func vllmFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "charts", "vllm", "files", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestVLLMRefusedArguments(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("testdata/vllm-0.36.0-options.txt")
	if err != nil {
		t.Fatal(err)
	}
	var options []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "-") {
			options = append(options, line)
		}
	}
	refused := map[string]bool{}
	for _, r := range at(t, parse(t, "list:\n"+vllmFile(t, "refused-args.yaml")), "list").([]interface{}) {
		for _, a := range at(t, r, "args").([]interface{}) {
			if !slices.Contains(options, a.(string)) {
				t.Errorf("vLLM has no %v", a)
			}
			if at(t, r, "in") != "all" {
				continue
			}
			refused[a.(string)] = true
			if on, ok := strings.CutPrefix(a.(string), "--enable-"); ok {
				refused["--disable-"+on], refused["--no-enable-"+on] = true, true
			} else if long, ok := strings.CutPrefix(a.(string), "--"); ok {
				refused["--no-"+long] = true
			}
		}
	}
	ch := vllm(t)
	try := func(arg string) error {
		_, err := charts.Render(ch, "m", "p", values{"extraArgs": []interface{}{arg}})
		return err
	}
	// Each argument of vLLM's by its own name: those of the list and no other.
	for _, o := range options {
		if err := try(o); (err != nil) != refused[o] {
			t.Errorf("%s: refused %v, want %v: %v", o, err != nil, refused[o], err)
		}
	}
	for _, arg := range []string{"--max_num_seqs=8", "--max-num-s=8", "--api_key=secret", "--api-k=secret", "--Api-Key=secret", "--config=/models/c.yaml", "--conf",
		"--speculative-config.method=suffix", "--speculative_config.model", "--kv_transfer_config.kv_connector", "-tp=2", "-tp", "-t", "-s", "-sc.method", "-n2", "-r=1",
		"--no-enable-lora", "--disable-lora", "--$(NAME)", "$(ALL)", "--api-key$(X)", "--"} {
		err := try(arg)
		if err == nil {
			t.Errorf("%s is taken", arg)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("the message has the key: %v", err)
		}
	}
	for _, arg := range []string{"--chat-template=$(TEMPLATE)", "--seed=-1", "-1", "--enable-prefix-caching", "--no-enable-prefix-caching", "--quantization=fp8", "--tool-call-parser=hermes"} {
		if err := try(arg); err != nil {
			t.Errorf("%s: %v", arg, err)
		}
	}
	// What the model file sets is not for the user to change.
	for _, arg := range []string{"--tool-call-parser=x", "--no-language-model-only", "-qfp8", "-q", "--quantization", "--allowed_media_domains=a"} {
		_, err := renderVLLM(t, profiles+"profile: standard\noverrides: {extraArgs: ['"+arg+"']}")
		if err == nil || !strings.Contains(err.Error(), "overrides.extraArgs has -") {
			t.Errorf("%s in overrides: %v", arg, err)
		}
	}
	for _, name := range []string{"VLLM_API_KEY", "VLLM_SERVER_DEV_MODE", "VLLM_ALLOW_RUNTIME_LORA_UPDATING"} {
		if _, err := renderVLLM(t, "extraEnv: [{name: "+name+", value: secret}]"); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestVLLMTwoVersions(t *testing.T) {
	t.Parallel()
	const before = "maxNumSeqs: 8\nkeepReplicas: true\nversions: {other: {enabled: true, values: {maxNumSeqs: 16, image: {tag: v9}}}}"
	const after = "maxNumSeqs: 16\nimage: {tag: v9}\nkeepReplicas: true\nversions: {slot: b, other: {enabled: true, values: {maxNumSeqs: 8, image: {tag: v0.36.0}}}}"
	a, b := rendered(t, before), rendered(t, after)
	for _, name := range []string{"m", "m-b"} {
		if podTemplate(t, a, name) != podTemplate(t, b, name) {
			t.Errorf("the swap restarts %s", name)
		}
	}
	if args := argsOf(t, a, "m-b"); !slices.Contains(args, "--max-num-seqs=16") {
		t.Errorf("the other version gets %v", args)
	}
	alone := rendered(t, "maxNumSeqs: 16\nimage: {tag: v9}\nversions: {slot: b}")
	if podTemplate(t, alone, "m-b") != podTemplate(t, a, "m-b") {
		t.Error("the end of the change restarts the new version")
	}
	if named(alone, "Deployment", "m") != nil || named(alone, "Service", "m-b") != nil {
		t.Error("the old version is still there")
	}
	states := map[string][]charts.Object{"before": a, "after": b, "alone": alone, "pods": rendered(t, "headlessService: {enabled: true}")}
	// Whom each Service leads to, by the labels of the pods.
	for _, tc := range []struct{ state, service, pods string }{
		{"before", "m", "m"}, {"before", "m-a", "m"}, {"before", "m-b", "m-b"},
		{"after", "m", "m-b"}, {"after", "m-a", "m"}, {"after", "m-b", "m-b"},
		{"alone", "m", "m-b"}, {"pods", "m-pods", "m"},
	} {
		selector := at(t, named(states[tc.state], "Service", tc.service), "spec", "selector").(map[string]interface{})
		for _, o := range states[tc.state] {
			if o.Kind() != "Deployment" {
				continue
			}
			if got := hasLabels(selector, at(t, o, "spec", "template", "metadata", "labels")); got != (o.Name() == tc.pods) {
				t.Errorf("%s: the Service %s leads to %s: %v", tc.state, tc.service, o.Name(), got)
			}
		}
	}
	for state, objs := range states {
		for _, o := range objs {
			if o.Kind() != "Deployment" {
				continue
			}
			pod := at(t, o, "spec", "template", "metadata", "labels")
			// Prometheus reads each pod through one Service alone.
			n := 0
			for _, m := range objs {
				for _, s := range objs {
					if m.Kind() == "ServiceMonitor" && s.Kind() == "Service" && hasLabels(at(t, m, "spec", "selector", "matchLabels"), at(t, s, "metadata", "labels")) &&
						hasLabels(at(t, s, "spec", "selector"), pod) {
						n++
					}
				}
			}
			if n != 1 {
				t.Errorf("%s: the metrics of %s come %d times", state, o.Name(), n)
			}
			if p := named(objs, "NetworkPolicy", o.Name()); p == nil || !hasLabels(at(t, p, "spec", "podSelector", "matchLabels"), pod) {
				t.Errorf("%s: %s has no network policy", state, o.Name())
			}
			slot := at(t, o, "metadata", "labels", "models.petasus.io/version-slot")
			if want := map[string]interface{}{"m": "a", "m-b": "b"}[o.Name()]; state != "pods" && slot != want || state == "pods" && slot != nil {
				t.Errorf("%s: the slot of %s is %v", state, o.Name(), slot)
			}
		}
	}
	var list []struct {
		Slot, Deployment, Service, BaseURL, Model string
		Current                                   bool
	}
	if err := json.Unmarshal([]byte(at(t, named(b, "ConfigMap", "m-connection"), "data", "versions").(string)), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Slot != "b" || !list[0].Current || list[0].Deployment != "m-b" || list[1].BaseURL != "http://m-a.p.svc:8000/v1" || list[1].Current {
		t.Errorf("the versions are %+v", list)
	}
}

func hasLabels(selector, labels interface{}) bool {
	have, _ := labels.(map[string]interface{})
	for k, v := range selector.(map[string]interface{}) {
		if have[k] != v {
			return false
		}
	}
	return true
}

func TestVLLMVersionsShareAVolume(t *testing.T) {
	t.Parallel()
	other := func(top, values string) string {
		return top + "\nversions: {other: {enabled: true, values: {" + values + "}}}"
	}
	objs := rendered(t, other("model: {revision: v1}\npersistence: {sharedStorageClass: fast}", "model: {id: a/b, revision: v2}"))
	if got := at(t, one(t, objs, "PersistentVolumeClaim"), "metadata", "annotations", "models.petasus.io/models"); got != "Qwen/Qwen3-8B,a/b" {
		t.Errorf("the mark is %v", got)
	}
	if got := argsOf(t, objs, "m-b")[0]; got != "/models/a/b@v2" {
		t.Errorf("the other model is at %s", got)
	}
	for _, tc := range []struct {
		values string
		good   bool
	}{
		// On a volume of its own.
		{other("model: {revision: v1}", "model: {revision: v2}"), true},
		{other("model: {revision: v1}\npersistence: {existingClaim: mine}", "model: {revision: v2}"), false},
		{other("model: {revision: v1}\npersistence: {existingClaim: mine, perRevision: true}", "model: {revision: v2}"), true},
		{other("model: {revision: v1}\npersistence: {existingClaim: mine}", "maxNumSeqs: 8"), true},
		{other("", "model: {trustRemoteCode: true}"), false},
		{other("", "extraArgs: --api-key=x"), false},
		{other("", "replicas: 2"), false},
	} {
		if _, err := renderVLLM(t, tc.values); (err == nil) != tc.good {
			t.Errorf("%s: %v", tc.values, err)
		}
	}
}

func TestVLLMAutoscaling(t *testing.T) {
	t.Parallel()
	const on = "persistence: {sharedStorageClass: fast}\nautoscaling: {enabled: true, minReplicas: 2, scaleUp: {afterSeconds: 90}, schedules: [{days: Mon-Fri, from: '08:00', to: '20:00', minReplicas: 3}]}\n"
	objs := rendered(t, on)
	hpa := one(t, objs, "HorizontalPodAutoscaler")
	if at(t, hpa, "spec", "minReplicas") != float64(2) || at(t, hpa, "spec", "maxReplicas") != float64(4) || at(t, hpa, "spec", "scaleTargetRef", "name") != "m" {
		t.Errorf("the autoscaler is %v", hpa["spec"])
	}
	metric := at(t, hpa, "spec", "metrics", 0, "external", "metric")
	rule := at(t, one(t, objs, "PrometheusRule"), "spec", "groups", 0, "rules", 0)
	if at(t, metric, "name") != at(t, rule, "record") || at(t, metric, "selector", "matchLabels", "service") != at(t, rule, "labels", "service") {
		t.Errorf("the autoscaler asks for %v, and the rule makes %v", metric, rule)
	}
	if up := at(t, hpa, "spec", "behavior", "scaleUp"); at(t, up, "stabilizationWindowSeconds") != float64(90) || at(t, up, "policies", 0, "value") != float64(1) {
		t.Errorf("up by %v", up)
	}
	if got := at(t, hpa, "metadata", "annotations", "models.petasus.io/schedules"); got != `[{"days":"Mon-Fri","from":"08:00","minReplicas":3,"to":"20:00"}]` {
		t.Errorf("the schedules are %v", got)
	}
	slotB := rendered(t, on+"versions: {slot: b}")
	if got := at(t, one(t, slotB, "HorizontalPodAutoscaler"), "spec", "scaleTargetRef", "name"); got != "m-b" {
		t.Errorf("in the slot b it scales %v", got)
	}
	if expr := at(t, one(t, slotB, "PrometheusRule"), "spec", "groups", 0, "rules", 0, "expr").(string); !strings.Contains(expr, `deployment="m-b"`) || !strings.Contains(expr, `service="m"`) {
		t.Errorf("in the slot b it goes by %s", expr)
	}
	// The requests that wait add no pod while one is starting.
	if expr := at(t, rule, "expr").(string); !strings.Contains(expr, ` / 5) > 1
  unless sum(kube_deployment_spec_replicas{namespace="p",deployment="m"}) > sum(kube_deployment_status_replicas_ready{namespace="p",deployment="m"})`) {
		t.Errorf("it goes by %s", expr)
	}
	// An upgrade in a time of a schedule keeps the minimum that the controller has set.
	noSchedule := on[:strings.Index(on, ", schedules")] + "}\n"
	for _, tc := range []struct {
		values     string
		live, want float64
	}{{on, 3, 3}, {on, 1, 2}, {on, 9, 4}, {on, 0, 2}, {noSchedule, 3, 2}} {
		var have []string
		if tc.live > 0 {
			have = []string{fmt.Sprintf("apiVersion: autoscaling/v2\nkind: HorizontalPodAutoscaler\nmetadata: {name: m, namespace: p}\nspec: {minReplicas: %v}", tc.live)}
		}
		h := one(t, rendered(t, tc.values, have...), "HorizontalPodAutoscaler")
		if got := at(t, h, "spec", "minReplicas"); got != tc.want {
			t.Errorf("%s with %v: the minimum is %v, want %v", tc.values, tc.live, got, tc.want)
		}
		if got := at(t, h, "metadata", "annotations", "models.petasus.io/min-replicas"); got != "2" {
			t.Errorf("the values' minimum is written as %v", got)
		}
	}
	// While two versions run, one program sets both numbers.
	for _, o := range rendered(t, on+"versions: {other: {enabled: true}}") {
		if o.Kind() == "HorizontalPodAutoscaler" || o.Kind() == "PrometheusRule" {
			t.Errorf("there is a %s", o.Kind())
		}
	}
	for _, values := range []string{on + "metrics: {enabled: false}", strings.Replace(on, "minReplicas: 2", "minReplicas: 5", 1), strings.Replace(on, "minReplicas: 3", "minReplicas: 9", 1),
		strings.Replace(on, "08:00", "8:00", 1), strings.Replace(on, "Mon-Fri", "Weekdays", 1)} {
		if _, err := renderVLLM(t, values); err == nil {
			t.Errorf("%s is taken", values)
		}
	}
}

func TestVLLMAdapters(t *testing.T) {
	t.Parallel()
	objs := rendered(t, "adapters: {list: [{name: legal, path: adapters/legal}], maxRank: 32}")
	pod := at(t, named(objs, "Deployment", "m"), "spec", "template", "spec")
	if got := at(t, pod, "initContainers", 2, "name"); got != "adapters" {
		t.Errorf("the last init container is %v", got)
	}
	if args := argsOf(t, objs, "m"); !strings.HasPrefix(args[0], `exec vllm serve "$@" `) || args[2] != "/models/Qwen/Qwen3-8B" {
		t.Errorf("vLLM is started with %v", args)
	}
	if got := at(t, named(objs, "ConfigMap", "m-connection"), "data", "adapters"); got != `["legal"]` {
		t.Errorf("the connection has %v", got)
	}
	for _, values := range []string{
		"adapters: {list: [{name: a, path: ../x}]}", "adapters: {list: [{name: a, path: /x}]}", "adapters: {list: [{name: a, path: x/../../y}]}",
		"adapters: {list: [{name: 'a b', path: x}]}", "adapters: {list: [{name: a, path: 'x $(id)'}]}", "adapters: {list: [{name: a, path: x}, {name: a, path: y}]}",
		"adapters: {list: [{name: base, path: x}]}\nmodel: {servedName: base}", "adapters: {list: [{name: a, path: x}], maxRank: 20}",
		"adapters: {list: [{name: a, path: x}]}\nmodel: {image: 'r/m:1'}",
		"adapters: {list: [{name: a, path: x}]}\nmodel: {trustRemoteCode: true, revision: " + commit + "}",
	} {
		if _, err := renderVLLM(t, values); err == nil {
			t.Errorf("%s is taken", values)
		}
	}
}

// Adapters that come and go while vLLM runs: the list is no part of the pods, and their addresses are the pod's alone.
func TestVLLMLiveAdapters(t *testing.T) {
	t.Parallel()
	const live = "adapters: {live: true, claim: loras, list: %s}"
	objs := rendered(t, fmt.Sprintf(live, "[{name: legal, path: l}]"))
	pod := at(t, named(objs, "Deployment", "m"), "spec", "template")
	if other := at(t, named(rendered(t, fmt.Sprintf(live, "[]")), "Deployment", "m"), "spec", "template"); !reflect.DeepEqual(pod, other) {
		t.Error("a change of the list starts the pods anew")
	}
	if got := at(t, named(objs, "ConfigMap", "m-adapters"), "data", "adapters.json"); got != `[{"name":"legal","path":"l"}]` {
		t.Errorf("the list is %v", got)
	}
	if got := at(t, named(objs, "ConfigMap", "m-connection"), "data", "adaptersLive"); got != "true" {
		t.Errorf("the connection says %v", got)
	}
	text, _ := json.Marshal(pod)
	for _, want := range []string{`"name":"adapters-live"`, `"name":"VLLM_ALLOW_RUNTIME_LORA_UPDATING","value":"True"`, `"name":"m-adapters"`, `"name":"ADAPTER_LIST"`} {
		if !strings.Contains(string(text), want) {
			t.Errorf("the pod has no %s", want)
		}
	}
	for _, values := range []string{"", "adapters: {list: [{name: legal, path: l}]}"} {
		objs := rendered(t, values)
		if text, _ := json.Marshal(objs); strings.Contains(string(text), "adapters-live") || strings.Contains(string(text), "RUNTIME_LORA") || strings.Contains(string(text), "m-adapters") {
			t.Errorf("without live, %q has parts of it", values)
		}
	}
	for _, values := range []string{"speculativeConfig: {method: ngram, num_speculative_tokens: 3}\n", "model: {trustRemoteCode: true, revision: " + commit + "}\n"} {
		if _, err := renderVLLM(t, values+"adapters: {live: true}"); err == nil {
			t.Errorf("%s is taken", values)
		}
	}
	if _, err := renderVLLM(t, "extraEnv: [{name: VLLM_ALLOW_RUNTIME_LORA_UPDATING, value: 'True'}]"); err == nil {
		t.Error("the addresses can be opened without what closes them to others")
	}
}

// checkAdapters runs the check of the init container. Without vLLM it says less.
func checkAdapters(t *testing.T, volume, args string, list []map[string]string) (served []string, refused map[string]string, message string) {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3")
	}
	adapters, _ := json.Marshal(list)
	run := exec.Command(python, "-I", "-c", vllmFile(t, "check-adapters.py"), filepath.Join(volume, "model"))
	run.Env = []string{"PATH=" + os.Getenv("PATH"), "ADAPTERS=" + string(adapters), "ADAPTER_ROOT=" + volume, "ADAPTER_ARGS=" + args,
		"ADAPTER_MAX_RANK=16", "ADAPTER_MAX_LORAS=1", "MODEL_ID=Qwen/Qwen3-8B"}
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	message = lines[len(lines)-1]
	var said struct {
		Served  []string
		Refused []struct{ Name, Code string }
	}
	if err := json.Unmarshal([]byte(message), &said); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	refused = map[string]string{}
	for _, r := range said.Refused {
		refused[r.Name] = r.Code
	}
	return said.Served, refused, message
}

func TestVLLMChecksAdapters(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// file is one of weights with these tensors, each of F32.
	file := func(tensors map[string][]int) string {
		head, end := map[string]interface{}{}, 0
		for name, shape := range tensors {
			size := 4
			for _, n := range shape {
				size *= n
			}
			head[name] = map[string]interface{}{"dtype": "F32", "shape": shape, "data_offsets": []int{end, end + size}}
			end += size
		}
		header, err := json.Marshal(head)
		if err != nil {
			t.Fatal(err)
		}
		return string(binary.LittleEndian.AppendUint64(nil, uint64(len(header)))) + string(header) + strings.Repeat("\x00", end)
	}
	lora := func(module string, rank, in, out int) map[string][]int {
		return map[string][]int{"base_model.model.model.layers.0." + module + ".lora_A.weight": {rank, in}, "base_model.model.model.layers.0." + module + ".lora_B.weight": {out, rank}}
	}
	of := func(name, config, weights string) {
		write("volume/"+name+"/adapter_config.json", config)
		write("volume/"+name+"/adapter_model.safetensors", weights)
	}
	adapter := func(name, config string, size int) { of(name, config, file(lora("self_attn.q_proj", 8, size, 32))) }
	const good = `{"peft_type": "LORA", "base_model_name_or_path": "Qwen/Qwen3-8B", "r": 8}`
	write("volume/model/config.json", `{"hidden_size": 64}`)
	write("volume/model/model.safetensors", file(map[string][]int{"model.layers.0.self_attn.q_proj.weight": {32, 64}, "model.layers.0.input_layernorm.weight": {64}}))
	adapter("good", good, 64)
	adapter("copied", strings.Replace(good, "Qwen/Qwen3-8B", "/mnt/qwen3-8b/", 1), 64)
	adapter("other", strings.Replace(good, "Qwen/Qwen3-8B", "meta/Llama", 1), 64)
	adapter("renamed", strings.Replace(good, "Qwen/Qwen3-8B", "my-base", 1), 64)
	adapter("rank", strings.Replace(good, `"r": 8`, `"r": 8, "rank_pattern": {"x": 64}`, 1), 64)
	adapter("dora", strings.Replace(good, `"r": 8`, `"r": 8, "use_dora": true`, 1), 64)
	adapter("prompt", strings.Replace(good, "LORA", "PROMPT_TUNING", 1), 64)
	adapter("size", good, 128)
	adapter("broken", "{", 64)
	whole := file(lora("self_attn.q_proj", 8, 64, 32))
	of("cut", good, whole[:len(whole)-9])
	of("out", good, file(lora("self_attn.q_proj", 8, 64, 48)))
	of("module", good, file(lora("self_attn.query_key_value", 8, 64, 32)))
	of("norm", good, file(lora("input_layernorm", 8, 64, 64)))
	of("half", good, file(map[string][]int{"base_model.model.model.layers.0.self_attn.q_proj.lora_A.weight": {8, 64}}))
	of("name", good, file(map[string][]int{"base_model.model.model.layers.0.self_attn.q_proj.weight": {32, 64}}))
	of("hidden-rank", good, file(lora("self_attn.q_proj", 64, 64, 32)))
	write("volume/pickle/adapter_config.json", good)
	write("volume/pickle/adapter_model.bin", "x")
	adapter("../outside", good, 64)
	if err := os.Symlink("../outside", filepath.Join(dir, "volume/link")); err != nil {
		t.Fatal(err)
	}
	var list []map[string]string
	for _, name := range []string{"good", "copied", "other", "renamed", "rank", "dora", "prompt", "size", "broken", "cut", "out", "module", "norm", "half", "name", "hidden-rank", "pickle", "link", "none"} {
		a := map[string]string{"name": name, "path": name}
		if name == "renamed" {
			a["baseModel"] = "my-base"
		}
		list = append(list, a)
	}
	served, refused, _ := checkAdapters(t, filepath.Join(dir, "volume"), filepath.Join(dir, "args"), list)
	if !slices.Equal(served, []string{"good", "copied", "renamed"}) {
		t.Errorf("served are %v", served)
	}
	want := map[string]string{"other": "baseModel", "rank": "rank", "dora": "dora", "prompt": "kind", "size": "size", "out": "size", "broken": "unreadable", "cut": "unreadable", "half": "unreadable",
		"module": "unsupported", "norm": "unsupported", "name": "unsupported", "hidden-rank": "rank", "pickle": "format",
		"link": "outside", "none": "missing"}
	for name, code := range want {
		if refused[name] != code {
			t.Errorf("%s: %q, want %s", name, refused[name], code)
		}
	}
	args, _ := os.ReadFile(filepath.Join(dir, "args"))
	if !strings.HasPrefix(string(args), "--enable-lora\n--max-lora-rank=16\n--max-loras=1\n--max-cpu-loras=3\n--lora-modules\ngood=") {
		t.Errorf("vLLM gets %s", args)
	}
	// None is left: vLLM gets nothing for adapters.
	checkAdapters(t, filepath.Join(dir, "volume"), filepath.Join(dir, "args"), []map[string]string{{"name": "x", "path": "none"}})
	if args, _ := os.ReadFile(filepath.Join(dir, "args")); len(args) > 0 {
		t.Errorf("vLLM gets %s", args)
	}
}

// On a shared volume one pod downloads, and the next finds the model there.
func TestVLLMDownloadsOnce(t *testing.T) {
	t.Parallel()
	flock, err := exec.LookPath("flock")
	if err != nil {
		t.Skip("no flock")
	}
	script := at(t, named(rendered(t, "persistence: {sharedStorageClass: fast}"), "Deployment", "m"), "spec", "template", "spec", "initContainers", 0, "args", 0).(string)
	dir := t.TempDir()
	script = strings.ReplaceAll(script, "/models/", dir+"/models/")
	if err := os.WriteFile(filepath.Join(dir, "hf"), []byte("#!/bin/sh\necho x >> "+dir+"/asked\nsleep 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var runs []*exec.Cmd
	for range 3 {
		run := exec.Command("sh", "-euc", script, "download")
		run.Env = []string{"PATH=" + dir + ":" + filepath.Dir(flock) + ":/usr/bin:/bin", "MODEL_ID=a/b", "MODEL_REVISION=v1"}
		if err := run.Start(); err != nil {
			t.Fatal(err)
		}
		runs = append(runs, run)
	}
	for _, run := range runs {
		if err := run.Wait(); err != nil {
			t.Error(err)
		}
	}
	if asked, _ := os.ReadFile(filepath.Join(dir, "asked")); string(asked) != "x\n" {
		t.Errorf("downloaded %d times", len(asked)/2)
	}
	if mark, _ := os.ReadFile(filepath.Join(dir, "models/a/b@v1/.downloaded")); string(mark) != "a/b@v1\n" {
		t.Errorf("the mark is %q", mark)
	}
}

// A version whose model is another one gets its pod, and so its GPU, when the model is there.
func TestVLLMDownloadsFirst(t *testing.T) {
	t.Parallel()
	const other = "\nversions: {other: {enabled: true, downloadFirst: true, values: {model: {revision: v2}}}}"
	objs, err := renderVLLM(t, "persistence: {sharedStorageClass: nfs}"+other)
	if err != nil {
		t.Fatal(err)
	}
	job := one(t, objs, "Job")
	second := named(objs, "Deployment", "m-b")
	if at(t, second, "spec", "replicas") != 0.0 && at(t, second, "spec", "replicas") != 0 {
		t.Errorf("the second version has %v pods", at(t, second, "spec", "replicas"))
	}
	if got := at(t, second, "metadata", "annotations", "models.petasus.io/download-job"); got != job.Name() {
		t.Errorf("the annotation names %v, and the Job is %s", got, job.Name())
	}
	pod := at(t, job, "spec", "template", "spec").(map[string]interface{})
	if pod["resourceClaims"] != nil {
		t.Error("the download takes a GPU")
	}
	ours := at(t, job, "spec", "template", "spec", "containers", 0)
	theirs := at(t, second, "spec", "template", "spec", "initContainers", 0)
	if !reflect.DeepEqual(ours, theirs) {
		t.Errorf("the Job downloads otherwise than the pod would:\n%v\n%v", ours, theirs)
	}
	if got := at(t, named(objs, "Deployment", "m"), "metadata", "annotations"); got != nil {
		t.Errorf("the first version has the annotations %v", got)
	}

	// On a volume for one node the pod's own node has to have it.
	if objs, err = renderVLLM(t, "persistence: {storageClass: local, perRevision: true}"+other); err != nil {
		t.Fatal(err)
	}
	for _, o := range objs {
		if o.Kind() == "Job" {
			t.Error("a Job downloads to a volume for one node")
		}
	}
	if got := at(t, named(objs, "Deployment", "m-b"), "spec", "replicas"); got == 0 || got == 0.0 {
		t.Error("nobody would give the second version its pod")
	}
}

// The images of both versions are kept on the nodes with GPUs, by pods that take none.
func TestVLLMPrefetch(t *testing.T) {
	t.Parallel()
	objs, err := renderVLLM(t, "prefetch: {enabled: true}\nmodel: {image: registry.example.com/models/x:1}\nversions: {other: {enabled: true, values: {image: {tag: v0.37.0}, nodeSelector: {disk: fast}}}}")
	if err != nil {
		t.Fatal(err)
	}
	spec := at(t, one(t, objs, "DaemonSet"), "spec", "template", "spec").(map[string]interface{})
	var images []string
	for _, c := range spec["containers"].([]interface{}) {
		images = append(images, c.(map[string]interface{})["image"].(string))
	}
	if len(images) != 2 || !strings.HasSuffix(images[1], ":v0.37.0") {
		t.Errorf("the images are %v", images)
	}
	if volumes, _ := spec["volumes"].([]interface{}); len(volumes) != 2 || spec["resourceClaims"] != nil {
		t.Errorf("the volumes are %v, the claims %v", volumes, spec["resourceClaims"])
	}
	if got := spec["nodeSelector"]; !reflect.DeepEqual(got, map[string]interface{}{"nvidia.com/gpu.present": "true"}) {
		t.Errorf("the nodes are %v", got)
	}
}
