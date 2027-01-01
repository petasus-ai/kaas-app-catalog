package models

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-app-catalog/internal/descriptions"
)

// CPUEngine is the engine that runs a model on processors alone, the chart charts/llama-cpp. Where a model runs decides its
// engine: an app of a model for both has both charts, of which one is enabled.
const CPUEngine = "llama-cpp"

// CPU is how a model runs without a GPU. It is the same model for the user, and another file: smaller numbers, in the one
// format that CPUEngine reads.
type CPU struct {
	// Featured puts the model over the App Store's shelf where there is no GPU, and Description with Descriptions says there
	// what it is for, where that is another thing than on a GPU. Empty: the model's own.
	Featured     bool              `json:"featured,omitempty"`
	Description  string            `json:"description,omitempty"`
	Descriptions map[string]string `json:"descriptions,omitempty"`

	Source CPUSource `json:"source"`
	// Values are those of charts/llama-cpp that every size has.
	Values CPUValues `json:"values"`
	// Sizes are how many cores and how much memory a pod gets, the smallest first. The one with the intent standard is
	// what the app has by itself.
	Sizes []CPUSize `json:"sizes"`
}

// CPUSource is where the file comes from.
type CPUSource struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
	File     string `json:"file"`
	SHA256   string `json:"sha256"`
	// SizeGB is the file's, in 10^9 bytes, and Quantization what its weights were made, such as Q8_0.
	SizeGB       float64 `json:"sizeGB"`
	Quantization string  `json:"quantization"`
}

// CPUValues are settings of charts/llama-cpp, by its names.
type CPUValues struct {
	ContextLength int      `json:"contextLength"`
	Parallel      int      `json:"parallel"`
	BatchSize     int      `json:"batchSize"`
	Pooling       string   `json:"pooling,omitempty"`
	ExtraArgs     []string `json:"extraArgs,omitempty"`
}

// CPUSize is a size of the pod. None is offered without a measurement: how fast a processor is decides whether the model is
// of any use on it.
type CPUSize struct {
	Intent   string    `json:"intent"`
	CPU      int       `json:"cpu"`
	Memory   string    `json:"memory"`
	Measured *Measured `json:"measured"`
}

// Measured is what was measured of a size, with all that it depends on.
type Measured struct {
	// Of is the digest of what was measured (CPUDigest): the file, its settings and the size.
	Of        string `json:"of"`
	Date      string `json:"date"`
	Processor string `json:"processor"`
	// Architecture is the processor's as an image names it, and Instructions what the engine used of it.
	Architecture  string `json:"architecture"`
	Instructions  string `json:"instructions"`
	EngineVersion string `json:"engineVersion"`
	// StartSeconds is from the file on the volume to the first answer, and MemoryGiB the most that the engine had for
	// itself, without the file, which the node's memory holds as long as it has room.
	StartSeconds float64 `json:"startSeconds"`
	MemoryGiB    float64 `json:"memoryGiB"`
	Speeds       []Speed `json:"speeds"`
}

// Speed is one load with what came of it. A chat model has the time to the first token and the tokens of a second, one that
// makes vectors the time of a request and the texts of a second.
type Speed struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens,omitempty"`
	// Parallel is how many requests there were at once, and Texts how many texts each had.
	Parallel int `json:"parallel"`
	Texts    int `json:"texts,omitempty"`
	// TTFTMs and TokensPerSecond are of each request, TotalTokensPerSecond of all from the first request to the last answer.
	TTFTMs               int     `json:"ttftMs,omitempty"`
	TokensPerSecond      float64 `json:"tokensPerSecond,omitempty"`
	TotalTokensPerSecond float64 `json:"totalTokensPerSecond,omitempty"`
	RequestMs            int     `json:"requestMs,omitempty"`
	TextsPerSecond       float64 `json:"textsPerSecond,omitempty"`
}

// cpuIntents are the sizes, by kind, in the order of the install form.
var cpuIntents = map[string][]struct{ key, title string }{
	"chat":      {{"standard", "Standard"}, {"fast", "Fast answers"}},
	"embedding": {{"small", "Small"}, {"standard", "Standard"}, {"fast", "Fast"}},
}

var (
	sumPattern    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	memoryPattern = regexp.MustCompile(`^[1-9][0-9]*Gi$`)
	ggufPattern   = regexp.MustCompile(`^[A-Za-z0-9][-A-Za-z0-9._]*\.gguf$`)
)

// cpuTitle is the size's, as the install form of Helm shows it.
func (m *Model) cpuTitle(s *CPUSize) string {
	title := ""
	for _, i := range cpuIntents[m.Kind] {
		if i.key == s.Intent {
			title = i.title
		}
	}
	return fmt.Sprintf("%s: %d CPU cores, %s", title, s.CPU, s.Memory)
}

// standard is the size that an app has by itself.
func (c *CPU) standard() *CPUSize {
	for i := range c.Sizes {
		if c.Sizes[i].Intent == "standard" {
			return &c.Sizes[i]
		}
	}
	return &c.Sizes[0]
}

// Name is the size's in the app's values, as the profiles of a GPU have one.
func (s *CPUSize) Name() string { return fmt.Sprintf("cpu-%d", s.CPU) }

// CPUDigest is of all that decides how a size runs, but for the engine's version, which a measurement names: one of an
// earlier version is still true of that one, and is shown with it.
func (m *Model) CPUDigest(s *CPUSize) string {
	src := m.CPU.Source
	data, err := json.Marshal([]interface{}{m.Kind, src.ID, src.Revision, src.File, src.SHA256, m.CPU.Values, s.CPU, s.Memory})
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])[:16]
}

// checkCPU says all that is wrong with the part cpu of the file.
func (m *Model) checkCPU() []error {
	if m.CPU == nil {
		return nil
	}
	var bad []error
	no := func(format string, args ...interface{}) { bad = append(bad, fmt.Errorf("cpu."+format, args...)) }
	src, v := m.CPU.Source, m.CPU.Values
	if !idPattern.MatchString(src.ID) {
		no("source.id %q is not <owner>/<name>", src.ID)
	}
	if !commitPattern.MatchString(src.Revision) {
		no("source.revision %q is not a commit", src.Revision)
	}
	if !ggufPattern.MatchString(src.File) {
		no("source.file %q is not one GGUF file", src.File)
	}
	if !sumPattern.MatchString(src.SHA256) {
		no("source.sha256 is the file's, without which another one could come")
	}
	if (m.CPU.Description == "") != (len(m.CPU.Descriptions) == 0) || len(m.CPU.Descriptions) > len(descriptions.Languages) {
		no("description is in English, and descriptions in %s", strings.Join(descriptions.Languages, ", "))
	}
	for _, language := range descriptions.Languages {
		if m.CPU.Description != "" && strings.TrimSpace(m.CPU.Descriptions[language]) == "" {
			no("descriptions.%s is empty", language)
		}
	}
	if src.SizeGB <= 0 || src.Quantization == "" {
		no("source needs sizeGB and quantization")
	}
	if v.ContextLength < 1 || v.ContextLength > m.ContextLength {
		no("values.contextLength is from 1 to the model's %d", m.ContextLength)
	}
	if v.Parallel < 1 || v.BatchSize < 1 {
		no("values needs parallel and batchSize")
	}
	if v.Pooling != "" && m.Kind != "embedding" {
		no("values.pooling is of a model that makes vectors")
	}
	intents, cores := map[string]bool{}, map[int]bool{}
	for i := range m.CPU.Sizes {
		s := &m.CPU.Sizes[i]
		where := "sizes." + s.Intent
		known := false
		for _, intent := range cpuIntents[m.Kind] {
			known = known || intent.key == s.Intent
		}
		if !known || intents[s.Intent] {
			no("%s: an intent of a %s model is there once, and is one of those in cpuIntents", where, m.Kind)
		}
		if s.CPU < 1 || cores[s.CPU] || !memoryPattern.MatchString(s.Memory) {
			no("%s: cpu is a number of cores that no other size has, and memory one of Gi", where)
		}
		intents[s.Intent], cores[s.CPU] = true, true
		if err := m.checkMeasured(s); err != nil {
			no("%s.measured: %v", where, err)
		}
	}
	if !intents["standard"] {
		no("sizes has none for standard, which the app has by itself")
	}
	return bad
}

func (m *Model) checkMeasured(s *CPUSize) error {
	r := s.Measured
	switch {
	case r == nil:
		return fmt.Errorf("it is missing: a size that nobody measured is not offered")
	case r.Of != m.CPUDigest(s):
		return fmt.Errorf("it is of %q, and this size is %s now: measure it again with hack/models/measure-cpu.py", r.Of, m.CPUDigest(s))
	case !datePattern.MatchString(r.Date) || r.Processor == "" || r.Architecture == "" || r.Instructions == "" || r.EngineVersion == "":
		return fmt.Errorf("it needs date, processor, architecture, instructions and engineVersion")
	case r.StartSeconds <= 0 || r.MemoryGiB <= 0 || len(r.Speeds) == 0:
		return fmt.Errorf("it needs startSeconds, memoryGiB and speeds")
	}
	for i, v := range r.Speeds {
		chat := v.OutputTokens > 0 && v.TTFTMs > 0 && v.TokensPerSecond > 0 && v.TotalTokensPerSecond > 0 && v.RequestMs == 0 && v.TextsPerSecond == 0
		vectors := v.OutputTokens == 0 && v.TTFTMs == 0 && v.TokensPerSecond == 0 && v.TotalTokensPerSecond == 0 && v.RequestMs > 0 && v.TextsPerSecond > 0
		if v.InputTokens < 1 || v.Parallel < 1 || (m.Kind == "chat" && !chat) || (m.Kind == "embedding" && !vectors) {
			return fmt.Errorf("speeds[%d] has not what is measured of a %s model", i, m.Kind)
		}
	}
	return nil
}

// cpuVolumeSize is the volume of the model's file: twice the file, as an update downloads the next one beside it, in fives
// of Gi.
func (m *Model) cpuVolumeSize() string {
	gi := m.CPU.Source.SizeGB * 1e9 / (1 << 30)
	return fmt.Sprintf("%dGi", int(math.Ceil((2*gi+1)/5))*5)
}

// onlyCPU says whether no GPU runs the model.
func (m *Model) onlyCPU() bool { return m.CPU != nil && len(m.Profiles) == 0 }

// source is the model's, or for one that only processors run its file's: every app has one.
func (m *Model) source() Source {
	if !m.onlyCPU() {
		return m.Source
	}
	return Source{ID: m.CPU.Source.ID, Revision: m.CPU.Source.Revision, WeightsGB: m.CPU.Source.SizeGB}
}

// cpuValues are the values of charts/llama-cpp in the app, which has charts/vllm too with both.
func (m *Model) cpuValues(on On, both bool) string {
	profiles := object{}
	var list strings.Builder
	for i := range m.CPU.Sizes {
		s := &m.CPU.Sizes[i]
		profiles[s.Name()] = object{"cpu": s.CPU, "memory": s.Memory}
		fmt.Fprintf(&list, "  #   %s: %s\n", s.Name(), m.cpuTitle(s))
	}
	var defaults object
	data, err := json.Marshal(m.CPU.Values)
	if err == nil {
		err = json.Unmarshal(data, &defaults)
	}
	if err != nil {
		panic(err)
	}
	enabled := ""
	if both {
		enabled = "  # On instead of vllm.enabled, the model runs on processors alone. An app has one of the two.\n  enabled: false\n"
	}
	src := m.CPU.Source
	return fmt.Sprintf(`# %[1]s, with llama.cpp on processors alone. The values are those of the app llama-cpp, under llama-cpp.
llama-cpp:
%[2]s  # The processor cores and the memory of each pod, each size measured:
%[3]s  profile: %[4]s
  # Your own changes to the profile, such as contextLength: 4096. What you change is not what was measured.
  overrides: {}

  # The model's file, at a fixed commit and with its sum.
  model:
    id: %[5]s
    file: %[6]s
    revision: %[7]s
    sha256: %[8]s
    servedName: %[16]s
    kind: %[9]s
  # The file's volume, which stays when the app is deleted. The file has %[10]s GB.
  persistence:
    size: %[11]s
    # Empty: the cluster's default storage class.
    storageClass: ""

  # As for vLLM: the cluster's model gateway offers the model, and is the only way to it.
  gateway:
    register: true
  networkPolicy:
    sameProject: false
  # The key of the project's models. The first model app of the project makes the Secret.
  apiKeySecret:
    name: %[12]s

  # The image of the app llama-cpp, again: a site that mirrors the catalog's images has its mirror put before
  # the registry here.
  image:
    registry: %[13]s
    repository: %[14]s
    tag: %[15]s

  # What the sizes have in common, and the sizes. Change neither: use overrides.
`, m.DisplayName, enabled, list.String(), m.CPU.standard().Name(), src.ID, src.File, src.Revision, src.SHA256, m.Kind,
		gb(src.SizeGB), m.cpuVolumeSize(), KeySecret, on.CPU.Image.Registry, on.CPU.Image.Repository, on.CPU.Image.Tag, m.source().ID) +
		indent(marshal(object{"modelDefaults": defaults, "profiles": profiles}), "  ")
}

// cpuSchema is the part of values.schema.json for the processors. Only an app without a GPU shows it in the short form.
func (m *Model) cpuSchema(both bool) object {
	var names []string
	var options []object
	for i := range m.CPU.Sizes {
		s := &m.CPU.Sizes[i]
		names = append(names, s.Name())
		options = append(options, object{"label": m.cpuTitle(s), "value": s.Name()})
	}
	profile := object{"type": "string", "title": "Size", "description": "The processor cores and the memory of each pod.",
		"enum": names, "options": options, "defaultValue": m.CPU.standard().Name()}
	size := object{"type": "string", "title": "Volume Size",
		"description": fmt.Sprintf("The model's file takes %s GB. The volume stays when the app is deleted.", gb(m.CPU.Source.SizeGB))}
	class := object{"type": "string", "title": "Storage Class", "description": "Leave it empty for the cluster's default."}
	if !both {
		profile["render"] = "select"
		for _, o := range []object{profile, size, class} {
			o["form"] = true
		}
	}
	return object{"type": "object", "properties": object{"profile": profile,
		"persistence": object{"type": "object", "properties": object{"size": size, "storageClass": class}}}}
}

// cpuReadme is the part of the app's page on processors.
func (m *Model) cpuReadme() string {
	var b strings.Builder
	src, v := m.CPU.Source, m.CPU.Values
	fmt.Fprintf(&b, "\n## On processors\n\nllama.cpp runs the model without a GPU, from the file [%s](https://huggingface.co/%s/blob/%s/%s) (%s, %s GB). "+
		"Up to %d requests are worked on at once, with %s tokens for all of them together. Each size was measured:\n\n",
		src.File, src.ID, src.Revision, src.File, src.Quantization, gb(src.SizeGB), v.Parallel, thousands(v.ContextLength))
	if m.Kind == "chat" {
		b.WriteString("| Size | CPU, memory | Load | First token | Each request | All together |\n|---|---|---|---|---|---|\n")
	} else {
		b.WriteString("| Size | CPU, memory | Load | Time of a request | All together |\n|---|---|---|---|---|\n")
	}
	for i := range m.CPU.Sizes {
		s := &m.CPU.Sizes[i]
		for _, r := range s.Measured.Speeds {
			load := fmt.Sprintf("%d at once, %d tokens in", r.Parallel, r.InputTokens)
			if r.Texts > 1 {
				load = fmt.Sprintf("%d texts of %d tokens in one request", r.Texts, r.InputTokens)
			}
			fmt.Fprintf(&b, "| `%s` | %d cores, %s | %s | ", s.Name(), s.CPU, s.Memory, load)
			if m.Kind == "chat" {
				fmt.Fprintf(&b, "%.1f s | %.0f tokens/s | %.0f tokens/s |\n", float64(r.TTFTMs)/1000, r.TokensPerSecond, r.TotalTokensPerSecond)
			} else {
				fmt.Fprintf(&b, "%.2f s | %.1f texts/s |\n", float64(r.RequestMs)/1000, r.TextsPerSecond)
			}
		}
	}
	r := m.CPU.Sizes[0].Measured
	fmt.Fprintf(&b, "\nMeasured on %s (%s) with llama.cpp %s on %s. Another processor is faster or slower.\n", r.Processor, r.Instructions, r.EngineVersion, r.Date)
	return b.String()
}

// cpuCard is the part cpu of model.yaml, for the console and the platform.
func (m *Model) cpuCard(on On) object {
	var sizes []object
	for i := range m.CPU.Sizes {
		s := &m.CPU.Sizes[i]
		sizes = append(sizes, object{"name": s.Name(), "intent": s.Intent, "cpu": s.CPU, "memory": s.Memory, "measured": s.Measured})
	}
	card := object{
		"engine": object{"name": CPUEngine, "version": on.CPU.EngineVersion, "chart": on.CPU.Chart},
		"source": m.CPU.Source, "values": m.CPU.Values, "volumeSize": m.cpuVolumeSize(), "sizes": sizes,
	}
	if m.CPU.Featured {
		card["featured"] = true
	}
	if m.CPU.Description != "" {
		card["description"], card["descriptions"] = m.CPU.Description, m.CPU.Descriptions
	}
	if c := on.CPU.APIs.find(m.cpuRequest().EngineRequest); c != nil {
		card["apis"] = object{"date": on.CPU.APIs.Date, "gateway": on.CPU.APIs.Gateway, "engineVersion": on.CPU.APIs.Version, "paths": c.APIs}
	}
	return card
}

// cpuRequest is what the model is asked with on processors: the file, and the arguments that decide which APIs it answers.
func (m *Model) cpuRequest() *APIRequest {
	if m.CPU == nil {
		return nil
	}
	v := m.CPU.Values
	args := []string{}
	if m.Kind == "embedding" {
		args = append(args, "--embedding")
		if v.Pooling != "" {
			args = append(args, "--pooling="+v.Pooling)
		}
	} else {
		args = append(args, "--reasoning=off")
	}
	return &APIRequest{Name: m.Name, Kind: m.Kind, File: m.CPU.Source.File,
		EngineRequest: EngineRequest{ID: m.CPU.Source.ID, Revision: m.CPU.Source.Revision, Args: slices.Concat(args, v.ExtraArgs)}}
}

// CPURequests are the models to ask on processors.
func CPURequests(all []*Model) []APIRequest {
	var out []APIRequest
	for _, m := range all {
		if r := m.cpuRequest(); r != nil {
			out = append(out, *r)
		}
	}
	return out
}

// Sizes are what hack/models/measure-cpu.py needs to measure a model's sizes.
type Sizes struct {
	Name          string       `json:"name"`
	Kind          string       `json:"kind"`
	ID            string       `json:"id"`
	Revision      string       `json:"revision"`
	File          string       `json:"file"`
	SHA256        string       `json:"sha256"`
	Image         string       `json:"image"`
	EngineVersion string       `json:"engineVersion"`
	Args          []string     `json:"args"`
	Sizes         []SizeToTest `json:"sizes"`
}

// SizeToTest is one of them, with the digest that its measurement is of.
type SizeToTest struct {
	Intent string `json:"intent"`
	CPU    int    `json:"cpu"`
	Memory string `json:"memory"`
	Of     string `json:"of"`
}

// SizesOf reads them from a model file, which need not have the measurements yet.
func SizesOf(text []byte, on On) (*Sizes, error) {
	m := &Model{}
	if err := yaml.UnmarshalStrict(text, m); err != nil {
		return nil, err
	}
	if m.CPU == nil {
		return nil, fmt.Errorf("%s has no cpu: it runs on a GPU alone", m.Name)
	}
	src, v, image := m.CPU.Source, m.CPU.Values, on.CPU.Image
	out := &Sizes{Name: m.Name, Kind: m.Kind, ID: src.ID, Revision: src.Revision, File: src.File, SHA256: src.SHA256,
		Image: image.Registry + "/" + image.Repository + ":" + image.Tag, EngineVersion: on.CPU.EngineVersion}
	// As the template of charts/llama-cpp has them.
	batch := strconv.Itoa(v.BatchSize)
	out.Args = []string{"--ctx-size", strconv.Itoa(v.ContextLength), "--parallel", strconv.Itoa(v.Parallel), "--kv-unified", "--batch-size", batch}
	if m.Kind == "embedding" {
		out.Args = append(out.Args, "--embedding", "--ubatch-size", batch)
		if v.Pooling != "" {
			out.Args = append(out.Args, "--pooling", v.Pooling)
		}
	} else {
		out.Args = append(out.Args, "--cache-ram", "256", "--reasoning", "off")
	}
	out.Args = append(out.Args, v.ExtraArgs...)
	for i := range m.CPU.Sizes {
		s := &m.CPU.Sizes[i]
		out.Sizes = append(out.Sizes, SizeToTest{Intent: s.Intent, CPU: s.CPU, Memory: s.Memory, Of: m.CPUDigest(s)})
	}
	return out, nil
}

// oneEngine is a template of an app with both engines, which makes nothing and stops an install with both or none.
const oneEngine = `{{- /* Where the model runs decides its engine: a GPU has vLLM, and processors alone have llama.cpp. */ -}}
{{- if eq (toString .Values.vllm.enabled) (toString (index .Values "llama-cpp" "enabled")) }}
{{- fail "one of vllm.enabled and llama-cpp.enabled is true: the model runs on a GPU, or on processors alone" }}
{{- end }}
`
