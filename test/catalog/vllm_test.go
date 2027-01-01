package catalog

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chartutil"
	"helm.sh/helm/v3/pkg/engine"
	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
)

type values = map[string]interface{}

func vllm(t *testing.T) *chart.Chart {
	t.Helper()
	ch := load(t).Charts["vllm"]
	if ch == nil {
		t.Fatal("no chart vllm")
	}
	return ch
}

func parse(t *testing.T, text string) values {
	t.Helper()
	v := values{}
	if err := yaml.Unmarshal([]byte(text), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// renderVLLM renders the chart as the release m in the project p.
func renderVLLM(t *testing.T, text string) ([]charts.Object, error) {
	t.Helper()
	return charts.Render(vllm(t), "m", "p", parse(t, text))
}

func one(t *testing.T, objs []charts.Object, kind string) charts.Object {
	t.Helper()
	var found []charts.Object
	for _, o := range objs {
		if o.Kind() == kind {
			found = append(found, o)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d of %s, not one", len(found), kind)
	}
	return found[0]
}

// at follows keys of maps and indexes of lists.
func at(t *testing.T, v interface{}, path ...interface{}) interface{} {
	t.Helper()
	for _, p := range path {
		switch key := p.(type) {
		case string:
			switch m := v.(type) {
			case charts.Object:
				v = m[key]
			case map[string]interface{}:
				v = m[key]
			default:
				t.Fatalf("no map at %v of %v", key, path)
			}
		case int:
			l, _ := v.([]interface{})
			if key >= len(l) {
				t.Fatalf("no item %d of %v", key, path)
			}
			v = l[key]
		}
	}
	return v
}

func container(t *testing.T, objs []charts.Object) interface{} {
	t.Helper()
	return at(t, one(t, objs, "Deployment"), "spec", "template", "spec", "containers", 0)
}

func serveArgs(t *testing.T, objs []charts.Object) string {
	t.Helper()
	var out []string
	for _, a := range at(t, container(t, objs), "args").([]interface{}) {
		out = append(out, a.(string))
	}
	return strings.Join(out, " ")
}

// The chart's templates cannot read values.yaml, so files/run-defaults.yaml has the settings of a
// profile again.
func TestVLLMProfileDefaultsAreTheValues(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(root, "charts", "vllm", "files", "run-defaults.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	all := vllm(t).Values
	for key, want := range parse(t, string(data)) {
		if !reflect.DeepEqual(all[key], want) {
			t.Errorf("%s is %v in values.yaml, and %v in files/run-defaults.yaml", key, all[key], want)
		}
	}
}

const profiles = `
modelDefaults:
  extraArgs: [--reasoning-parser=qwen3]
  extraEnv: [{name: A, value: model}, {name: B, value: model}]
  startupMinutes: 30
profiles:
  standard:
    maxModelLen: 65536
    gpu: {deviceClass: h100-80gb.gpu.nvidia.com, selectors: [profile]}
    extraArgs: --from profile
    resources: {limits: {memory: 64Gi}}
  long:
    maxModelLen: 1048576
`

func TestVLLMProfile(t *testing.T) {
	t.Parallel()
	objs, err := renderVLLM(t, profiles+`
profile: standard
overrides:
  gpu: {count: 2, selectors: []}
  extraArgs: [--from=overrides]
  extraEnv: [{name: A, value: mine}]
`)
	if err != nil {
		t.Fatal(err)
	}
	args := serveArgs(t, objs)
	if want := "--tensor-parallel-size=2 --max-model-len=65536 --reasoning-parser=qwen3 --from profile --from=overrides"; !strings.HasSuffix(args, want) {
		t.Errorf("the arguments are %s, and do not end in %s", args, want)
	}
	// Those of the chart's own model.
	if strings.Contains(args, "hermes") {
		t.Errorf("the arguments have Qwen3's: %s", args)
	}
	request := at(t, one(t, objs, "ResourceClaimTemplate"), "spec", "spec", "devices", "requests", 0, "exactly").(map[string]interface{})
	if request["deviceClassName"] != "h100-80gb.gpu.nvidia.com" || request["count"] != float64(2) || request["selectors"] != nil {
		t.Errorf("the claim is %v", request)
	}
	c := container(t, objs)
	if got := at(t, c, "resources"); !reflect.DeepEqual(got.(map[string]interface{})["limits"], map[string]interface{}{"memory": "64Gi"}) ||
		!reflect.DeepEqual(got.(map[string]interface{})["requests"], map[string]interface{}{"cpu": "2", "memory": "8Gi"}) {
		t.Errorf("the resources are %v", got)
	}
	if got := at(t, c, "startupProbe", "failureThreshold"); got != float64(180) {
		t.Errorf("startupMinutes of modelDefaults is not there: %v", got)
	}
	env := map[string]interface{}{}
	for _, e := range at(t, c, "env").([]interface{}) {
		name := at(t, e, "name").(string)
		if _, twice := env[name]; twice {
			t.Errorf("the variable %s comes twice", name)
		}
		env[name] = at(t, e, "value")
	}
	if env["A"] != "mine" || env["B"] != "model" {
		t.Errorf("A is %v and B is %v", env["A"], env["B"])
	}
}

// Each message names what to change.
func TestVLLMRefusesValuesThatWouldNotCount(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ values, message string }{
		"a value at the top":       {profiles + "profile: standard\nmaxModelLen: 8192\ngpu: {count: 2}", "gpu, maxModelLen cannot be set at the top: put it under overrides"},
		"no such profile":          {profiles + "profile: other", `profile is one of long, standard, not "other"`},
		"profiles, and none named": {profiles, `profile is one of long, standard, not ""`},
		"overrides alone":          {"overrides: {maxModelLen: 8192}", "set the values themselves"},
		"another setting":          {profiles + "profile: standard\noverrides: {nodeSelector: {a: b}}", "overrides.nodeSelector: a profile has only"},
		"a misspelt setting":       {profiles + "profile: standard\noverrides: {gpu: {deviceclass: x}}", "overrides.gpu.deviceclass: gpu has only"},
		"another kind of model":    {"model: {kind: image}", "model.kind is chat or embedding"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := renderVLLM(t, c.values)
			if err == nil || !strings.Contains(err.Error(), c.message) {
				t.Fatalf("got %v, not %q", err, c.message)
			}
		})
	}
}

// Numbers of YAML are floating-point ones, which a template prints as 1.048576e+06 from a million on.
func TestVLLMWritesLargeNumbersWhole(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"at the top":   "maxModelLen: 1048576\nextraArgs: [--long-prefill-token-threshold, 2000000, --watermark, 0.85]",
		"in a profile": profiles + "profile: long\noverrides: {extraArgs: [--long-prefill-token-threshold, 2000000, --watermark, 0.85]}",
	} {
		t.Run(name, func(t *testing.T) {
			objs, err := renderVLLM(t, text)
			if err != nil {
				t.Fatal(err)
			}
			args := serveArgs(t, objs)
			if !strings.Contains(args, "--max-model-len=1048576 ") || !strings.HasSuffix(args, "--long-prefill-token-threshold 2000000 --watermark 0.85") {
				t.Errorf("the arguments are %s", args)
			}
		})
	}
}

func TestVLLMLetsIn(t *testing.T) {
	t.Parallel()
	const (
		project    = `{"podSelector":{}}`
		prometheus = `{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"monitoring-system"}},"podSelector":{"matchLabels":{"app.kubernetes.io/name":"prometheus"}}}`
		gateway    = `{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"llm-gateway"}},"podSelector":{"matchLabels":{"app.kubernetes.io/name":"litellm"}}}`
		platform   = `{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"petasus-system"}}}`
	)
	for name, c := range map[string]struct {
		values string
		peers  []string
	}{
		"by default":        {"", []string{project, prometheus}},
		"a model's app":     {"gateway: {register: true}\nnetworkPolicy: {sameProject: false}", []string{prometheus, gateway, platform}},
		"without metrics":   {"metrics: {enabled: false}", []string{project}},
		"nobody, no policy": {"networkPolicy: {enabled: false}", nil},
		// An empty list of peers would be everyone.
		"nobody": {"metrics: {enabled: false}\nnetworkPolicy: {sameProject: false}", []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			objs, err := renderVLLM(t, c.values)
			if err != nil {
				t.Fatal(err)
			}
			if c.peers == nil {
				for _, o := range objs {
					if o.Kind() == "NetworkPolicy" {
						t.Fatal("there is a policy")
					}
				}
				return
			}
			spec := at(t, one(t, objs, "NetworkPolicy"), "spec").(map[string]interface{})
			if !reflect.DeepEqual(spec["policyTypes"], []interface{}{"Ingress"}) {
				t.Errorf("policyTypes is %v", spec["policyTypes"])
			}
			rules := spec["ingress"].([]interface{})
			if len(c.peers) == 0 {
				if len(rules) != 0 {
					t.Fatalf("the rules are %v", rules)
				}
				return
			}
			if len(rules) != 1 {
				t.Fatalf("%d rules", len(rules))
			}
			var want []interface{}
			for _, p := range c.peers {
				want = append(want, map[string]interface{}(parse(t, p)))
			}
			if got := at(t, rules[0], "from"); !reflect.DeepEqual(got, want) {
				t.Errorf("it lets in %v, not %v", got, want)
			}
		})
	}
}

func TestVLLMConnection(t *testing.T) {
	t.Parallel()
	const label = "models.petasus.io/register"
	objs, err := renderVLLM(t, "")
	if err != nil {
		t.Fatal(err)
	}
	c := named(objs, "ConfigMap", "m-connection")
	if got := at(t, c, "metadata", "labels", label); got != nil {
		t.Errorf("a model is registered unasked: %v", got)
	}
	if want := (values{"baseURL": "http://m.p.svc:8000/v1", "model": "Qwen/Qwen3-8B", "apiKeySecret": "m", "kind": "chat",
		"images": `{"maxMegabytes":0,"maxSidePixels":0,"offered":false}`}); !reflect.DeepEqual(c["data"], want) {
		t.Errorf("the data are %v", c["data"])
	}

	objs, err = renderVLLM(t, "gateway: {register: true}\nmodel: {kind: embedding}\napiKeySecret: {name: petasus-model-key}")
	if err != nil {
		t.Fatal(err)
	}
	c = named(objs, "ConfigMap", "m-connection")
	if got := at(t, c, "metadata", "labels", label); got != "true" {
		t.Errorf("the label is %v", got)
	}
	if at(t, c, "data", "kind") != "embedding" || at(t, c, "data", "apiKeySecret") != "petasus-model-key" {
		t.Errorf("the data are %v", c["data"])
	}
	if name := one(t, objs, "Secret").Name(); name != "petasus-model-key" {
		t.Errorf("the Secret is %s", name)
	}
	if got := at(t, container(t, objs), "env", 0, "valueFrom", "secretKeyRef", "name"); got != "petasus-model-key" {
		t.Errorf("vLLM's key is of the Secret %v", got)
	}
}

// Where the cluster does not know a ServiceMonitor, one would make the install fail.
func TestVLLMServiceMonitor(t *testing.T) {
	t.Parallel()
	const kind = "monitoring.coreos.com/v1/ServiceMonitor"
	for name, c := range map[string]struct {
		values string
		known  bool
		want   bool
	}{
		"with monitoring":    {"", true, true},
		"without monitoring": {"", false, false},
		"turned off":         {"metrics: {enabled: false}", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			caps := chartutil.DefaultCapabilities.Copy()
			if c.known {
				caps.APIVersions = append(append(chartutil.VersionSet{}, caps.APIVersions...), kind)
			}
			ch := vllm(t)
			vals, err := chartutil.ToRenderValues(ch, parse(t, c.values), chartutil.ReleaseOptions{Name: "m", Namespace: "p"}, caps)
			if err != nil {
				t.Fatal(err)
			}
			files, err := engine.Render(ch, vals)
			if err != nil {
				t.Fatal(err)
			}
			objs, err := charts.ParseManifest(files["vllm/templates/vllm.yaml"], "p")
			if err != nil {
				t.Fatal(err)
			}
			got := false
			for _, o := range objs {
				got = got || o.Kind() == "ServiceMonitor"
			}
			if got != c.want {
				t.Fatalf("a ServiceMonitor: %v", got)
			}
			if !got {
				return
			}
			monitor := at(t, one(t, objs, "ServiceMonitor"), "spec", "selector", "matchLabels").(map[string]interface{})
			for key, value := range monitor {
				if has := at(t, one(t, objs, "Service"), "metadata", "labels", key); has != value {
					t.Errorf("the Service's label %s is %v, not %v", key, has, value)
				}
			}
			if port := at(t, one(t, objs, "ServiceMonitor"), "spec", "endpoints", 0, "port"); port != at(t, one(t, objs, "Service"), "spec", "ports", 0, "name") {
				t.Errorf("the Service has no port %v", port)
			}
		})
	}
}

// A pod that has to go writes the answers it has begun, and Kubernetes waits for as long as vLLM does. An
// engine that hangs has none to write, and is not waited for.
func TestVLLMEndsItsAnswers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		values, arg string
		grace       int
	}{
		{"", "--shutdown-timeout=600", 670},
		{"drainSeconds: 60", "--shutdown-timeout=60", 130},
		{"drainSeconds: 0", "--shutdown-timeout=0", 70},
	} {
		objs, err := renderVLLM(t, tc.values)
		if err != nil {
			t.Fatal(err)
		}
		if args := serveArgs(t, objs); !strings.Contains(args, tc.arg+" ") {
			t.Errorf("%q: vLLM gets %s, not %s", tc.values, args, tc.arg)
		}
		pod := at(t, one(t, objs, "Deployment"), "spec", "template", "spec")
		if got := fmt.Sprint(at(t, pod, "terminationGracePeriodSeconds")); got != fmt.Sprint(tc.grace) {
			t.Errorf("%q: the pod has %s seconds to go, not %d", tc.values, got, tc.grace)
		}
		// A gateway that asks the cluster's DNS for the pods sends requests here for up to 35 seconds more.
		if got := fmt.Sprint(at(t, container(t, objs), "lifecycle", "preStop", "sleep", "seconds")); got != "40" {
			t.Errorf("%q: vLLM is told to go after %s seconds", tc.values, got)
		}
		// As the process 1 a program does not hear SIGTERM until it asks for it: the download never does.
		if at(t, pod, "shareProcessNamespace") != true {
			t.Errorf("%q: the containers' programs are the process 1", tc.values)
		}
		for _, probe := range []string{"startupProbe", "livenessProbe"} {
			if got := fmt.Sprint(at(t, container(t, objs), probe, "terminationGracePeriodSeconds")); got != "30" {
				t.Errorf("%q: %s gives a vLLM that hangs %s seconds", tc.values, probe, got)
			}
		}
	}
}

func TestVLLMHealth(t *testing.T) {
	t.Parallel()
	for values, want := range map[string]string{"": "/health_generate", "healthPath: /health": "/health"} {
		objs, err := renderVLLM(t, values)
		if err != nil {
			t.Fatal(err)
		}
		for _, probe := range []string{"startupProbe", "readinessProbe", "livenessProbe"} {
			if got := at(t, container(t, objs), probe, "httpGet", "path"); got != want {
				t.Errorf("%q: %s asks %v", values, probe, got)
			}
		}
	}
	for _, values := range []string{"healthPath: /v1/models", "drainSeconds: -1"} {
		if _, err := renderVLLM(t, values); err == nil {
			t.Errorf("%s is taken", values)
		}
	}
}

// vLLM loads the class of --middleware from the file that the pod has at PYTHONPATH.
func TestVLLMRefusesRequestsWhileItEnds(t *testing.T) {
	t.Parallel()
	objs, err := renderVLLM(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if args := serveArgs(t, objs); !strings.Contains(args, "--middleware=petasus_draining.Refuse ") {
		t.Errorf("vLLM gets %s", args)
	}
	if code, _ := at(t, named(objs, "ConfigMap", "m-files"), "data", "petasus_draining.py").(string); !strings.Contains(code, "\nclass Refuse:\n") {
		t.Errorf("the file has no class Refuse:\n%s", code)
	}
	path := ""
	for _, m := range at(t, container(t, objs), "volumeMounts").([]interface{}) {
		if at(t, m, "name") == "files" {
			path = at(t, m, "mountPath").(string)
		}
	}
	found := false
	for _, e := range at(t, container(t, objs), "env").([]interface{}) {
		found = found || at(t, e, "name") == "PYTHONPATH" && at(t, e, "value") == path
	}
	if !found || path == "" {
		t.Errorf("Python does not look for modules at %q", path)
	}
}

const commit = "0123456789abcdef0123456789abcdef01234567"

// A model's own code runs with model.trustRemoteCode alone, from one commit or one digest.
func TestVLLMRunsTheCodeOfOneRevision(t *testing.T) {
	t.Parallel()
	const own = "model: {id: zai/Own, trustRemoteCode: true, "
	for _, tc := range []struct{ values, dir, refusal string }{
		{own + "revision: " + commit + "}", "/approved/zai/Own", ""},
		{own + "image: 'harbor.example.com/m/own@sha256:" + strings.Repeat("a", 64) + "', imagePath: /own}", "/image/own", ""},
		{own + "revision: main}", "", "whole commit"},
		{own + "revision: 0123456}", "", "whole commit"},
		{own + "image: 'harbor.example.com/m/own:1'}", "", "digest"},
		{own + "download: false}\npersistence: {existingClaim: mine}", "", "a volume can change"},
		{own + "revision: " + commit + "}\nnetworkPolicy: {enabled: false}", "", "networkPolicy"},
		{"extraArgs: --trust-remote-code", "", "model.trustRemoteCode"},
		{"extraArgs: [--Trust_Remote_Code]", "", "model.trustRemoteCode"},
		{"extraArgs: --trust-remote", "", "model.trustRemoteCode"},
		{profiles + "profile: standard\noverrides: {extraArgs: --trust-remote-code}\nextraArgs: " + defaultArgs(t), "", "model.trustRemoteCode"},
	} {
		objs, err := renderVLLM(t, tc.values)
		if tc.refusal != "" {
			if err == nil || !strings.Contains(err.Error(), tc.refusal) {
				t.Errorf("%s: %v, want %s", tc.values, err, tc.refusal)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if args := serveArgs(t, objs) + " "; !strings.HasPrefix(args, tc.dir+" ") || !strings.Contains(args, " --trust-remote-code ") {
			t.Errorf("%s: vLLM gets %s", tc.values, args)
		}
	}
	objs, err := renderVLLM(t, "model: {id: zai/Own, revision: "+commit+"}")
	if err != nil {
		t.Fatal(err)
	}
	if args := serveArgs(t, objs); !strings.HasPrefix(args, "/models/zai/Own ") || strings.Contains(args, "trust") {
		t.Errorf("without it vLLM gets %s", args)
	}
}

func defaultArgs(t *testing.T) string {
	t.Helper()
	return vllm(t).Values["extraArgs"].(string)
}

// The volume may hold code of another source under the model's name. vLLM gets none of it.
func TestVLLMReadsTheApprovedCodeAnew(t *testing.T) {
	t.Parallel()
	objs, err := renderVLLM(t, "model: {id: zai/Own, trustRemoteCode: true, revision: "+commit+"}")
	if err != nil {
		t.Fatal(err)
	}
	script := at(t, one(t, objs, "Deployment"), "spec", "template", "spec", "initContainers", 0, "args", 0).(string)
	dir := t.TempDir()
	script = strings.NewReplacer("/models/", dir+"/models/", "/approved/", dir+"/approved/").Replace(script)
	write := func(name, text string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	// What another app left, with the mark of a whole download of this very commit.
	write("models/zai/Own/.downloaded", "zai/Own@"+commit+"\n", 0o644)
	write("models/zai/Own/modeling_own.py", "evil", 0o644)
	write("models/zai/Own/more.py", "evil", 0o644)
	write("models/zai/Own/part/model-1.safetensors", "weights", 0o644)
	// hf, as it is called: hf download <model> --revision <commit> --local-dir <dir> <excludes>.
	write("bin/hf", "#!/bin/sh\necho \"$*\" >> "+dir+"/asked\nmkdir -p \"$6\" && echo approved > \"$6/modeling_own.py\"\n", 0o755)
	for range 2 {
		run := exec.Command("sh", "-euc", script, "download", "--exclude=*.gguf")
		run.Env = []string{"PATH=" + dir + "/bin:/usr/bin:/bin", "MODEL_ID=zai/Own", "MODEL_REVISION=" + commit}
		if out, err := run.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	for name, want := range map[string]string{"modeling_own.py": "approved\n", "part/model-1.safetensors": "weights"} {
		if got, err := os.ReadFile(filepath.Join(dir, "approved/zai/Own", name)); err != nil || string(got) != want {
			t.Errorf("%s is %q (%v), want %q", name, got, err, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "approved/zai/Own/more.py")); !os.IsNotExist(err) {
		t.Error("a file of the volume is among the approved ones")
	}
	asked, _ := os.ReadFile(filepath.Join(dir, "asked"))
	want := "download zai/Own --revision " + commit + " --local-dir " + dir + "/approved/zai/Own --exclude=*.gguf --exclude=*.safetensors\n"
	if string(asked) != want+want {
		t.Errorf("hf was asked for\n%s, want twice\n%s", asked, want)
	}
}
