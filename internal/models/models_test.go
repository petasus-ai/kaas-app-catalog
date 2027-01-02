package models

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

const root = "../.."

// file is a model file that says nothing wrong.
const file = `
name: m-1b
displayName: M 1B
description: M 1B, a model.
descriptions: {ko: 모델., zh: 模型。, tc: 模型。, ja: モデル。}
chartVersion: 1.0.0
kind: chat
use: chat
order: 10
icon: qwen
level: minimal
contextLength: 65536
source: {id: o/M-1B, revision: 0123456789abcdef0123456789abcdef01234567, architecture: A, weightsGB: 30.87}
license: {name: Apache-2.0, url: https://example.com, commercialUse: true}
requirements: {kubernetes: ">=1.34.0", nvidiaDriver: ">=580"}
engines:
  vllm: {minVersion: 0.35.0, extraArgs: [--tool-call-parser=hermes]}
profiles:
- intent: standard
  engine: vllm
  values: {maxModelLen: 32768, maxNumSeqs: 64, extraArgs: [--seed=7]}
  gpu:
    podGroups: [{pods: 1, gpusPerPod: 2}]
    minMemoryGB: 40
    classes:
    - {deviceClass: h100-80gb.gpu.nvidia.com, test: {status: pending}}
    - {deviceClass: b200-180gb.gpu.nvidia.com, test: {status: pending}}
- {intent: many-users, engine: dynamo, unavailable: Later.}
`

var on = On{Chart: "1.2.0", EngineVersion: "0.36.0", Image: Image{Registry: "quay.io", Repository: "a/vllm", Tag: "v0.36.0"}}

func parse(t *testing.T, text string) *Model {
	t.Helper()
	m, err := Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// pass gives the class a test that passed, of what the file says now.
func pass(m *Model, p, c int) {
	class := &m.Profiles[p].GPU.Classes[c]
	class.Test = Test{Status: Passed, Of: m.Digest(&m.Profiles[p], class, on), Date: "2026-12-31", Chart: on.Chart, EngineVersion: on.EngineVersion,
		GPU: "NVIDIA H100 80GB", Driver: "580.95.05", StartSeconds: 90, MemoryGB: 36.5,
		Checks: map[string]string{"chat": CheckPassed, "gateway": CheckPassed, "max-length": CheckPassed, "tools": CheckPassed, "reasoning": CheckNotApplicable}}
}

func usable(m *Model, on On) []string {
	var out []string
	for _, o := range m.Options(on) {
		if o.Why == "" {
			out = append(out, o.Name)
		}
	}
	return out
}

func TestTheFilesOfTheCatalog(t *testing.T) {
	all, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		t.Fatal("no model files")
	}
}

func TestWhatAFileMayNotSay(t *testing.T) {
	for name, c := range map[string]struct{ old, new, message string }{
		"another key":                {"kind: chat", "kind: chat\ncolour: red", "colour"},
		"a use of another kind":      {"use: chat", "use: embedding", "use of a model of the kind chat is one of"},
		"no Korean description":      {"ko: 모델., ", "", "descriptions.ko is empty"},
		"a language of no console":   {"{ko:", "{fr: modèle, ko:", "descriptions are in ko"},
		"languages without a number": {"use: chat", "use: chat\nlanguages: {korean: true}", "languages.count is"},
		"no place on the shelf":      {"order: 10\n", "", "order is the model's place"},
		"a file without a name":      {"weightsGB: 30.87", "weightsGB: 30.87, exclude: ['']", "source.exclude has an empty name"},
		"one depth of reasoning":     {"use: chat", "use: chat\nreasoning: {levels: 1}", "reasoning has levels"},
		"a branch":                   {"0123456789abcdef0123456789abcdef01234567", "main", "is not a commit"},
		"a tokenizer elsewhere":      {"weightsGB: 30.87", "weightsGB: 30.87, tokenizer: ../other", "is not a directory of the repository"},
		"no commercial use":          {"commercialUse: true", "commercialUse: false", "commercialUse is false"},
		"a tested app below 1.0.0":   {"chartVersion: 1.0.0", "chartVersion: 0.1.0", "below 1.0.0 with offerUntested"},
		"an untested app as 1.0.0":   {"chartVersion: 1.0.0", "chartVersion: 1.0.0\nofferUntested: true", "below 1.0.0 with offerUntested"},
		"any GPU":                    {"h100-80gb.gpu.nvidia.com", "gpu.nvidia.com", "is any GPU"},
		"a GPU without its size":     {"h100-80gb.gpu.nvidia.com", "mig.nvidia.com", "needs a name, memoryGB and selectors"},
		"a GPU that is too small":    {"h100-80gb.gpu.nvidia.com", "a10-24gb.gpu.nvidia.com", "a10-24gb has 24 GB, and the profile needs 40"},
		"a GPU twice":                {"b200-180gb", "h100-80gb", "is there twice"},
		"more tokens than there are": {"maxModelLen: 32768", "maxModelLen: 131072", "over the model's 65536"},
		"no length":                  {"maxModelLen: 32768, ", "", "maxModelLen is missing"},
		"an engine without a chart":  {"engine: vllm", "engine: sglang", "the apps run vllm alone"},
		"another intent":             {"intent: standard", "intent: fast", "an intent is one of"},
		"two pods":                   {"pods: 1", "pods: 2", "one group of one pod"},
		"the chart's own argument":   {"--seed=7", "--port=80", "--port comes from the chart"},
		"a value as an argument":     {"--seed=7", "--max-num-seqs=8", "--max-num-seqs comes from the chart"},
		"a part over the whole":      {"maxNumSeqs: 64", "gpuMemoryUtilization: 90", "gpuMemoryUtilization is a part of 1"},
		"no memory for the cache":    {"maxNumSeqs: 64", "kvOffload: {sizeGiB: 0}", "kvOffload.sizeGiB is"},
		"pictures of a profile":      {"maxNumSeqs: 64", "imageInput: {offered: true}", "values.imageInput: it is of the model"},
		"the model's own code":       {"--seed=7", "--trust-remote-code", "runs the model's own code"},
		"two words in an argument":   {"[--seed=7]", "[--seed, 7]", `"7" is no argument`},
		"a value without its name":   {"[--seed=7]", `[--seed, "7"]`, `"7" is no argument`},
		"a result while it waits":    {"{status: pending}}\n    - {dev", "{status: pending, driver: x}}\n    - {dev", "is pending, and has a result"},
		"a test without results":     {"{status: pending}}\n    - {dev", "{status: passed}}\n    - {dev", "needs of, date"},
		"a failure without a reason": {"{status: pending}}\n    - {dev", "{status: failed, of: x, date: 2026-12-31, chart: 1.2.0, engineVersion: 0.36.0}}\n    - {dev", "does not say why"},
		"an unmeasured pass":         {"{status: pending}}\n    - {dev", "{status: passed, of: x, date: \"2026-12-31\", chart: 1.2.0, engineVersion: 0.36.0}}\n    - {dev", "as measured on it"},
	} {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(file, c.old) {
				t.Fatalf("the file has no %q", c.old)
			}
			_, err := Parse([]byte(strings.Replace(file, c.old, c.new, 1)))
			if err == nil || !strings.Contains(err.Error(), c.message) {
				t.Fatalf("got %v, not %q", err, c.message)
			}
		})
	}
}

func TestAPassHasEveryCheck(t *testing.T) {
	m := parse(t, file)
	for name, c := range map[string]struct {
		check, result string
		ok            bool
	}{
		"all":                    {"chat", CheckPassed, true},
		"a model without tools":  {"tools", CheckNotApplicable, true},
		"tools that failed":      {"tools", CheckFailed, false},
		"no chat":                {"chat", "", false},
		"a chat model's no chat": {"chat", CheckNotApplicable, false},
	} {
		t.Run(name, func(t *testing.T) {
			pass(m, 0, 0)
			test := m.Profiles[0].GPU.Classes[0].Test
			test.Checks[c.check] = c.result
			if err := test.check("chat"); (err == nil) != c.ok {
				t.Fatalf("got %v", err)
			}
		})
	}
}

// measure gives the class a result of its test's settings. The numbers are made up.
func measure(m *Model, p, c int, with, without float64) {
	class := &m.Profiles[p].GPU.Classes[c]
	class.Performance = []Performance{{Of: class.Test.Of, Date: "2026-12-31", EngineVersion: on.EngineVersion, Replicas: 1,
		Workload: Workload{InputTokens: 16000, OutputTokens: 500}, Goal: Goal{TTFTMs: 2000, ITLMs: 40, Attainment: 0.95},
		MaxRequestsPerSecond: with, WithoutRequestsPerSecond: without,
		MaxParallel: 60, Steps: []LoadLevel{{Parallel: 1, TTFTMs: 350}, {Parallel: 60, TTFTMs: 1200}}}}
}

func TestPerformanceHasItsConditions(t *testing.T) {
	for name, c := range map[string]struct {
		change  func(*Model, *Performance)
		message string
	}{
		"all":                      {func(*Model, *Performance) {}, ""},
		"no settings":              {func(_ *Model, r *Performance) { r.Of = "" }, "it needs of"},
		"no date":                  {func(_ *Model, r *Performance) { r.Date = "" }, "it needs of"},
		"no vLLM":                  {func(_ *Model, r *Performance) { r.EngineVersion = "" }, "it needs of"},
		"no replicas":              {func(_ *Model, r *Performance) { r.Replicas = 0 }, "it needs of"},
		"no output":                {func(_ *Model, r *Performance) { r.Workload.OutputTokens = 0 }, "workload needs"},
		"more than it takes":       {func(_ *Model, r *Performance) { r.Workload.InputTokens = 32768 }, "the profile takes 32768"},
		"no goal":                  {func(_ *Model, r *Performance) { r.Goal = Goal{} }, "goal needs"},
		"percent":                  {func(_ *Model, r *Performance) { r.Goal.Attainment = 95 }, "a part of 1"},
		"no number":                {func(_ *Model, r *Performance) { r.MaxRequestsPerSecond = 0 }, "is what was measured"},
		"no requests at once":      {func(_ *Model, r *Performance) { r.MaxParallel = 0 }, "maxParallel is the most"},
		"steps without the most":   {func(_ *Model, r *Performance) { r.Steps = r.Steps[:1] }, "maxParallel is the most"},
		"steps that go down":       {func(_ *Model, r *Performance) { r.Steps[1].Parallel = 1 }, "maxParallel is the most"},
		"nothing to leave out":     {func(_ *Model, r *Performance) { r.WithoutRequestsPerSecond = 1 }, "nothing to leave out"},
		"no gain to compare":       {func(m *Model, _ *Performance) { m.Profiles[0].Values.KVOffload = &KVOffload{SizeGiB: 64} }, "withoutRequestsPerSecond is missing"},
		"no test":                  {func(m *Model, _ *Performance) { m.Profiles[0].GPU.Classes[0].Test = Test{Status: Pending} }, "whose test on this GPU has passed"},
		"a profile that is not so": {func(m *Model, _ *Performance) { m.Profiles[0].Unavailable = "Later." }, "is unavailable, and has performance"},
	} {
		t.Run(name, func(t *testing.T) {
			m := parse(t, file)
			pass(m, 0, 0)
			measure(m, 0, 0, 4.6, 0)
			c.change(m, &m.Profiles[0].GPU.Classes[0].Performance[0])
			_, err := Parse([]byte(marshal(m)))
			if c.message == "" && err != nil || c.message != "" && (err == nil || !strings.Contains(err.Error(), c.message)) {
				t.Fatalf("got %v, not %q", err, c.message)
			}
		})
	}
}

// The card has the numbers of the settings that the app has, and of no others.
func TestTheCardHasThePerformance(t *testing.T) {
	m := parse(t, file)
	pass(m, 0, 0)
	if card := m.card(on, m.Options(on)); strings.Contains(card, "erformance") {
		t.Fatalf("nothing was measured, and the card is\n%s", card)
	}
	measure(m, 0, 0, 4.6, 0)
	if card := m.card(on, m.Options(on)); !strings.Contains(card, "maxRequestsPerSecond: 4.6") || !strings.Contains(card, "inputTokens: 16000") ||
		!strings.Contains(card, "maxParallel: 60") || !strings.Contains(card, "ttftMs: 1200") {
		t.Fatalf("the card is\n%s", card)
	}
	m.Profiles[0].GPU.Classes[0].Performance[0].Of = "another"
	if card := m.card(on, m.Options(on)); strings.Contains(card, "erformance") {
		t.Fatalf("the numbers of other settings are in the card\n%s", card)
	}
	m = parse(t, untestedFile)
	pass(m, 0, 0)
	measure(m, 0, 0, 4.6, 0)
	m.Profiles[0].Values.MaxNumSeqs = 32
	if card := m.card(on, m.Options(on)); strings.Contains(card, "erformance") {
		t.Fatalf("a profile that waits for its test has numbers\n%s", card)
	}
}

// What makes some loads slower is offered with a gain that was measured, on that GPU and of these settings.
func TestAGainIsMeasured(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*Model)
		want   []string
	}{
		"not tested":   {func(*Model) {}, nil},
		"not measured": {func(m *Model) { pass(m, 0, 0) }, nil},
		"a gain":       {func(m *Model) { pass(m, 0, 0); measure(m, 0, 0, 4.6, 3.1) }, []string{"standard-h100-80gb"}},
		"too little":   {func(m *Model) { pass(m, 0, 0); measure(m, 0, 0, 3.2, 3.1) }, nil},
		"a loss":       {func(m *Model) { pass(m, 0, 0); measure(m, 0, 0, 2, 3.1) }, nil},
		"of others": {func(m *Model) {
			pass(m, 0, 0)
			measure(m, 0, 0, 4.6, 3.1)
			m.Profiles[0].GPU.Classes[0].Performance[0].Of = "another"
		}, nil},
	} {
		for feature, with := range map[string]func(*Model){
			"offload":     func(m *Model) { m.Profiles[0].Values.KVOffload = &KVOffload{SizeGiB: 64} },
			"speculative": func(m *Model) { m.Profiles[0].Values.SpeculativeConfig = map[string]interface{}{"method": "mtp"} },
		} {
			for _, text := range []string{file, untestedFile} {
				t.Run(name+" "+feature, func(t *testing.T) {
					m := parse(t, text)
					with(m)
					c.change(m)
					if got := usable(m, on); !reflect.DeepEqual(got, c.want) {
						t.Fatalf("got %v, not %v", got, c.want)
					}
				})
			}
		}
	}
}

// untestedFile is file with its profiles offered before their tests.
var untestedFile = strings.Replace(file, "chartVersion: 1.0.0", "chartVersion: 0.1.0\nofferUntested: true", 1)

func TestAnUntestedProfileIsOfferedAsSuch(t *testing.T) {
	both := []string{"standard-h100-80gb", "standard-b200-180gb"}
	for name, c := range map[string]struct {
		change func(*Model)
		want   []string
		marked int
	}{
		"both wait":             {func(*Model) {}, both, 2},
		"one has passed":        {func(m *Model) { pass(m, 0, 0) }, both, 1},
		"both have passed":      {func(m *Model) { pass(m, 0, 0); pass(m, 0, 1) }, both, 0},
		"one was simulated":     {func(m *Model) { m.Profiles[0].GPU.Classes[0].Test.Status = Simulated }, both, 2},
		"one was of another":    {func(m *Model) { pass(m, 0, 0); m.Profiles[0].GPU.Classes[0].Test.Of = "x" }, both, 2},
		"one has failed":        {func(m *Model) { m.Profiles[0].GPU.Classes[0].Test.Status = Failed }, both[1:], 1},
		"it is not to be had":   {func(m *Model) { m.Profiles[0].Unavailable = "Later." }, nil, 0},
		"without offerUntested": {func(m *Model) { m.OfferUntested = false; pass(m, 0, 1) }, both[1:], 0},
	} {
		t.Run(name, func(t *testing.T) {
			m := parse(t, untestedFile)
			c.change(m)
			if got := usable(m, on); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, not %v", got, c.want)
			}
			if c.want == nil {
				return
			}
			files, err := m.Files(on, m.Options(on), "data:image/svg+xml;base64,AA==")
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Count(files["values.schema.json"], "(not tested yet)"); got != c.marked {
				t.Errorf("the form marks %d, not %d", got, c.marked)
			}
			if got := strings.Count(files["README.md"], "| not yet |"); got != c.marked {
				t.Errorf("the README marks %d, not %d", got, c.marked)
			}
			for name, words := range map[string]string{"Chart.yaml": "Not tested on a GPU yet", "values.yaml": "One that is not tested yet"} {
				if strings.Contains(files[name], words) != (c.marked > 0) {
					t.Errorf("%s with %d untested profiles is\n%s", name, c.marked, files[name])
				}
			}
			// The page never gives the result of a test that does not count.
			if got := strings.Count(files["model.yaml"], "status: passed"); got != len(c.want)-c.marked {
				t.Errorf("model.yaml has %d passed tests", got)
			}
		})
	}
}

// Only what passed the test, as it is now, is in an app.
func TestOnlyATestedProfileIsInTheApp(t *testing.T) {
	m := parse(t, file)
	if got := usable(m, on); got != nil {
		t.Fatalf("without a test there is %v", got)
	}
	if _, err := m.Files(on, m.Options(on), ""); err == nil {
		t.Fatal("a model without a tested profile has a chart")
	}
	pass(m, 0, 0)
	want := []string{"standard-h100-80gb"}
	if got := usable(m, on); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, not %v", got, want)
	}
	for _, status := range []string{Simulated, Failed} {
		m.Profiles[0].GPU.Classes[0].Test.Status = status
		if got := usable(m, on); got != nil {
			t.Errorf("with a test that %s there is %v", status, got)
		}
	}
	m.Profiles[0].GPU.Classes[0].Test.Status = Passed
	for name, change := range map[string]func(*Model, *On){
		"another commit":           func(m *Model, _ *On) { m.Source.Revision = strings.Repeat("a", 40) },
		"another argument":         func(m *Model, _ *On) { m.Engines["vllm"] = EngineSettings{MinVersion: "0.35.0"} },
		"another length":           func(m *Model, _ *On) { m.Profiles[0].Values.MaxModelLen = 65536 },
		"another number of GPUs":   func(m *Model, _ *On) { m.Profiles[0].GPU.PodGroups[0].GPUsPerPod = 1 },
		"another chart":            func(_ *Model, on *On) { on.Chart = "1.3.0" },
		"another version of vLLM":  func(_ *Model, on *On) { on.EngineVersion = "0.37.0" },
		"the profile is withdrawn": func(m *Model, _ *On) { m.Profiles[0].Unavailable = "Not now." },
	} {
		t.Run(name, func(t *testing.T) {
			m, on := parse(t, file), on
			pass(m, 0, 0)
			change(m, &on)
			if got := usable(m, on); got != nil {
				t.Errorf("the test of before counts: %v", got)
			}
		})
	}
	// What people read is no part of a test.
	m.Description, m.ChartVersion, m.Icon = "Another.", "1.0.1", "openai"
	if got := usable(m, on); !reflect.DeepEqual(got, want) {
		t.Errorf("another description takes %v away", want)
	}
}

func TestTheChart(t *testing.T) {
	m := parse(t, file)
	pass(m, 0, 1)
	files, err := m.Files(on, m.Options(on), "data:image/svg+xml;base64,AA==")
	if err != nil {
		t.Fatal(err)
	}
	var values struct {
		VLLM struct {
			Profile     string                            `json:"profile"`
			Profiles    map[string]map[string]interface{} `json:"profiles"`
			Image       Image                             `json:"image"`
			Persistence struct{ Size string }             `json:"persistence"`
		} `json:"vllm"`
	}
	if err := yaml.Unmarshal([]byte(files["values.yaml"]), &values); err != nil {
		t.Fatal(err)
	}
	v := values.VLLM
	if want := map[string]map[string]interface{}{"standard-b200-180gb": {
		"maxModelLen": 32768.0, "maxNumSeqs": 64.0, "extraArgs": []interface{}{"--seed=7"},
		"gpu": map[string]interface{}{"count": 2.0, "deviceClass": "b200-180gb.gpu.nvidia.com"},
	}}; v.Profile != "standard-b200-180gb" || !reflect.DeepEqual(v.Profiles, want) {
		t.Errorf("the profile is %s of %v", v.Profile, v.Profiles)
	}
	// A site's mirror goes before an image in the app's own values alone.
	if v.Image != on.Image {
		t.Errorf("the image is %v", v.Image)
	}
	if v.Persistence.Size != "40Gi" {
		t.Errorf("the volume has %s", v.Persistence.Size)
	}
	var schema map[string]interface{}
	if err := json.Unmarshal([]byte(files["values.schema.json"]), &schema); err != nil {
		t.Fatal(err)
	}
	profile := schema["properties"].(map[string]interface{})["vllm"].(map[string]interface{})["properties"].(map[string]interface{})["profile"].(map[string]interface{})
	if got := fmt.Sprint(profile["options"]); got != "[map[label:Standard: 2 × B200 180GB, up to 32,768 tokens value:standard-b200-180gb]]" {
		t.Errorf("the form offers %v", got)
	}
	if !strings.Contains(files["README.md"], "- Many users at once: Later.") || strings.Contains(files["README.md"], "H100 80GB |") == strings.Contains(files["README.md"], "standard-h100") {
		t.Errorf("the README is\n%s", files["README.md"])
	}
	// A profile that waits for its test is the catalog's matter. One that is unavailable is shown.
	if card := files["model.yaml"]; strings.Contains(card, "h100") || !strings.Contains(card, "unavailable: Later.") {
		t.Errorf("model.yaml is\n%s", card)
	}
}

func TestATokenizerInADirectoryOfItsOwn(t *testing.T) {
	t.Parallel()
	m := parse(t, strings.Replace(file, "weightsGB: 30.87", "weightsGB: 30.87, tokenizer: compat", 1))
	pass(m, 0, 0)
	files, err := m.Files(on, m.Options(on), "data:image/svg+xml;base64,AA==")
	if err != nil {
		t.Fatal(err)
	}
	var values struct {
		VLLM struct {
			Model struct{ Tokenizer string } `json:"model"`
		} `json:"vllm"`
	}
	if err := yaml.Unmarshal([]byte(files["values.yaml"]), &values); err != nil || values.VLLM.Model.Tokenizer != "compat" {
		t.Errorf("the app has the tokenizer %q: %v", values.VLLM.Model.Tokenizer, err)
	}
	// The engine was asked of the model with this tokenizer, and not with the one beside config.json.
	request := EngineRequests([]*Model{m})[0]
	if request.Tokenizer != "compat" {
		t.Errorf("the engine is asked %v", request)
	}
	other := EngineCheck{EngineRequest: request, ConfigArchitecture: "A", Supported: true}
	other.Tokenizer = ""
	err = (&EngineChecks{Engine: "vllm", Version: "0.36.0", Checks: []EngineCheck{other}}).Refuses(m)
	if err == nil || !strings.Contains(err.Error(), "was not asked about") {
		t.Errorf("got %v", err)
	}
	text := strings.Replace(file, "weightsGB: 30.87", "weightsGB: 30.87, tokenizer: compat", 1)
	_, err = Parse([]byte(strings.Replace(text, "engines:\n", "engines:\n  dynamo: {minVersion: 1.8.0}\n", 1)))
	if err == nil || !strings.Contains(err.Error(), "takes no source.tokenizer") {
		t.Errorf("with Dynamo: %v", err)
	}
}

func TestTheEngineAnswersForEachProfile(t *testing.T) {
	m := parse(t, file)
	requests := EngineRequests([]*Model{m})
	if want := []EngineRequest{{ID: "o/M-1B", Revision: m.Source.Revision, Args: []string{"--max-model-len=32768", "--max-num-seqs=64", "--tool-call-parser=hermes", "--seed=7"}}}; !reflect.DeepEqual(requests, want) {
		t.Fatalf("it asks %v", requests)
	}
	good := EngineCheck{EngineRequest: requests[0], ConfigArchitecture: "A", Architecture: "B", Supported: true}
	for name, c := range map[string]struct {
		version string
		change  func(*EngineCheck)
		message string
	}{
		"supported":            {"0.36.0", func(*EngineCheck) {}, ""},
		"not supported":        {"0.36.0", func(e *EngineCheck) { e.Supported, e.Reason = false, "no such architecture" }, "does not run it: no such architecture"},
		"not asked":            {"0.36.0", func(e *EngineCheck) { e.Args = e.Args[1:] }, "was not asked about"},
		"another commit":       {"0.36.0", func(e *EngineCheck) { e.Revision = strings.Repeat("a", 40) }, "was not asked about"},
		"another architecture": {"0.36.0", func(e *EngineCheck) { e.ConfigArchitecture = "C" }, "config.json of that commit has C"},
		"too old a vLLM":       {"0.34.2", func(*EngineCheck) {}, "it needs vllm 0.35.0"},
	} {
		t.Run(name, func(t *testing.T) {
			e := good
			c.change(&e)
			err := (&EngineChecks{Engine: "vllm", Version: c.version, Checks: []EngineCheck{e}}).Refuses(m)
			if c.message == "" && err != nil || c.message != "" && (err == nil || !strings.Contains(err.Error(), c.message)) {
				t.Fatalf("got %v, not %q", err, c.message)
			}
		})
	}
}

func TestTheCardHasTheAPIs(t *testing.T) {
	m := parse(t, file)
	m.OfferUntested = true
	dir := t.TempDir()
	if apis, err := LoadAPIs(dir, "vllm", "0.36.0"); apis != nil || err != nil {
		t.Fatalf("a catalog that asked nothing has %v (%v)", apis, err)
	}
	asked := APIRequests([]*Model{m})
	if len(asked) != 1 || asked[0].Name != "m-1b" || asked[0].Kind != "chat" || asked[0].ID != "o/M-1B" {
		t.Fatalf("it asks %v", asked)
	}
	check := APICheck{EngineRequest: asked[0].EngineRequest, APIs: []API{
		{Path: "/v1/chat/completions", Answers: true, Features: map[string]bool{"tools": true}, Limits: map[string]bool{"requests": true}},
		{Path: "/v1/embeddings"},
	}}
	card := func(c APICheck) string {
		t.Helper()
		text := marshal(APIChecks{Engine: "vllm", Version: "0.36.0", Gateway: "v1", Date: "2026-12-31", Checks: []APICheck{c}})
		file := filepath.Join(dir, "catalog/apis/vllm-0.36.0.yaml")
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		apis, err := LoadAPIs(dir, "vllm", "0.36.0")
		if err != nil {
			t.Fatal(err)
		}
		on := On{Chart: "1.2.0", EngineVersion: "0.36.0", APIs: apis}
		return m.card(on, m.Options(on))
	}
	want := `apis:
  date: "2026-12-31"
  engineVersion: 0.36.0
  gateway: v1
  paths:
  - answers: true
    features:
      tools: true
    limits:
      requests: true
    path: /v1/chat/completions
  - answers: false
    path: /v1/embeddings
`
	if got := card(check); !strings.Contains(got, want) {
		t.Errorf("the card is\n%s", got)
	}
	// Other arguments may open or close an API, so what was found before does not count.
	check.Args = append([]string{"--runner=pooling"}, check.Args...)
	if got := card(check); strings.Contains(got, "apis:") {
		t.Errorf("another model's table is in the card\n%s", got)
	}
}

// site is a catalog with the model file and the engine's answer.
func site(t *testing.T, change func(*Model)) string {
	t.Helper()
	dir := t.TempDir()
	put := func(name, text string) {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := parse(t, file)
	change(m)
	put("catalog/models/m-1b.yaml", marshal(m))
	r, _ := json.Marshal([]EngineCheck{{EngineRequest: EngineRequests([]*Model{m})[0], ConfigArchitecture: "A", Supported: true}})
	put("catalog/engines/vllm-0.36.0.yaml", "engine: vllm\nversion: 0.36.0\nchecks: "+string(r)+"\n")
	put("catalog/levels.yaml", "charts:\n  vllm: minimal\n"+blockStart+"  gone: full\n"+blockEnd)
	put("catalog/import-config.yaml", "appCategory:\n"+blockStart+blockEnd)
	put("catalog/icons/models/qwen.svg", "<svg/>")
	put("charts/vllm/Chart.yaml", "name: vllm\nversion: 1.2.0\nappVersion: \"0.36.0\"\n")
	put("charts/vllm/values.yaml", "image: {registry: quay.io, repository: a/vllm, tag: v0.36.0}\n")
	put("charts/vllm/templates/a.yaml", "a: b\n")
	put("charts/llama-cpp/Chart.yaml", "name: llama-cpp\nversion: 1.0.0\nappVersion: b13880\n")
	put("charts/llama-cpp/values.yaml", "image: {registry: ghcr.io, repository: a/llama.cpp, tag: server-b13880}\n")
	put("charts/llama-cpp/templates/b.yaml", "b: c\n")
	return dir
}

func TestMake(t *testing.T) {
	dir := site(t, func(m *Model) { pass(m, 0, 0) })
	made, err := Make(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(made.Charts, []string{"m-1b"}) || len(made.Left) != 2 {
		t.Fatalf("it makes %v, and leaves %v", made.Charts, made.Left)
	}
	for name, want := range map[string]string{
		"catalog/levels.yaml":                      "charts:\n  vllm: minimal\n" + blockStart + "  m-1b: minimal\n" + blockEnd,
		"catalog/import-config.yaml":               "appCategory:\n" + blockStart + "  m-1b: \"AI Models\"\n" + blockEnd,
		"charts/m-1b/charts/vllm/templates/a.yaml": "a: b\n",
		"hack/vendor/charts/m-1b.yaml":             "# Made by make models from catalog/models/m-1b.yaml; do not edit it.\n- local: vllm\n",
	} {
		if made.Files[name] != want {
			t.Errorf("%s is %q, not %q", name, made.Files[name], want)
		}
	}
	for name, text := range made.Files {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stale := func() []string {
		t.Helper()
		made, err := Make(dir)
		if err != nil {
			t.Fatal(err)
		}
		out, err := made.Stale(dir)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := stale(); got != nil {
		t.Errorf("just made, and stale: %v", got)
	}
	extra := filepath.Join(dir, "charts/m-1b/templates/more.yaml")
	if err := os.WriteFile(extra, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := stale(); !reflect.DeepEqual(got, []string{"charts/m-1b/templates/more.yaml"}) {
		t.Errorf("a file by hand is not seen: %v", got)
	}
	if err := os.Remove(extra); err != nil {
		t.Fatal(err)
	}
	// Another version of the chart takes the test away, and the released app must not go unseen.
	if err := os.WriteFile(filepath.Join(dir, "charts/vllm/Chart.yaml"), []byte("name: vllm\nversion: 1.3.0\nappVersion: \"0.36.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	made, err = Make(dir)
	if err != nil {
		t.Fatal(err)
	}
	if lost, err := made.Lost(dir); err != nil || !reflect.DeepEqual(lost, []string{"m-1b"}) {
		t.Errorf("lost are %v (%v)", lost, err)
	}
}

func TestMakeKeepsOffOtherCharts(t *testing.T) {
	dir := site(t, func(m *Model) { pass(m, 0, 0) })
	if err := os.MkdirAll(filepath.Join(dir, "charts/m-1b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "charts/m-1b/Chart.yaml"), []byte("name: m-1b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Make(dir); err == nil || !strings.Contains(err.Error(), "that no model file made") {
		t.Fatalf("got %v", err)
	}
}

// The App Store's page of a model rounds the same size: they must not differ by a tenth.
func TestASizeRoundsAHalfUp(t *testing.T) {
	for size, want := range map[float64]string{65.25: "65.3", 14.49: "14.5", 1.2: "1.2", 30: "30.0"} {
		if got := gb(size); got != want {
			t.Errorf("gb(%v) = %s, want %s", size, got, want)
		}
	}
}

// Dynamo's settings are for the console, beside the values of the app itself.
func TestDistributedValues(t *testing.T) {
	const dynamo = "  dynamo: {minVersion: 1.8.0, extraArgs: [--dyn-tool-call-parser=hermes]}\nprofiles:"
	with := strings.Replace(file, "profiles:", dynamo, 1)
	for name, c := range map[string]struct {
		text string
		want map[string]interface{}
	}{
		"without": {text: file},
		"with": {text: with, want: map[string]interface{}{
			"model":         map[string]interface{}{"id": "o/M-1B", "revision": "0123456789abcdef0123456789abcdef01234567"},
			"persistence":   map[string]interface{}{"size": "40Gi"},
			"extraArgs":     []interface{}{"--dyn-tool-call-parser=hermes"},
			"gateway":       map[string]interface{}{"register": true},
			"networkPolicy": map[string]interface{}{"sameProject": false},
			"apiKeySecret":  map[string]interface{}{"name": KeySecret},
		}},
	} {
		m := parse(t, c.text)
		pass(m, 0, 0)
		files, err := m.Files(on, m.Options(on), "data:image/svg+xml;base64,AA==")
		if err != nil {
			t.Fatal(err)
		}
		var values struct {
			Distributed map[string]interface{} `json:"distributed"`
		}
		if err := yaml.Unmarshal([]byte(files["values.yaml"]), &values); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(values.Distributed, c.want) {
			t.Errorf("%s: %v", name, values.Distributed)
		}
	}
	for _, text := range []string{
		strings.Replace(with, "minVersion: 1.8.0,", "minVersion: 1.8.0, maxNumSeqs: 8,", 1),
		strings.Replace(with, "kind: chat", "kind: embedding", 1),
	} {
		if _, err := Parse([]byte(text)); err == nil || !strings.Contains(err.Error(), "engines.dynamo has") {
			t.Errorf("%v", err)
		}
	}
}

// An app's list takes the place of the chart's, so it has both.
func TestFilesThatAreNotDownloaded(t *testing.T) {
	t.Parallel()
	with := on
	with.Exclude = []string{"*.pth"}
	m := parse(t, untestedFile)
	use := m.Options(with)[:1]
	if values := m.valuesYAML(with, use); strings.Contains(values, "exclude") {
		t.Fatalf("the chart's own list is enough, and the values are\n%s", values)
	}
	m.Source.Exclude = []string{"model-*.safetensors"}
	values := m.valuesYAML(with, use)
	var got struct {
		VLLM struct {
			Model struct {
				Exclude []string `json:"exclude"`
			} `json:"model"`
		} `json:"vllm"`
	}
	if err := yaml.Unmarshal([]byte(values), &got); err != nil {
		t.Fatal(err)
	}
	if want := []string{"*.pth", "model-*.safetensors"}; !reflect.DeepEqual(got.VLLM.Model.Exclude, want) {
		t.Fatalf("got %v, not %v", got.VLLM.Model.Exclude, want)
	}
}

func TestTheCardHasThePlaceOnTheShelf(t *testing.T) {
	t.Parallel()
	m := parse(t, file)
	if card := m.card(on, m.Options(on)); !strings.Contains(card, "order: 10") || strings.Contains(card, "featured") {
		t.Fatalf("the card is\n%s", card)
	}
	m.Featured = true
	if card := m.card(on, m.Options(on)); !strings.Contains(card, "featured: true") {
		t.Fatalf("the card is\n%s", card)
	}
}

func TestTwoModelsHaveNoPlaceTogether(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "catalog", "models"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"m-1b": file, "m-2b": strings.Replace(file, "name: m-1b", "name: m-2b", 1)} {
		if err := os.WriteFile(filepath.Join(dir, "catalog", "models", name+".yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "order 10 is that of m-1b too") {
		t.Fatalf("got %v", err)
	}
}

// A model that does not run on a processor has what its engine answers, and only its own parser makes it call tools.
func TestTheAPIsOfTheEngine(t *testing.T) {
	t.Parallel()
	m := parse(t, file)
	other := func(pooling bool, path string, features map[string]bool) APICheck {
		c := APICheck{EngineRequest: EngineRequest{ID: "o/another", Args: []string{"--max-model-len=1024"}},
			APIs: []API{{Path: path, Answers: true, Features: features}}}
		if pooling {
			c.Args = append(c.Args, poolingArg)
		}
		return c
	}
	with := on
	with.APIs = &APIChecks{Date: "2027-01-01", Version: "0.36.0", Checks: []APICheck{
		other(true, "/v1/embeddings", map[string]bool{"a": true, "b": true, "c": true, "d": true}),
		other(false, "/v1/completions", map[string]bool{"stream": true}),
		other(false, "/v1/chat/completions", map[string]bool{"stream": true, "tools": true}),
	}}
	card := m.card(with, m.Options(with))
	if !strings.Contains(card, "byEngine: true") || !strings.Contains(card, "/v1/chat/completions") || strings.Contains(card, "/v1/embeddings") || !strings.Contains(card, "tools: true") {
		t.Fatalf("the card is\n%s", card)
	}
	engine := m.Engines[Engine]
	engine.ExtraArgs = nil
	m.Engines[Engine] = engine
	if card := m.card(with, m.Options(with)); !strings.Contains(card, "tools: false") {
		t.Fatalf("a model without a parser of tools calls them in\n%s", card)
	}
	with.APIs.Checks = with.APIs.Checks[:1]
	if card := m.card(with, m.Options(with)); strings.Contains(card, "byEngine") {
		t.Fatalf("a chat model has the APIs of an embedding model in\n%s", card)
	}
}
