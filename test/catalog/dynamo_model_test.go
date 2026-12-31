package catalog

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"helm.sh/helm/v3/pkg/chartutil"
	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
	"github.com/petasus-ai/kaas-app-catalog/internal/models"
)

// renderDynamo renders dynamo-model as the release m in the project p.
func renderDynamo(t *testing.T, text string) ([]charts.Object, error) {
	t.Helper()
	ch := load(t).Charts["dynamo-model"]
	if ch == nil {
		t.Fatal("no chart dynamo-model")
	}
	return charts.Render(ch, "m", "p", parse(t, text))
}

func mustDynamo(t *testing.T, text string) []charts.Object {
	t.Helper()
	objs, err := renderDynamo(t, text)
	if err != nil {
		t.Fatal(err)
	}
	return objs
}

// component is one of the deployment's, or nil.
func component(t *testing.T, objs []charts.Object, name string) interface{} {
	t.Helper()
	for _, c := range at(t, one(t, objs, "DynamoGraphDeployment"), "spec", "components").([]interface{}) {
		if at(t, c, "name") == name {
			return c
		}
	}
	return nil
}

// inPod is a container of a component by its name.
func inPod(t *testing.T, component interface{}, name string) interface{} {
	t.Helper()
	for _, c := range at(t, component, "podTemplate", "spec", "containers").([]interface{}) {
		if at(t, c, "name") == name {
			return c
		}
	}
	t.Fatalf("no container %s", name)
	return nil
}

func dynamoArgs(t *testing.T, component interface{}) string {
	t.Helper()
	var out []string
	for _, a := range at(t, inPod(t, component, "main"), "args").([]interface{}) {
		out = append(out, a.(string))
	}
	return strings.Join(out, " ")
}

// The frontend asks for no key: only the proxy beside it may reach it, and the port that Dynamo's own Service
// looks for by its name is the proxy's.
func TestDynamoAsksForAKey(t *testing.T) {
	t.Parallel()
	objs := mustDynamo(t, "")
	frontend := component(t, objs, "frontend")
	env := map[string]interface{}{}
	for _, e := range at(t, inPod(t, frontend, "main"), "env").([]interface{}) {
		env[at(t, e, "name").(string)] = at(t, e, "value")
	}
	if env["DYN_HTTP_HOST"] != "127.0.0.1" || env["DYN_HTTP_PORT"] != "8001" {
		t.Errorf("the frontend listens at %v:%v", env["DYN_HTTP_HOST"], env["DYN_HTTP_PORT"])
	}
	if port := at(t, inPod(t, frontend, "main"), "ports", 0, "name"); port == "http" {
		t.Error("the frontend's own port is named http: Dynamo's Service would lead to it")
	}
	if at(t, inPod(t, frontend, "key-proxy"), "ports", 0, "name") != "http" {
		t.Error("the proxy's port is not named http")
	}
	config := at(t, named(objs, "ConfigMap", "m-key-proxy"), "data", "haproxy.cfg").(string)
	for _, want := range []string{"secure_memcmp(txn.key)", "status 401", "server dynamo 127.0.0.1:8001", "del-header Authorization", "option http-no-delay"} {
		if !strings.Contains(config, want) {
			t.Errorf("haproxy.cfg has no %q", want)
		}
	}
	// The key itself is in the Secret alone.
	key := at(t, named(objs, "Secret", "m"), "stringData", "api-key").(string)
	for _, o := range objs {
		if o.Kind() == "Secret" {
			continue
		}
		if strings.Contains(fmt.Sprint(o), key) {
			t.Errorf("the %s has the key", o.Kind())
		}
	}
	connection := at(t, named(objs, "ConfigMap", "m-connection"), "data")
	for k, want := range map[string]string{"baseURL": "http://m.p.svc:8000/v1", "apiKeySecret": "m", "kind": "chat"} {
		if got := at(t, connection, k); got != want {
			t.Errorf("%s is %v, not %s", k, got, want)
		}
	}
	// The platform takes a Service for the app's by this label.
	selector := at(t, named(objs, "Service", "m"), "spec", "selector")
	if at(t, selector, "app.kubernetes.io/instance") != "m" ||
		at(t, frontend, "podTemplate", "metadata", "labels", "app.kubernetes.io/instance") != "m" {
		t.Error("the Service and the frontend's pods are not marked as the app's")
	}
}

// Whoever is let in gets to the port with the key, or to the metrics, and to no other port.
func TestDynamoNetworkPolicies(t *testing.T) {
	t.Parallel()
	objs := mustDynamo(t, "gateway: {register: true}\nnetworkPolicy: {sameProject: false}")
	among := at(t, named(objs, "NetworkPolicy", "m"), "spec", "ingress").([]interface{})
	if len(among) != 2 {
		t.Fatalf("%d rules, not that of the graph and that of Prometheus", len(among))
	}
	peers := at(t, among[0], "from").([]interface{})
	if len(peers) != 1 || at(t, peers[0], "podSelector", "matchLabels", "nvidia.com/dynamo-graph-deployment-name") != "m" {
		t.Errorf("not only the graph gets to all the ports: %v", peers)
	}
	if ports := at(t, among[1], "ports").([]interface{}); len(ports) != 2 {
		t.Errorf("Prometheus gets to %v", ports)
	}
	api := at(t, named(objs, "NetworkPolicy", "m-api"), "spec", "ingress").([]interface{})
	if len(api) != 1 || at(t, api[0], "ports", 0, "port") != "http" {
		t.Fatalf("the port with the key: %v", api)
	}
	for _, p := range at(t, api[0], "from").([]interface{}) {
		if at(t, p, "namespaceSelector") == nil {
			t.Errorf("the app's own project gets in: %v", p)
		}
	}
	// With nobody to let in there is no rule: one without peers lets everyone in.
	objs = mustDynamo(t, "networkPolicy: {sameProject: false}")
	if rules := at(t, named(objs, "NetworkPolicy", "m-api"), "spec", "ingress").([]interface{}); len(rules) != 0 {
		t.Errorf("rules for nobody: %v", rules)
	}
}

func TestDynamoStructures(t *testing.T) {
	t.Parallel()
	split := mustDynamo(t, "router: {mode: kv}")
	if component(t, split, "worker") != nil {
		t.Error("a split model has workers that do both")
	}
	prefill, decode := dynamoArgs(t, component(t, split, "prefill")), dynamoArgs(t, component(t, split, "decode"))
	if !strings.Contains(prefill, "--disaggregation-mode=prefill") || !strings.Contains(prefill, "--kv-events-config") {
		t.Errorf("prefill: %s", prefill)
	}
	if !strings.Contains(decode, "--disaggregation-mode=decode") || strings.Contains(decode, "--kv-events-config") {
		t.Errorf("decode: %s", decode)
	}

	whole := mustDynamo(t, `
topology: aggregated
worker: {replicas: 3}
multinode: {nodeCount: 2}
gpu: {count: 8}
persistence: {sharedStorageClass: nfs}
rdma: {deviceClass: dranet-rdma, count: 2}
placement: {nodes: [a, b]}
`)
	if component(t, whole, "prefill") != nil || component(t, whole, "decode") != nil {
		t.Error("the model is split")
	}
	worker := component(t, whole, "worker")
	args := dynamoArgs(t, worker)
	for _, want := range []string{"--tensor-parallel-size=8", "--pipeline-parallel-size=2"} {
		if !strings.Contains(args, want) {
			t.Errorf("no %s: %s", want, args)
		}
	}
	for _, no := range []string{"--disaggregation-mode", "--kv-transfer-config", "--kv-events-config"} {
		if strings.Contains(args, no) {
			t.Errorf("%s: %s", no, args)
		}
	}
	if at(t, worker, "multinode", "nodeCount") == nil {
		t.Error("the worker is on one node")
	}
	requests := at(t, one(t, whole, "ResourceClaimTemplate"), "spec", "spec", "devices", "requests").([]interface{})
	if len(requests) != 2 || at(t, requests[1], "exactly", "deviceClassName") != "dranet-rdma" {
		t.Errorf("the worker claims %v", requests)
	}
}

// With the check, a worker asks vLLM itself about the model first, with the arguments that vLLM knows.
// The frontend may take drainSeconds to go, longer than the delete of the app waits: the Job gives it a minute.
func TestDynamoDeleteIsNotHeldUp(t *testing.T) {
	t.Parallel()
	job := named(mustDynamo(t, ""), "Job", "m-cleanup")
	spec := at(t, job, "spec", "template", "spec")
	var steps []string
	for _, key := range []string{"initContainers", "containers"} {
		for _, c := range at(t, spec, key).([]interface{}) {
			steps = append(steps, fmt.Sprint(at(t, c, "args")))
		}
	}
	// the deployment first, or its pods would be made again
	want := []string{"delete dynamographdeployments.nvidia.com/m", "delete pods", "delete dynamographdeployments.nvidia.com/m"}
	if len(steps) != len(want) {
		t.Fatalf("steps %q", steps)
	}
	for i, w := range want {
		if !strings.Contains(steps[i], w) {
			t.Errorf("step %d is %q, want %q", i+1, steps[i], w)
		}
	}
	if !strings.Contains(steps[1], "component-type=frontend --grace-period=60") {
		t.Errorf("the frontends are given %q", steps[1])
	}
}

func TestDynamoModelCheck(t *testing.T) {
	t.Parallel()
	for _, source := range []string{"", "image: 'r.example.com/m:1', "} {
		objs := mustDynamo(t, "model: {"+source+"check: true}\nextraArgs: --max-model-len 4096 --dyn-tool-call-parser=hermes")
		inits := at(t, component(t, objs, "decode"), "podTemplate", "spec", "initContainers").([]interface{})
		check := inits[len(inits)-1]
		if at(t, check, "name") != "check" {
			t.Fatalf("no check: %v", inits)
		}
		args := fmt.Sprint(at(t, check, "args").([]interface{})[1:])
		if !strings.Contains(args, "--max-model-len 4096") || strings.Contains(args, "--dyn-") || strings.Contains(args, "--disaggregation-mode") {
			t.Errorf("the check is given %s", args)
		}
	}
	image := mustDynamo(t, "model: {image: 'r.example.com/m:1'}")
	if at(t, component(t, image, "decode"), "podTemplate", "spec", "initContainers") != nil {
		t.Error("an init container with nothing to do")
	}
}

// What the console installs a model of the catalog with where it is to be spread over several workers.
func TestDynamoRunsTheModelsOfTheCatalog(t *testing.T) {
	t.Parallel()
	all, err := models.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "charts", "dynamo-model", filepath.FromSlash(models.EngineFile)))
	if err != nil {
		t.Fatal(err)
	}
	engine := &models.EngineChecks{}
	if err := yaml.Unmarshal(data, engine); err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, m := range all {
		if _, ok := m.Engines[models.Distributed]; !ok {
			continue
		}
		found++
		text, err := os.ReadFile(filepath.Join(root, "charts", m.Name, "values.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		var values struct {
			Distributed map[string]interface{} `json:"distributed"`
		}
		if err := yaml.Unmarshal(text, &values); err != nil {
			t.Fatal(err)
		}
		for _, more := range []string{
			"{topology: disaggregated, prefill: {replicas: 2}, decode: {replicas: 4}, rdma: {deviceClass: dranet-rdma}}",
			"{topology: aggregated, multinode: {nodeCount: 2}, gpu: {count: 8}, persistence: {sharedStorageClass: fast}}",
		} {
			out, err := yaml.Marshal(chartutil.CoalesceTables(parse(t, more), values.Distributed))
			if err != nil {
				t.Fatal(err)
			}
			objs := mustDynamo(t, string(out))
			if got := at(t, named(objs, "ConfigMap", "m-connection"), "metadata", "labels", "models.petasus.io/register"); got != "true" {
				t.Errorf("%s: the gateway does not find it: %v", m.Name, got)
			}
		}
		// Whether its vLLM runs the model, and has the arguments that are vLLM's own.
		if !slices.ContainsFunc(engine.Checks, func(c models.EngineCheck) bool {
			return c.ID == m.Source.ID && c.Revision == m.Source.Revision && c.Supported
		}) {
			t.Errorf("the vLLM of Dynamo was not asked of %s, or does not run it: make check-engine-dynamo", m.Name)
		}
		for _, arg := range m.Engines[models.Distributed].ExtraArgs {
			name, value, _ := strings.Cut(arg, "=")
			switch {
			case strings.HasPrefix(name, "--dyn-"):
			case !slices.Contains(engine.Knows.Arguments, name):
				t.Errorf("%s: the vLLM of Dynamo has no %s", m.Name, name)
			case name == "--reasoning-parser" && !slices.Contains(engine.Knows.ReasoningParsers, value):
				t.Errorf("%s: the vLLM of Dynamo has no parser %s", m.Name, value)
			}
		}
	}
	if found == 0 {
		t.Error("no model has Dynamo's settings")
	}
}

func TestDynamoRefuses(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"topology: split":                                              "topology is aggregated or disaggregated",
		"router: {mode: random}":                                       "router.mode is",
		"multinode: {nodeCount: 2}":                                    "is for topology aggregated",
		"{topology: aggregated, multinode: {nodeCount: 2}}":            "every node reads the model",
		"gpu: {deviceClass: mig.nvidia.com, count: 2}":                 "MIG",
		"rdma: {ipcLock: true}":                                        "rdma.ipcLock",
		"{gateway: {register: true}, networkPolicy: {enabled: false}}": "networkPolicy.enabled stays on",
		"extraArgs: --kv-offloading-size 8":                            "from prefill to decode",
		"extraArgs: [--kv_offloading_size=8]":                          "from prefill to decode",
		"extraArgs: --kv-transfer-config {}":                           "--kv-transfer-config",
		"extraArgs: --disaggregation-mode decode":                      "--disaggregation-mode",
		"extraArgs: --tensor_parallel_size=2":                          "--tensor-parallel-size",
		"extraArgs: --pipeline-par 2":                                  "--pipeline-parallel-size",
		"extraArgs: -tp 2":                                             "-tp",
		"extraArgs: --trust_remote_code":                               "does not run code that a model brings",
		"extraArgs: --config x.yaml":                                   "--config",
		"frontend: {replicas: 0}":                                      "frontend.replicas",
	} {
		_, err := renderDynamo(t, text)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", text, err)
		}
	}
	for _, text := range []string{
		"{topology: aggregated, extraArgs: --kv-offloading-size 8}",
		"extraArgs: --max-model-len 4096 --model-loader-extra-config {}",
		"{topology: aggregated, multinode: {nodeCount: 2}, model: {image: 'r.example.com/m:1'}}",
	} {
		if _, err := renderDynamo(t, text); err != nil {
			t.Errorf("%s: %v", text, err)
		}
	}
}

// The check of the vllm app, but for its advice on a model's own code: this app never runs that.
func TestDynamoModelCheckIsTheOneOfVLLM(t *testing.T) {
	t.Parallel()
	read := func(app string) string {
		data, err := os.ReadFile(filepath.Join(root, "charts", app, "files", "check-model.py"))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		from := strings.Index(text, "TRUST = (")
		to := strings.Index(text[from:], "\n)\n")
		return text[:from] + text[from+to:]
	}
	if read("vllm") != read("dynamo-model") {
		t.Error("charts/dynamo-model/files/check-model.py is not the one of charts/vllm any more")
	}
}
