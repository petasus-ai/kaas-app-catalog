package catalog

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
)

func lmcache(t *testing.T, text string, objects ...string) ([]charts.Object, error) {
	t.Helper()
	ch := load(t).Charts["lmcache"]
	if ch == nil {
		t.Fatal("no chart lmcache")
	}
	return renderChartOn(t, ch, text, true, objects...)
}

func lmcacheOK(t *testing.T, text string, objects ...string) []charts.Object {
	t.Helper()
	objs, err := lmcache(t, text, objects...)
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return objs
}

func asJSON(t *testing.T, v interface{}) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// containerOf is the one container of a workload, and its arguments.
func containerOf(t *testing.T, objs []charts.Object, kind, name string) (interface{}, []string) {
	t.Helper()
	c := at(t, named(objs, kind, name), "spec", "template", "spec", "containers", 0)
	var args []string
	for _, a := range at(t, c, "args").([]interface{}) {
		args = append(args, a.(string))
	}
	return c, args
}

func directoryOf(t *testing.T, objs []charts.Object) string {
	t.Helper()
	_, args := containerOf(t, objs, "Deployment", "m-coordinator")
	dir := strings.TrimPrefix(args[0], "--path=")
	_, server := containerOf(t, objs, "DaemonSet", "m")
	i := slices.IndexFunc(server, func(a string) bool { return strings.HasPrefix(a, "--l2-adapter=") })
	if i < 0 || !strings.Contains(server[i], fmt.Sprintf(`"base_path":%q`, dir)) {
		t.Fatalf("the coordinator keeps %s, and the servers write by %v", dir, server)
	}
	return dir
}

func secretOf(name, key, value string) string {
	return fmt.Sprintf("{apiVersion: v1, kind: Secret, metadata: {name: %s, namespace: p}, data: {%s: %s}}", name, key, base64.StdEncoding.EncodeToString([]byte(value)))
}

// Who holds which key. With the volume and the master key all that people asked can be read.
func TestLMCacheKeys(t *testing.T) {
	t.Parallel()
	objs := lmcacheOK(t, "")
	for _, o := range objs {
		text := asJSON(t, o)
		if strings.Contains(text, `"secretName":"m-master-key"`) != (o.Kind() == "DaemonSet") {
			t.Errorf("%s %s: only the servers have the master key", o.Kind(), o.Name())
		}
		if o.Kind() == "Deployment" && (strings.Contains(text, "engine-key") || !strings.Contains(text, `"key":"coordinator-key"`)) {
			t.Errorf("the coordinator has the models' key: %s", text)
		}
		if o.Kind() != "Secret" {
			continue
		}
		if at(t, o, "metadata", "annotations", "helm.sh/resource-policy") != "keep" {
			t.Errorf("%s goes with the release, and the next one could not read the cache", o.Name())
		}
		for _, value := range at(t, o, "data").(map[string]interface{}) {
			if key, _ := base64.StdEncoding.DecodeString(value.(string)); len(key) < 44 {
				t.Errorf("%s has a key of %d characters, and 32 random bytes are 44", o.Name(), len(key))
			}
			for _, other := range objs {
				if key, _ := base64.StdEncoding.DecodeString(value.(string)); other.Kind() != "Secret" && strings.Contains(asJSON(t, other), string(key)) {
					t.Errorf("%s %s has a key in it", other.Kind(), other.Name())
				}
			}
		}
	}
	// The order says which key opens the servers' HTTP port (files/petasus_server.py).
	_, args := containerOf(t, objs, "DaemonSet", "m")
	if i := slices.Index(args, "--api-key-file=/keys/coordinator-key"); i < 0 || args[i+1] != "--api-key-file=/keys/engine-key" {
		t.Errorf("the keys are not in their order: %v", args)
	}
}

// Another master key, and encryption or none, have directories of their own: nothing is read with the wrong key.
func TestLMCacheDirectories(t *testing.T) {
	t.Parallel()
	first, second := secretOf("m-master-key", "key-1", "one"), secretOf("m-master-key", "key-1", "two")
	a, b := directoryOf(t, lmcacheOK(t, "", first)), directoryOf(t, lmcacheOK(t, "", second))
	if a == b || a != directoryOf(t, lmcacheOK(t, "", first)) || !regexp.MustCompile(`^/volume/petasus-cache-[0-9a-f]{12}$`).MatchString(a) {
		t.Errorf("the directories are %s and %s", a, b)
	}
	if next := directoryOf(t, lmcacheOK(t, "encryption: {keyVersion: 2}", first)); next == a {
		t.Error("a new version of the key goes on in the same directory")
	}
	objs := lmcacheOK(t, "encryption: {enabled: false}", first)
	if dir := directoryOf(t, objs); dir != "/volume/petasus-cache-plain" {
		t.Errorf("without encryption it writes to %s", dir)
	}
	if text := asJSON(t, named(objs, "DaemonSet", "m")); strings.Contains(text, "aesgcm") || strings.Contains(text, "/master") {
		t.Errorf("without encryption: %s", text)
	}
	if text := asJSON(t, named(lmcacheOK(t, ""), "DaemonSet", "m")); !strings.Contains(text, `\"aes_bits\":256`) || !strings.Contains(text, `\"type\":\"aesgcm\"`) {
		t.Errorf("no AES-256 by default: %s", text)
	}
}

func TestLMCachePods(t *testing.T) {
	t.Parallel()
	objs := lmcacheOK(t, "")
	for kind, name := range map[string]string{"DaemonSet": "m", "Deployment": "m-coordinator"} {
		pod := at(t, named(objs, kind, name), "spec", "template", "spec")
		text := asJSON(t, pod)
		for _, want := range []string{`"runAsNonRoot":true`, `"readOnlyRootFilesystem":true`, `"drop":["ALL"]`, `"automountServiceAccountToken":false`,
			`{"name":"LMCACHE_TRACK_USAGE","value":"false"}`, `{"name":"LMCACHE_LOG_LEVEL","value":"WARNING"}`, `"claimName":"ai-storage"`} {
			if !strings.Contains(text, want) {
				t.Errorf("%s has no %s", kind, want)
			}
		}
		if strings.Contains(text, "hostPath") || strings.Contains(text, "hostNetwork") || strings.Contains(text, "hostPort") || strings.Contains(text, "hostIPC") {
			t.Errorf("%s reaches the node: %s", kind, text)
		}
	}
	c, args := containerOf(t, objs, "DaemonSet", "m")
	for _, want := range []string{"--disable-metrics", "--kv-event-log-size=0", "--isolated-ipc", "--l1-size-gb=64"} {
		if !slices.Contains(args, want) {
			t.Errorf("the server has no %s", want)
		}
	}
	if limits := asJSON(t, at(t, c, "resources")); limits != `{"limits":{"memory":"80Gi"},"requests":{"cpu":"4","memory":"72Gi"}}` {
		t.Errorf("the server has %s", limits)
	}
	if policy := at(t, named(objs, "Service", "m"), "spec", "internalTrafficPolicy"); policy != "Local" {
		t.Errorf("a model may reach the server of another node: %v", policy)
	}
	// Of the GPUs it takes none away, by whichever way it reaches them.
	if text := asJSON(t, lmcacheOK(t, "gpu: {access: admin}")); !strings.Contains(text, `"adminAccess":true`) || strings.Contains(text, "runtimeClassName") {
		t.Errorf("with admin: %s", text)
	}
	if text := asJSON(t, lmcacheOK(t, "gpu: {access: none}")); strings.Contains(text, "NVIDIA_VISIBLE_DEVICES") || strings.Contains(text, "runtimeClassName") {
		t.Errorf("with none: %s", text)
	}
}

// Nobody reaches the servers but the coordinator, until a project is let in; and nothing of it leaves the cluster.
func TestLMCacheNetwork(t *testing.T) {
	t.Parallel()
	ingress := func(objs []charts.Object, name string) string {
		return asJSON(t, at(t, named(objs, "NetworkPolicy", name), "spec", "ingress"))
	}
	objs := lmcacheOK(t, "")
	if got := ingress(lmcacheOK(t, "metrics: {enabled: false}"), "m-server"); strings.Contains(got, `"port":"cache"`) || strings.Contains(got, "namespaceSelector") || strings.Contains(got, `"from":[]`) {
		t.Errorf("the servers let in %s", got)
	}
	// Prometheus gets at the metrics, and at nothing else.
	if got := ingress(objs, "m-server"); strings.Count(got, "namespaceSelector") != 1 ||
		!strings.Contains(got, `{"from":[{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"monitoring-system"}}}],"ports":[{"port":"metrics"}]}`) {
		t.Errorf("the servers let in %s", got)
	}
	got := ingress(lmcacheOK(t, "networkPolicy: {modelProjects: [chat]}"), "m-server")
	if !strings.Contains(got, `{"from":[{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"chat"}}}],"ports":[{"port":"cache"}]}`) {
		t.Errorf("the servers let in %s", got)
	}
	if got := ingress(objs, "m-coordinator"); strings.Count(got, "namespaceSelector") != 1 || !strings.Contains(got, `"kubernetes.io/metadata.name":"petasus-system"`) {
		t.Errorf("the coordinator lets in %s", got)
	}
	for _, name := range []string{"m-server", "m-coordinator"} {
		egress := at(t, named(objs, "NetworkPolicy", name), "spec", "egress").([]interface{})
		if len(egress) != 2 || !strings.Contains(asJSON(t, egress[0]), "podSelector") || strings.Contains(asJSON(t, egress[1]), `"port":443`) {
			t.Errorf("%s lets out %s", name, asJSON(t, egress))
		}
	}
}

func TestLMCacheRefuses(t *testing.T) {
	t.Parallel()
	claim := func(mode string) string {
		return "{apiVersion: v1, kind: PersistentVolumeClaim, metadata: {name: ai-storage, namespace: p}, spec: {accessModes: [" + mode + "]}}"
	}
	for text, refusal := range map[string]string{
		"volume: {claim: ''}":                           "volume.claim is needed",
		"gpu: {access: device}":                         "gpu.access is",
		"encryption: {keyVersion: 0}":                   "are 1 or more",
		"server: {resources: {limits: {memory: 500M}}}": "server.resources.limits.memory is in Gi",
	} {
		if _, err := lmcache(t, text); err == nil || !strings.Contains(err.Error(), refusal) {
			t.Errorf("%s: %v, want %q", text, err, refusal)
		}
	}
	if _, err := lmcache(t, "", claim("ReadWriteOnce")); err == nil || !strings.Contains(err.Error(), "take one with ReadWriteMany") {
		t.Errorf("a volume of one node: %v", err)
	}
	if _, err := lmcache(t, "", claim("ReadWriteMany")); err != nil {
		t.Error(err)
	}
}

// LMCache is to be the same on both sides, and it is so when both have one image.
func TestLMCacheIsThatOfVLLM(t *testing.T) {
	t.Parallel()
	cat := load(t)
	a, b := cat.Charts["lmcache"], cat.Charts["vllm"]
	if asJSON(t, a.Values["image"]) != asJSON(t, b.Values["image"]) {
		t.Errorf("lmcache has the image %v, and vllm %v: LMCache 0.5.8 on both sides, or see charts/vllm/files/petasus_lmcache.py", a.Values["image"], b.Values["image"])
	}
}

// LMCache's own metrics have the salts of the workspaces in them, so they stay off with and without ours.
func TestLMCacheMetrics(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{"": true, "metrics: {enabled: false}": false} {
		objs := lmcacheOK(t, text)
		c, args := containerOf(t, objs, "DaemonSet", "m")
		if !slices.Contains(args, "--disable-metrics") {
			t.Errorf("%q: LMCache's own metrics are on", text)
		}
		pod := asJSON(t, c)
		if got := strings.Contains(pod, `{"name":"PETASUS_METRICS_PORT","value":"9464"}`) && strings.Contains(pod, `{"containerPort":9464,"name":"metrics"}`); got != want {
			t.Errorf("%q: the server has %s", text, pod)
		}
		monitors := 0
		for _, o := range objs {
			if o.Kind() == "PodMonitor" {
				monitors++
				if labels := asJSON(t, at(t, o, "spec", "selector", "matchLabels")); labels != asJSON(t, at(t, named(objs, "DaemonSet", "m"), "spec", "selector", "matchLabels")) {
					t.Errorf("Prometheus reads the pods of %s", labels)
				}
			}
		}
		if (monitors == 1) != want {
			t.Errorf("%q: there are %d PodMonitors", text, monitors)
		}
	}
}
