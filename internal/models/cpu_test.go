package models

import (
	"reflect"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-app-catalog/internal/requires"
)

// cpuPart is how a chat model runs on processors. The digests are those of the sizes.
const cpuPart = `
parameters: 1500000000
cpu:
  source: {id: o/M-1B-gguf, revision: 89abcdef0123456789abcdef0123456789abcdef, file: m-Q4_0.gguf, sizeGB: 3.35, quantization: Q4_0,
    sha256: 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef}
  values: {contextLength: 16384, parallel: 4, batchSize: 2048}
  sizes:
  - {intent: standard, cpu: 4, memory: 6Gi, measured: {of: OF4, MEASURED}}
  - {intent: fast, cpu: 8, memory: 8Gi, measured: {of: OF8, MEASURED}}
`

const measuredPart = `date: "2027-01-02", processor: P, architecture: amd64, instructions: AVX2, engineVersion: b1, startSeconds: 2.5, memoryGiB: 1.5,
    speeds: [{inputTokens: 132, outputTokens: 128, parallel: 4, ttftMs: 2280, tokensPerSecond: 10, totalTokensPerSecond: 34.2}]`

var onBoth = func() On {
	both := on
	both.CPU = OnCPU{Chart: "1.0.0", EngineVersion: "b13880", Image: Image{Registry: "ghcr.io", Repository: "a/llama.cpp", Tag: "server-b13880"}}
	return both
}()

// withCPU is the file with the part for processors, as if its sizes had been measured.
func withCPU(t *testing.T, text string) string {
	t.Helper()
	text += strings.ReplaceAll(cpuPart, "MEASURED", measuredPart)
	m := &Model{}
	if err := yaml.Unmarshal([]byte(text), m); err != nil {
		t.Fatal(err)
	}
	return strings.NewReplacer("OF4", m.CPUDigest(&m.CPU.Sizes[0]), "OF8", m.CPUDigest(&m.CPU.Sizes[1])).Replace(text)
}

// onlyProcessors is the file without what is for a GPU.
func onlyProcessors() string {
	text := file[:strings.Index(file, "engines:")]
	source := strings.Index(text, "source:")
	text = text[:source] + text[strings.Index(text, "license:"):]
	return strings.Replace(text, `, nvidiaDriver: ">=580"`, "", 1)
}

func appFiles(t *testing.T, m *Model) (map[string]string, map[string]interface{}, map[string]interface{}) {
	t.Helper()
	files, err := m.Files(onBoth, m.Options(onBoth), "data:image/svg+xml;base64,AA==")
	if err != nil {
		t.Fatal(err)
	}
	var chart, card map[string]interface{}
	for name, to := range map[string]*map[string]interface{}{"Chart.yaml": &chart, "model.yaml": &card} {
		if err := yaml.Unmarshal([]byte(files[name]), to); err != nil {
			t.Fatal(err)
		}
	}
	return files, chart, card
}

func TestAnAppWithBothEngines(t *testing.T) {
	t.Parallel()
	m := parse(t, withCPU(t, file))
	pass(m, 0, 0)
	files, chart, card := appFiles(t, m)
	want := []interface{}{
		map[string]interface{}{"name": "vllm", "version": "1.2.0", "condition": "vllm.enabled"},
		map[string]interface{}{"name": "llama-cpp", "version": "1.0.0", "condition": "llama-cpp.enabled"},
	}
	if !reflect.DeepEqual(chart["dependencies"], want) {
		t.Errorf("the dependencies are %v", chart["dependencies"])
	}
	if _, ok := chart["annotations"].(map[string]interface{})[requires.Annotation]; ok {
		t.Error("an app that runs without a GPU is left out of the sites without one")
	}
	if files["templates/engine.yaml"] == "" {
		t.Error("nothing stops an install with both engines")
	}
	var values map[string]map[string]interface{}
	if err := yaml.Unmarshal([]byte(files["values.yaml"]), &values); err != nil {
		t.Fatal(err)
	}
	cpu := values[CPUEngine]
	if values[Engine]["enabled"] != true || cpu["enabled"] != false || cpu["profile"] != "cpu-4" || cpu["persistence"].(map[string]interface{})["size"] != "10Gi" {
		t.Errorf("the values are %v", values)
	}
	// Wherever it runs, it is the same model to its users.
	if got := cpu["model"].(map[string]interface{})["servedName"]; got != "o/M-1B" {
		t.Errorf("on processors the model is called %v", got)
	}
	if card["source"].(map[string]interface{})["id"] != "o/M-1B" || card["engine"].(map[string]interface{})["name"] != Engine {
		t.Errorf("the card is of %v", card["source"])
	}
	sizes := card["cpu"].(map[string]interface{})["sizes"].([]interface{})
	if len(sizes) != 2 || sizes[1].(map[string]interface{})["name"] != "cpu-8" {
		t.Errorf("the sizes are %v", sizes)
	}
	if got := m.engineCharts(m.Options(onBoth)); !reflect.DeepEqual(got, []string{Engine, CPUEngine}) {
		t.Errorf("it wraps %v", got)
	}
}

func TestAnAppWithoutAGPU(t *testing.T) {
	t.Parallel()
	m := parse(t, withCPU(t, onlyProcessors()))
	files, chart, card := appFiles(t, m)
	if chart["appVersion"] != "b13880" || strings.Contains(files["Chart.yaml"], "vLLM") || strings.Contains(files["Chart.yaml"], "GPU") {
		t.Errorf("the chart is\n%s", files["Chart.yaml"])
	}
	if files["templates/engine.yaml"] != "" || strings.Contains(files["values.yaml"], "enabled: false") {
		t.Error("there is no other engine to choose")
	}
	if strings.Contains(files["README.md"], "NVIDIA") || !strings.Contains(files["README.md"], "| `cpu-4` | 4 cores, 6Gi | 4 at once, 132 tokens in | 2.3 s | 10 tokens/s | 34 tokens/s |") {
		t.Errorf("the page is\n%s", files["README.md"])
	}
	source := card["source"].(map[string]interface{})
	if source["id"] != "o/M-1B-gguf" || source["weightsGB"] != 3.35 || card["engine"].(map[string]interface{})["name"] != CPUEngine || card["parameters"] != 1.5e9 {
		t.Errorf("the card is\n%s", files["model.yaml"])
	}
	if profiles, ok := card["profiles"].([]interface{}); !ok || len(profiles) != 0 {
		t.Errorf("the profiles are %v, not an empty list", card["profiles"])
	}
}

func TestWhatTheProcessorsPartMayNotSay(t *testing.T) {
	t.Parallel()
	good := withCPU(t, file)
	parse(t, good)
	for name, c := range map[string]struct{ old, new, message string }{
		"a size that changed":      {"memory: 6Gi", "memory: 7Gi", "measure it again"},
		"a size without a measure": {"OF", "", ""},
		"no sum":                   {"sha256: 0123", "sha256: 123", "sha256 is the file's"},
		"a branch":                 {"89abcdef0123456789abcdef0123456789abcdef", "main", "is not a commit"},
		"a length over the model":  {"contextLength: 16384", "contextLength: 131072", "from 1 to the model's 65536"},
		"no standard size":         {"intent: standard, cpu", "intent: fast, cpu", "has none for standard"},
		"a size twice":             {"cpu: 8, memory", "cpu: 4, memory", "that no other size has"},
		"times of another kind":    {"ttftMs: 2280", "requestMs: 2280", "what is measured of a chat model"},
		"half a core":              {"cpu: 4, memory", "cpu: 0, memory", "a number of cores"},
	} {
		text := good
		if c.old == "OF" {
			from := strings.Index(text, ", measured:")
			text, c.message = text[:from]+"}"+text[strings.Index(text[from:], "]}}")+from+3:], "nobody measured"
		} else if text = strings.Replace(text, c.old, c.new, 1); text == good {
			t.Fatalf("%s: the file has no %q", name, c.old)
		}
		if _, err := Parse([]byte(text)); err == nil || !strings.Contains(err.Error(), c.message) {
			t.Errorf("%s: got %v, not %q", name, err, c.message)
		}
	}
	if _, err := Parse([]byte(strings.Replace(withCPU(t, onlyProcessors()), "requirements:", "offerUntested: true\nrequirements:", 1))); err == nil || !strings.Contains(err.Error(), "has no source, engines, offerUntested") {
		t.Error("a model for processors alone is offered untested")
	}
}

// The engine and its chart change without the size, and the measurement then is still of the version it names.
func TestAMeasurementOutlivesTheEngine(t *testing.T) {
	t.Parallel()
	m := parse(t, withCPU(t, file))
	with := onBoth
	with.CPU.EngineVersion = "b2"
	card := m.card(with, m.Options(with))
	if !strings.Contains(card, "version: b2") || !strings.Contains(card, "engineVersion: b1") {
		t.Errorf("the card is\n%s", card)
	}
}

func TestTheAPIsOnProcessors(t *testing.T) {
	t.Parallel()
	m := parse(t, withCPU(t, file))
	r := m.cpuRequest()
	if r.File != "m-Q4_0.gguf" || !reflect.DeepEqual(r.Args, []string{"--reasoning=off"}) {
		t.Fatalf("it is asked with %v", r)
	}
	with := onBoth
	with.CPU.APIs = &APIChecks{Date: "2027-01-02", Version: "b13880", Checks: []APICheck{{EngineRequest: r.EngineRequest, APIs: []API{{Path: "/v1/responses", Answers: true}}}}}
	card := m.cpuCard(with)
	if apis, ok := card["apis"].(object); !ok || apis["engineVersion"] != "b13880" {
		t.Fatalf("the card has %v", card["apis"])
	}
	m.CPU.Source.Revision = strings.Repeat("0", 40)
	if card := m.cpuCard(with); card["apis"] != nil {
		t.Fatal("the answers of another file are shown")
	}
}

func TestMakeWithBothEngines(t *testing.T) {
	t.Parallel()
	with := parse(t, withCPU(t, file))
	for name, c := range map[string]struct {
		tested bool
		vendor string
	}{
		"both":                    {true, "- local: vllm\n- local: llama-cpp\n"},
		"no profile of a GPU yet": {false, "- local: llama-cpp\n"},
	} {
		dir := site(t, func(m *Model) {
			m.CPU, m.Parameters = with.CPU, with.Parameters
			if c.tested {
				pass(m, 0, 0)
			}
		})
		made, err := Make(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := made.Files["hack/vendor/charts/m-1b.yaml"]; !strings.HasSuffix(got, c.vendor) || strings.Contains(got, "vllm") != c.tested {
			t.Errorf("%s: it wraps %s", name, got)
		}
		if made.Files["charts/m-1b/charts/llama-cpp/templates/b.yaml"] != "b: c\n" || (made.Files["charts/m-1b/charts/vllm/templates/a.yaml"] != "") != c.tested {
			t.Errorf("%s: the copies are not those of its engines", name)
		}
		if strings.Contains(made.Files["charts/m-1b/values.yaml"], "enabled: false") != c.tested {
			t.Errorf("%s: the values are\n%s", name, made.Files["charts/m-1b/values.yaml"])
		}
	}
}
