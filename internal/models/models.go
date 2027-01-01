// Package models reads the model files (catalog/models), each a model with the ways to run it, and
// makes an app of each: the chart charts/<model>, which wraps charts/vllm. A way to run a model is a
// profile, and one that has not passed the test on its GPU is not in the app; a model without one that
// has is no app at all (hack/models, make models). A model that processors alone run wraps charts/llama-cpp,
// beside charts/vllm or instead of it.
package models

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Masterminds/semver/v3"
	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-app-catalog/internal/descriptions"
)

const (
	// Dir is where the model files are, under the repository's top.
	Dir = "catalog/models"
	// Engine is the one engine the apps run on a GPU, the chart charts/vllm. Another's profiles may be in a
	// model file, with the reason why they cannot be had.
	Engine = "vllm"
	// Distributed is the engine of the app dynamo-model, which spreads a model over several workers.
	Distributed = "dynamo"
)

// Model is a model file.
type Model struct {
	// Name is the app's and the chart's, and the file's.
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	// Description says what the model is for, in one sentence, and Descriptions the same in the console's other languages.
	Description  string            `json:"description"`
	Descriptions map[string]string `json:"descriptions"`
	// Use is what the model is best at, by which the App Store sorts the models.
	Use string `json:"use"`
	// Order is the model's place on the App Store's shelf, the smallest first, and Featured puts it over the shelf. They
	// go by what the model is good for, not by its test.
	Order    int  `json:"order"`
	Featured bool `json:"featured,omitempty"`
	// Languages are those the maker says the model knows, nil where the maker does not say it.
	Languages *Languages `json:"languages,omitempty"`
	// Parameters is how many the maker says it has, for a model whose name does not say it.
	Parameters int64 `json:"parameters,omitempty"`
	// Reasoning is how a request tells the model to reason, nil for a model that does not, or that nobody can tell.
	Reasoning *Reasoning `json:"reasoning,omitempty"`
	// ChartVersion is the app's. A change of this file is a new one.
	ChartVersion string `json:"chartVersion"`
	// Kind is chat or embedding.
	Kind string `json:"kind"`
	// Icon names a file of catalog/icons/models, without its extension: the maker's logo.
	Icon string `json:"icon"`
	// Level is the least level of the catalog that has the app (catalog/levels.yaml).
	Level string `json:"level"`
	// OfferUntested puts the profiles that wait for their test into the app too, named as such: the app then
	// has a version below 1.0.0, and 1.0.0 is the first whose profiles have all passed.
	OfferUntested bool `json:"offerUntested,omitempty"`
	// ContextLength is the most tokens the model takes, a request and its answer together.
	ContextLength int          `json:"contextLength"`
	Source        Source       `json:"source"`
	License       License      `json:"license"`
	Requirements  Requirements `json:"requirements"`
	// Engines are the engines that run the model, by name.
	Engines  map[string]EngineSettings `json:"engines"`
	Profiles []Profile                 `json:"profiles"`
	// CPU is how the model runs without a GPU, nil for one that does not. A model without profiles has no source of its own.
	CPU *CPU `json:"cpu,omitempty"`
}

// Languages are how many languages a model knows, as its maker says.
type Languages struct {
	Count int `json:"count"`
	// AtLeast is for a maker who says "over 100".
	AtLeast bool `json:"atLeast,omitempty"`
	// Korean is true where the maker names it, and not where one may only suppose it.
	Korean bool `json:"korean,omitempty"`
}

// Reasoning is what a request may set of it.
type Reasoning struct {
	// Levels are the depths of reasoning_effort that the model knows, 0 for none.
	Levels int `json:"levels,omitempty"`
	// Switch: a request can have the model answer without reasoning.
	Switch bool `json:"switch,omitempty"`
}

// uses are what a model may be best at, by kind.
var uses = map[string][]string{
	"chat":      {"chat", "reasoning", "coding", "korean", "guardrail"},
	"embedding": {"embedding"},
}

// Source is where the model comes from.
type Source struct {
	// ID is <owner>/<name> on Hugging Face, and Revision a commit: a branch may change under a test.
	ID       string `json:"id"`
	Revision string `json:"revision"`
	// Architecture is the first of that commit's config.json.
	Architecture string `json:"architecture"`
	// WeightsGB is the size of the weights, in 10^9 bytes.
	WeightsGB float64 `json:"weightsGB"`
	// Exclude are the files that the engine does not read, such as weights that are there twice. They are not
	// downloaded, and weightsGB does not count them.
	Exclude []string `json:"exclude,omitempty"`
	// Tokenizer is the directory of the repository with the tokenizer, where that is not beside config.json.
	Tokenizer string `json:"tokenizer,omitempty"`
	// TokenRequired says that Hugging Face gives the model to an account that has agreed to its terms alone.
	TokenRequired bool `json:"tokenRequired,omitempty"`
}

// License is the model's.
type License struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	// CommercialUse: a model that forbids it is no app of the catalog.
	CommercialUse bool `json:"commercialUse"`
}

// Requirements are what the cluster needs, for the app's description.
type Requirements struct {
	Kubernetes   string `json:"kubernetes"`
	NvidiaDriver string `json:"nvidiaDriver,omitempty"`
}

// EngineSettings are an engine's for this model, whatever the profile.
type EngineSettings struct {
	// MinVersion is the lowest version known to run the model.
	MinVersion string `json:"minVersion"`
	// Settings go into modelDefaults of charts/vllm.
	Settings `json:",inline"`
}

// Settings are those of a profile of charts/vllm, but for its GPUs. extraArgs is a list here: one
// string split at its spaces breaks a value that has one.
type Settings struct {
	MaxModelLen          int     `json:"maxModelLen,omitempty"`
	MaxNumSeqs           int     `json:"maxNumSeqs,omitempty"`
	MaxNumBatchedTokens  int     `json:"maxNumBatchedTokens,omitempty"`
	GPUMemoryUtilization float64 `json:"gpuMemoryUtilization,omitempty"`
	// SpeculativeConfig is --speculative-config. A profile's replaces the engine's whole.
	SpeculativeConfig map[string]interface{} `json:"speculativeConfig,omitempty"`
	KVOffload         *KVOffload             `json:"kvOffload,omitempty"`
	WeightLoading     *WeightLoading         `json:"weightLoading,omitempty"`
	// ImageInput is an engine's alone: whether users may turn pictures on.
	ImageInput     *ImageInput              `json:"imageInput,omitempty"`
	ExtraArgs      []string                 `json:"extraArgs,omitempty"`
	ExtraEnv       []map[string]interface{} `json:"extraEnv,omitempty"`
	StartupMinutes int                      `json:"startupMinutes,omitempty"`
	ShmSize        string                   `json:"shmSize,omitempty"`
	Resources      map[string]interface{}   `json:"resources,omitempty"`
}

// KVOffload is the memory of the node for the KV cache. AI storage is the cluster's, so no model file has it.
type KVOffload struct {
	SizeGiB int `json:"sizeGiB"`
}

// WeightLoading is how vLLM reads the weights.
type WeightLoading struct {
	Streamer    bool `json:"streamer"`
	Concurrency int  `json:"concurrency,omitempty"`
}

// ImageInput lets the user turn pictures on.
type ImageInput struct {
	Offered bool `json:"offered"`
}

// Profile is a way to run the model, by what it is for.
type Profile struct {
	Intent string `json:"intent"`
	Engine string `json:"engine"`
	// Unavailable is why nobody can have the profile yet. The console shows it with the reason, and
	// no app offers it.
	Unavailable string   `json:"unavailable,omitempty"`
	Values      Settings `json:"values,omitempty"`
	GPU         GPU      `json:"gpu,omitempty"`
}

// GPU is what a profile runs on.
type GPU struct {
	// PodGroups are the pods. charts/vllm has one.
	PodGroups []PodGroup `json:"podGroups,omitempty"`
	// MinMemoryGB is what the profile needs of each GPU, an estimate until a test has measured it.
	MinMemoryGB int `json:"minMemoryGB,omitempty"`
	// Classes are the kinds of GPU to run it on, each with a test of its own.
	Classes []Class `json:"classes,omitempty"`
}

// PodGroup is a number of like pods.
type PodGroup struct {
	Pods       int `json:"pods"`
	GPUsPerPod int `json:"gpusPerPod"`
}

// Class is one kind of GPU.
type Class struct {
	// DeviceClass is the kind's own: a quota that counts GPUs by their kind refuses gpu.nvidia.com.
	DeviceClass string `json:"deviceClass"`
	// Selectors narrow it, such as to the profile of a MIG device. Name and MemoryGB are for one
	// whose name does not have them, as h100-80gb.gpu.nvidia.com does.
	Selectors []string `json:"selectors,omitempty"`
	Name      string   `json:"name,omitempty"`
	MemoryGB  int      `json:"memoryGB,omitempty"`
	Test      Test     `json:"test"`
	// Performance is what was measured of the profile's speed on this GPU. Most have none, and none is shown then.
	Performance []Performance `json:"performance,omitempty"`
}

// Performance is one result of a benchmark, with all that it depends on: a number without that says nothing.
type Performance struct {
	// Of is that of the test: the numbers are of the very settings that passed it, and count no longer than it does.
	Of   string `json:"of"`
	Date string `json:"date"`
	// EngineVersion is vLLM's, and Replicas how many pods shared the load.
	EngineVersion string   `json:"engineVersion"`
	Replicas      int      `json:"replicas"`
	Workload      Workload `json:"workload"`
	Goal          Goal     `json:"goal"`
	// MaxRequestsPerSecond is the most that kept the goal.
	MaxRequestsPerSecond float64 `json:"maxRequestsPerSecond"`
	// WithoutRequestsPerSecond is the same without what the profile has for speed (gains), on the same GPUs and
	// with the same load and goal.
	WithoutRequestsPerSecond float64 `json:"withoutRequestsPerSecond,omitempty"`
	// MaxParallel is the most requests at once that kept the goal: as many people can ask at the same moment. Steps are
	// the times to the first token with fewer and more of them, for the App Store's curve.
	MaxParallel int         `json:"maxParallel"`
	Steps       []LoadLevel `json:"steps"`
}

// LoadLevel is what 95 of 100 requests had to wait for the first token, with so many of them at once.
type LoadLevel struct {
	Parallel int `json:"parallel"`
	TTFTMs   int `json:"ttftMs"`
}

// Workload is what each request of a benchmark was.
type Workload struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
}

// Goal is what a request had to keep: the time to its first token and between two. Attainment is the part of
// the requests that did.
type Goal struct {
	TTFTMs     int     `json:"ttftMs"`
	ITLMs      int     `json:"itlMs"`
	Attainment float64 `json:"attainment"`
}

// leastGain is what a profile has to be faster by. A benchmark finds the most requests to a tenth, so less is no gain.
const leastGain = 0.1

// The results of a test. Only Passed puts a profile into an app.
const (
	Pending = "pending"
	// Simulated: everything but the model on its GPU was tried, on a cluster that only claims to have
	// one. It says nothing of memory, speed or answers.
	Simulated = "simulated"
	Failed    = "failed"
	Passed    = "passed"
)

// Test is the result of a profile's test on one kind of GPU.
type Test struct {
	Status string `json:"status"`
	// Of is the digest of what was tested (Digest). Another one than the file's of now, and the test
	// is of something else: the model, its settings, the chart or the engine has changed since.
	Of   string `json:"of,omitempty"`
	Date string `json:"date,omitempty"`
	// Reason is why it failed.
	Reason string `json:"reason,omitempty"`
	// Chart and EngineVersion are charts/vllm's and vLLM's; GPU and Driver the node's.
	Chart         string `json:"chart,omitempty"`
	EngineVersion string `json:"engineVersion,omitempty"`
	GPU           string `json:"gpu,omitempty"`
	Driver        string `json:"driver,omitempty"`
	// StartSeconds is from the model on the volume to the first answer, and MemoryGB what the GPU held.
	StartSeconds int     `json:"startSeconds,omitempty"`
	MemoryGB     float64 `json:"memoryGB,omitempty"`
	// Checks are what was tried, each passed, failed, or not for this model.
	Checks map[string]string `json:"checks,omitempty"`
}

// ChecksOf are the checks a passed test of a model of the kind has.
func ChecksOf(kind string) []string {
	if kind == "embedding" {
		return []string{"embedding", "gateway", "max-length"}
	}
	return []string{"chat", "gateway", "max-length", "reasoning", "tools"}
}

// The answers a check may have.
const (
	CheckPassed        = "passed"
	CheckFailed        = "failed"
	CheckNotApplicable = "not-applicable"
)

// Load reads every model file under root, in the order of their names.
func Load(root string) ([]*Model, error) {
	files, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(Dir), "*.yaml"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	var out []*Model
	var bad []error
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		m, err := Parse(data)
		if err == nil && m.Name != strings.TrimSuffix(filepath.Base(file), ".yaml") {
			err = fmt.Errorf("name is %q: it is the file's", m.Name)
		}
		if err != nil {
			bad = append(bad, fmt.Errorf("%s: %w", file, err))
			continue
		}
		for _, other := range out {
			if other.Order == m.Order {
				bad = append(bad, fmt.Errorf("%s: order %d is that of %s too", file, m.Order, other.Name))
			}
		}
		out = append(out, m)
	}
	return out, errors.Join(bad...)
}

// Parse reads a model file, and refuses a key it does not know and a file that says something wrong.
func Parse(data []byte) (*Model, error) {
	m := &Model{}
	if err := yaml.UnmarshalStrict(data, m); err != nil {
		return nil, err
	}
	return m, m.check()
}

var (
	// A chart's name; charts/vllm adds to a release's, so it has room to spare.
	namePattern   = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]{0,38}[a-z0-9])?$`)
	idPattern     = regexp.MustCompile(`^[A-Za-z0-9][-A-Za-z0-9._]*/[A-Za-z0-9][-A-Za-z0-9._]*$`)
	commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// directoryPattern has no "..", as no part begins with a dot.
	directoryPattern = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*(/[A-Za-z0-9_-][A-Za-z0-9._-]*)*$`)
	intentPattern    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	// h100-80gb.gpu.nvidia.com: the GPU's name and its memory.
	wholeGPU    = regexp.MustCompile(`^([a-z0-9]+(?:-[a-z0-9]+)*-([0-9]+)gb)\.gpu\.nvidia\.com$`)
	datePattern = regexp.MustCompile(`^20[0-9]{2}-[01][0-9]-[0-3][0-9]$`)
)

// intents are the names people see for the profiles, in the order of the install form.
var intents = []struct{ key, title string }{
	{"standard", "Standard"},
	{"long-context", "Long documents and chats"},
	{"many-users", "Many users at once"},
}

func intentTitle(key string) string {
	for _, i := range intents {
		if i.key == key {
			return i.title
		}
	}
	return ""
}

// check says all that is wrong with the file.
func (m *Model) check() error {
	var bad []error
	no := func(format string, args ...interface{}) { bad = append(bad, fmt.Errorf(format, args...)) }
	if !namePattern.MatchString(m.Name) {
		no("name %q is not up to 40 small letters, digits, - and .", m.Name)
	}
	texts := map[string]string{"displayName": m.DisplayName, "description": m.Description, "icon": m.Icon, "level": m.Level,
		"license.name": m.License.Name, "license.url": m.License.URL, "requirements.kubernetes": m.Requirements.Kubernetes}
	if !m.onlyCPU() {
		texts["source.architecture"], texts["requirements.nvidiaDriver"] = m.Source.Architecture, m.Requirements.NvidiaDriver
	}
	for key, v := range texts {
		if strings.TrimSpace(v) == "" {
			no("%s is empty", key)
		}
	}
	if v, err := semver.StrictNewVersion(m.ChartVersion); err != nil {
		no("chartVersion %q: %v", m.ChartVersion, err)
	} else if (v.Major() == 0) != m.OfferUntested {
		no("chartVersion %s: it is below 1.0.0 with offerUntested, and from 1.0.0 on without", m.ChartVersion)
	}
	if m.Kind != "chat" && m.Kind != "embedding" {
		no("kind is chat or embedding, not %q", m.Kind)
	}
	if !slices.Contains(uses[m.Kind], m.Use) {
		no("use of a model of the kind %s is one of %s, not %q", m.Kind, strings.Join(uses[m.Kind], ", "), m.Use)
	}
	if m.Order < 1 {
		no("order is the model's place on the App Store's shelf, over 0")
	}
	for _, language := range descriptions.Languages {
		if strings.TrimSpace(m.Descriptions[language]) == "" {
			no("descriptions.%s is empty", language)
		}
	}
	if len(m.Descriptions) > len(descriptions.Languages) {
		no("descriptions are in %s", strings.Join(descriptions.Languages, ", "))
	}
	if l := m.Languages; l != nil && l.Count < 1 {
		no("languages.count is how many the maker names; without that there are no languages")
	}
	if r := m.Reasoning; r != nil && (r.Levels < 0 || r.Levels == 1 || *r == Reasoning{}) {
		no("reasoning has levels, two or more, or switch")
	}
	if m.onlyCPU() {
		if !reflect.DeepEqual(m.Source, Source{}) || len(m.Engines) > 0 || m.OfferUntested || m.Requirements.NvidiaDriver != "" {
			no("a model without profiles has no source, engines, offerUntested and nvidiaDriver: cpu says where its file is from")
		}
	} else {
		if !idPattern.MatchString(m.Source.ID) {
			no("source.id %q is not <owner>/<name>", m.Source.ID)
		}
		if !commitPattern.MatchString(m.Source.Revision) {
			no("source.revision %q is not a commit: a branch or a tag may change under a test", m.Source.Revision)
		}
		if m.Source.WeightsGB <= 0 {
			no("source.weightsGB is the weights' size")
		}
	}
	if m.Parameters < 0 {
		no("parameters is how many the maker says the model has")
	}
	bad = append(bad, m.checkCPU()...)
	for _, file := range m.Source.Exclude {
		if strings.TrimSpace(file) == "" {
			no("source.exclude has an empty name, which would leave out nothing")
		}
	}
	if t := m.Source.Tokenizer; t != "" && !directoryPattern.MatchString(t) {
		no("source.tokenizer %q is not a directory of the repository, such as tokenizer-compat", t)
	}
	if _, ok := m.Engines[Distributed]; ok && m.Source.Tokenizer != "" {
		no("engines.%s: the app dynamo-model takes no source.tokenizer", Distributed)
	}
	if m.ContextLength <= 0 {
		no("contextLength is the model's")
	}
	if !m.License.CommercialUse {
		no("license.commercialUse is false: customers of the catalog are companies, so the model is no app of it")
	}
	for name, e := range m.Engines {
		if _, err := semver.StrictNewVersion(e.MinVersion); err != nil {
			no("engines.%s.minVersion %q: %v", name, e.MinVersion, err)
		}
		if e.MaxModelLen != 0 {
			no("engines.%s.maxModelLen: it is a profile's", name)
		}
		if e.KVOffload != nil {
			no("engines.%s.kvOffload: it is a profile's, as its size goes with the GPU's", name)
		}
		bad = append(bad, e.check("engines."+name)...)
		if rest := e.Settings; name == Distributed {
			if rest.ExtraArgs = nil; m.Kind != "chat" || !reflect.DeepEqual(rest, Settings{}) {
				no("engines.%s has minVersion and extraArgs, for a model of the kind chat: the app dynamo-model takes no more", name)
			}
		}
	}
	if len(m.Profiles) == 0 && m.CPU == nil {
		no("it has no profiles")
	}
	seen := map[string]bool{}
	for i := range m.Profiles {
		p := &m.Profiles[i]
		where := "profiles." + p.Intent
		if seen[p.Intent] {
			no("%s is there twice", where)
		}
		seen[p.Intent] = true
		if intentTitle(p.Intent) == "" {
			no("%s: an intent is one of standard, long-context and many-users", where)
		}
		if p.Unavailable != "" {
			for _, c := range p.GPU.Classes {
				if c.Test.Status == Passed {
					no("%s is unavailable, and has a test that passed", where)
				}
				if len(c.Performance) > 0 {
					no("%s is unavailable, and has performance", where)
				}
			}
			continue
		}
		bad = append(bad, m.checkProfile(p, where)...)
	}
	sort.Slice(bad, func(i, j int) bool { return bad[i].Error() < bad[j].Error() })
	return errors.Join(bad...)
}

func (m *Model) checkProfile(p *Profile, where string) []error {
	var bad []error
	no := func(format string, args ...interface{}) {
		bad = append(bad, fmt.Errorf(where+": "+format, args...))
	}
	if p.Engine != Engine {
		no("the engine is %q, and the apps run %s alone: say in unavailable why it cannot be had", p.Engine, Engine)
	} else if _, ok := m.Engines[p.Engine]; !ok {
		no("engines has no %s", p.Engine)
	}
	bad = append(bad, p.Values.check(where+".values")...)
	if p.Values.ImageInput != nil {
		no("values.imageInput: it is of the model, under engines.%s", Engine)
	}
	switch {
	case p.Values.MaxModelLen <= 0:
		no("values.maxModelLen is missing: left to vLLM, it depends on the GPU's free memory")
	case p.Values.MaxModelLen > m.ContextLength:
		no("values.maxModelLen %d is over the model's %d", p.Values.MaxModelLen, m.ContextLength)
	}
	if len(p.GPU.PodGroups) != 1 || p.GPU.PodGroups[0].Pods != 1 || p.GPU.PodGroups[0].GPUsPerPod < 1 {
		no("gpu.podGroups is one group of one pod, which is what the chart %s makes", Engine)
		return bad
	}
	if p.GPU.MinMemoryGB <= 0 {
		no("gpu.minMemoryGB is missing")
	}
	if len(p.GPU.Classes) == 0 {
		no("gpu.classes is empty")
	}
	names := map[string]bool{}
	for i := range p.GPU.Classes {
		c := &p.GPU.Classes[i]
		name, memory, err := c.is()
		if err != nil {
			no("%v", err)
			continue
		}
		if names[name] {
			no("the class %s is there twice", name)
		}
		names[name] = true
		if memory < p.GPU.MinMemoryGB {
			no("%s has %d GB, and the profile needs %d", name, memory, p.GPU.MinMemoryGB)
		}
		if strings.HasPrefix(c.DeviceClass, "mig.") && p.GPU.PodGroups[0].GPUsPerPod > 1 {
			no("%s: vLLM cannot split a model over MIG devices", name)
		}
		if err := c.Test.check(m.Kind); err != nil {
			no("%s: %v", name, err)
		}
		if len(c.Performance) > 0 && (m.Kind != "chat" || c.Test.Status != Passed) {
			no("%s: performance is of a chat model whose test on this GPU has passed", name)
		}
		for j := range c.Performance {
			if err := c.Performance[j].check(m.gains(p) != "", p.Values.MaxModelLen); err != nil {
				no("%s.performance[%d]: %v", name, j, err)
			}
		}
	}
	return bad
}

// is returns the class's name and its memory in GB.
func (c *Class) is() (string, int, error) {
	if w := wholeGPU.FindStringSubmatch(c.DeviceClass); w != nil {
		if c.Name != "" || c.MemoryGB != 0 {
			return "", 0, fmt.Errorf("%s has its name and memory in itself: leave out name and memoryGB", c.DeviceClass)
		}
		memory, err := strconv.Atoi(w[2])
		return w[1], memory, err
	}
	if c.DeviceClass == "gpu.nvidia.com" {
		return "", 0, fmt.Errorf("the class gpu.nvidia.com is any GPU: name the kind that is tested, such as h100-80gb.gpu.nvidia.com")
	}
	if c.DeviceClass == "" || !intentPattern.MatchString(c.Name) || c.MemoryGB <= 0 || len(c.Selectors) == 0 {
		return "", 0, fmt.Errorf("the class %q needs a name, memoryGB and selectors, as it does not say which GPU it is", c.DeviceClass)
	}
	return c.Name, c.MemoryGB, nil
}

func (s *Settings) check(where string) []error {
	var bad []error
	if s.MaxNumSeqs < 0 || s.MaxNumBatchedTokens < 0 || s.GPUMemoryUtilization < 0 || s.GPUMemoryUtilization > 1 {
		bad = append(bad, fmt.Errorf("%s: maxNumSeqs and maxNumBatchedTokens are numbers from 1, and gpuMemoryUtilization is a part of 1", where))
	}
	if s.KVOffload != nil && s.KVOffload.SizeGiB <= 0 {
		bad = append(bad, fmt.Errorf("%s.kvOffload.sizeGiB is the memory of the node in GiB", where))
	}
	for _, a := range s.ExtraArgs {
		// The chart gives these itself, from other values.
		for _, own := range []string{"--max-model-len", "--max-num-seqs", "--max-num-batched-tokens", "--gpu-memory-utilization", "--speculative-config",
			"--kv-offloading-size", "--kv-offloading-backend", "--kv-transfer-config", "--load-format", "--model-loader-extra-config", "--shutdown-timeout",
			"--tensor-parallel-size", "--served-model-name", "--host", "--port", "--api-key", "--enable-lora", "--lora-modules"} {
			if a == own || strings.HasPrefix(a, own+"=") {
				bad = append(bad, fmt.Errorf("%s.extraArgs: %s comes from the chart", where, own))
			}
		}
		if a == "--trust-remote-code" || strings.HasPrefix(a, "--trust-remote-code=") {
			bad = append(bad, fmt.Errorf("%s.extraArgs: --trust-remote-code runs the model's own code, which the catalog does not vouch for", where))
		}
		if !strings.HasPrefix(a, "-") {
			bad = append(bad, fmt.Errorf("%s.extraArgs: %q is no argument: write --name=value", where, a))
		}
	}
	return bad
}

// gains is what the profile has to be faster, and what may as well make it slower: it is offered with a
// measurement of the gain alone. "" for a profile that has nothing of the kind.
func (m *Model) gains(p *Profile) string {
	switch {
	case p.Values.KVOffload != nil:
		return "the KV cache in the node's memory"
	case len(p.Values.SpeculativeConfig) > 0 || len(m.Engines[p.Engine].SpeculativeConfig) > 0:
		return "speculative decoding"
	}
	return ""
}

func (r *Performance) check(gains bool, longest int) error {
	switch {
	case r.Of == "" || !datePattern.MatchString(r.Date) || r.EngineVersion == "" || r.Replicas < 1:
		return fmt.Errorf("it needs of, which is that of the test, date, engineVersion and replicas")
	case r.Workload.InputTokens < 1 || r.Workload.OutputTokens < 1:
		return fmt.Errorf("workload needs inputTokens and outputTokens")
	case r.Workload.InputTokens+r.Workload.OutputTokens > longest:
		return fmt.Errorf("workload has %d tokens, and the profile takes %d", r.Workload.InputTokens+r.Workload.OutputTokens, longest)
	case r.Goal.TTFTMs < 1 || r.Goal.ITLMs < 1 || r.Goal.Attainment <= 0 || r.Goal.Attainment > 1:
		return fmt.Errorf("goal needs ttftMs, itlMs and attainment, a part of 1")
	case r.MaxRequestsPerSecond <= 0 || r.WithoutRequestsPerSecond < 0:
		return fmt.Errorf("maxRequestsPerSecond is what was measured, over 0")
	case !r.atMost():
		return fmt.Errorf("maxParallel is the most requests at once that kept the goal, and steps have it among the others, the fewest first")
	case gains && r.WithoutRequestsPerSecond == 0:
		return fmt.Errorf("withoutRequestsPerSecond is missing: the profile is for speed, so measure it without that too")
	case !gains && r.WithoutRequestsPerSecond != 0:
		return fmt.Errorf("withoutRequestsPerSecond: the profile has nothing to leave out")
	}
	return nil
}

// measured are the class's results that are of what its test was of.
func (c *Class) measured() []Performance {
	var out []Performance
	for _, r := range c.Performance {
		if r.Of == c.Test.Of && r.EngineVersion == c.Test.EngineVersion {
			out = append(out, r)
		}
	}
	return out
}

// atMost says whether the steps go up, and have the one that maxParallel tells of.
func (r *Performance) atMost() bool {
	last, found := 0, false
	for _, step := range r.Steps {
		if step.Parallel <= last || step.TTFTMs <= 0 {
			return false
		}
		last, found = step.Parallel, found || step.Parallel == r.MaxParallel
	}
	return found
}

func (c *Class) gained() bool {
	for _, r := range c.measured() {
		if r.MaxRequestsPerSecond >= r.WithoutRequestsPerSecond*(1+leastGain) {
			return true
		}
	}
	return false
}

func (t *Test) check(kind string) error {
	switch t.Status {
	case Pending:
		if !reflect.DeepEqual(*t, Test{Status: Pending}) {
			return fmt.Errorf("the test is pending, and has a result")
		}
		return nil
	case Simulated, Failed, Passed:
	default:
		return fmt.Errorf("the test's status is one of pending, simulated, failed and passed, not %q", t.Status)
	}
	if t.Of == "" || !datePattern.MatchString(t.Date) || t.Chart == "" || t.EngineVersion == "" {
		return fmt.Errorf("the test that %s needs of, date, chart and engineVersion: hack/models writes them", t.Status)
	}
	if t.Status == Failed && t.Reason == "" {
		return fmt.Errorf("the test failed, and does not say why")
	}
	if t.Status != Passed {
		return nil
	}
	if t.GPU == "" || t.Driver == "" || t.StartSeconds <= 0 || t.MemoryGB <= 0 {
		return fmt.Errorf("a test that passed names the gpu and its driver, and has startSeconds and memoryGB as measured on it")
	}
	for _, name := range ChecksOf(kind) {
		switch t.Checks[name] {
		case CheckPassed:
		case CheckNotApplicable:
			if name != "reasoning" && name != "tools" {
				return fmt.Errorf("the check %s is for every model", name)
			}
		default:
			return fmt.Errorf("the test passed without the check %s", name)
		}
	}
	return nil
}

// Args are the arguments of vllm serve the model file decides, as charts/vllm puts them.
func (m *Model) Args(p *Profile) []string {
	e := m.Engines[p.Engine].Settings
	out := []string{"--max-model-len=" + strconv.Itoa(p.Values.MaxModelLen)}
	if n := cmp.Or(p.Values.MaxNumSeqs, e.MaxNumSeqs); n > 0 {
		out = append(out, "--max-num-seqs="+strconv.Itoa(n))
	}
	if n := cmp.Or(p.Values.MaxNumBatchedTokens, e.MaxNumBatchedTokens); n > 0 {
		out = append(out, "--max-num-batched-tokens="+strconv.Itoa(n))
	}
	if n := cmp.Or(p.Values.GPUMemoryUtilization, e.GPUMemoryUtilization); n > 0 {
		out = append(out, "--gpu-memory-utilization="+strconv.FormatFloat(n, 'f', -1, 64))
	}
	speculative := p.Values.SpeculativeConfig
	if len(speculative) == 0 {
		speculative = e.SpeculativeConfig
	}
	if len(speculative) > 0 {
		data, err := json.Marshal(speculative)
		if err != nil {
			panic(err)
		}
		out = append(out, "--speculative-config="+string(data))
	}
	out = append(out, e.ExtraArgs...)
	return append(out, p.Values.ExtraArgs...)
}

// Digest is of all that decides how the profile runs on the class: a test of one says nothing of another.
func (m *Model) Digest(p *Profile, c *Class, on On) string {
	data, err := json.Marshal([]interface{}{
		m.Kind, m.Source.ID, m.Source.Revision, m.Source.Tokenizer, m.Engines[p.Engine].Settings, p.Engine, p.Values, p.GPU.PodGroups,
		c.DeviceClass, c.Selectors, on.Chart, on.EngineVersion,
	})
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])[:16]
}

// On is what the apps are made on: the version of charts/vllm, that of the vLLM in it, and its image.
type On struct {
	Chart, EngineVersion string
	Image                Image
	// Exclude are the files that charts/vllm never downloads.
	Exclude []string
	// APIs are what the models answer to behind the gateway, nil when they were not asked.
	APIs *APIChecks
	// CPU is the same of charts/llama-cpp.
	CPU OnCPU
}

// OnCPU is the version of charts/llama-cpp, that of the llama.cpp in it, and its image.
type OnCPU struct {
	Chart, EngineVersion string
	Image                Image
	APIs                 *APIChecks
}

// Image is an image as the catalog's charts give one.
type Image struct {
	Registry   string `json:"registry"`
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
}

// Usable says why the profile cannot be in an app for the class, "" when it can.
func (m *Model) Usable(p *Profile, c *Class, on On) string {
	switch {
	case p.Unavailable != "":
		return p.Unavailable
	case c.Test.Status == Failed:
		return "the test failed: " + c.Test.Reason
	case c.Test.Status != Passed:
		return "the test is " + c.Test.Status
	case c.Test.Of != m.Digest(p, c, on):
		return fmt.Sprintf("the test of %s was of other settings, or of another vLLM or chart (vLLM %s, chart %s): test it again",
			c.Test.Date, c.Test.EngineVersion, c.Test.Chart)
	case m.gains(p) != "" && !c.gained():
		return "no measurement on this GPU shows that it is faster with " + m.gains(p)
	}
	return ""
}

// waits says whether the profile has no test that counts for the class, and none that failed. One whose gain
// has to be measured is not offered before that, so it does not count here.
func (m *Model) waits(p *Profile, c *Class, on On) bool {
	return p.Unavailable == "" && m.gains(p) == "" && c.Test.Status != Failed && m.Usable(p, c, on) != ""
}

// marshal writes YAML with two spaces and no line folded.
func marshal(v interface{}) string {
	data, err := yaml.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(bytes.TrimSpace(data)) + "\n"
}
