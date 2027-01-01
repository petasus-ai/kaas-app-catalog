package models

import (
	"encoding/json"
	"fmt"
	"math"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/petasus-ai/kaas-app-catalog/internal/constants"
	"github.com/petasus-ai/kaas-app-catalog/internal/descriptions"
	"github.com/petasus-ai/kaas-app-catalog/internal/requires"
)

// KeySecret is the Secret with the key of a project's models: its model apps share one, which the
// first of them makes.
const KeySecret = "petasus-model-key"

// Option is a profile on one kind of GPU, as the app offers it.
type Option struct {
	Profile *Profile
	Class   *Class
	// Name is <intent>-<GPU>, the profile's in the app's values.
	Name string
	// Title is what the install form shows.
	Title string
	// Why is the reason the option is not in the app, "" for one that is.
	Why string
	// Untested is an option that is in the app before its test (OfferUntested).
	Untested bool
}

// Options are the profiles of the model on each of their GPUs, in the file's order. An unavailable
// profile without a GPU is one option, named by its intent.
func (m *Model) Options(on On) []Option {
	var out []Option
	for i := range m.Profiles {
		p := &m.Profiles[i]
		if len(p.GPU.Classes) == 0 {
			out = append(out, Option{Profile: p, Name: p.Intent, Title: intentTitle(p.Intent), Why: p.Unavailable})
			continue
		}
		for j := range p.GPU.Classes {
			c := &p.GPU.Classes[j]
			name, _, err := c.is()
			if err != nil {
				// Parse has refused such a file.
				panic(err)
			}
			n := 1
			if len(p.GPU.PodGroups) > 0 {
				n = p.GPU.PodGroups[0].GPUsPerPod
			}
			o := Option{Profile: p, Class: c, Name: p.Intent + "-" + name,
				Title: fmt.Sprintf("%s: %d × %s, up to %s tokens", intentTitle(p.Intent), n, gpuTitle(name), thousands(p.Values.MaxModelLen)),
				Why:   m.Usable(p, c, on)}
			if m.OfferUntested && m.waits(p, c, on) {
				o.Offer()
			}
			out = append(out, o)
		}
	}
	return out
}

// Offer puts an option without a test that counts into the app, and says so in its title.
func (o *Option) Offer() {
	o.Why, o.Untested = "", true
	o.Title += " (not tested yet)"
}

// untested says whether one of the options is in the app without a test.
func untested(options []Option) bool {
	for _, o := range options {
		if o.Untested {
			return true
		}
	}
	return false
}

// gpuTitle writes h100-80gb as H100 80GB, and mig-1g-10gb as MIG 1g.10gb.
func gpuTitle(name string) string {
	if mig, ok := strings.CutPrefix(name, "mig-"); ok {
		return "MIG " + strings.ReplaceAll(mig, "-", ".")
	}
	return strings.ToUpper(strings.ReplaceAll(name, "-", " "))
}

func thousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// gb writes a size as the App Store's page of the model does: one decimal, a half rounded up. %.1f alone
// rounds a half to the even digit, so 65.25 would be 65.2 here and 65.3 there.
func gb(size float64) string {
	return fmt.Sprintf("%.1f", math.Round(size*10)/10)
}

// volumeSize is the model's volume: the weights and a tenth more, in tens of Gi.
func (m *Model) volumeSize() string {
	gi := m.Source.WeightsGB * 1e9 / (1 << 30) * 1.1
	return fmt.Sprintf("%dGi", int(math.Ceil((gi+1)/10))*10)
}

// Files are the chart's own, without the copy of charts/vllm: Chart.yaml, values.yaml,
// values.schema.json, README.md, model.yaml and templates/NOTES.txt. icon is the logo as a data URI.
// options are those of the app; without one there is no chart to make.
func (m *Model) Files(on On, options []Option, icon string) (map[string]string, error) {
	var use []Option
	for _, o := range options {
		if o.Why == "" {
			use = append(use, o)
		}
	}
	if len(use) == 0 && m.CPU == nil {
		return nil, fmt.Errorf("%s has no profile that has passed its test", m.Name)
	}
	schema, err := m.schema(use)
	if err != nil {
		return nil, err
	}
	values := ""
	if len(use) > 0 {
		values = m.valuesYAML(on, use)
	}
	if m.CPU != nil {
		values = strings.TrimPrefix(values+"\n"+m.cpuValues(on, len(use) > 0), "\n")
	}
	files := map[string]string{
		"Chart.yaml":          m.chartYAML(on, use, icon),
		"values.yaml":         fmt.Sprintf(generated, m.Name) + values,
		"values.schema.json":  schema,
		"README.md":           m.readme(options),
		"model.yaml":          m.card(on, options),
		"templates/NOTES.txt": notes,
	}
	if m.CPU != nil && len(use) > 0 {
		files["templates/engine.yaml"] = oneEngine
	}
	return files, nil
}

const generated = "# Made by make models from catalog/models/%s.yaml; do not edit it.\n"

const notes = `The model is downloaded and loaded first, which takes some minutes, or an hour for a large one.
The ConfigMap {{ .Release.Name }}-connection holds its name and address. The cluster's model gateway
offers it once it answers, if an administrator has approved the project.
`

func (m *Model) chartYAML(on On, use []Option, icon string) string {
	runs, version, license := descriptions.ModelRunsTested, on.EngineVersion, "model "+m.License.Name
	keywords, sources := []string{"model", m.Kind}, []string{"https://github.com/petasus-ai/kaas-app-catalog"}
	var dependencies []map[string]string
	annotations := map[string]string{constants.ModelAnnotationKey: m.Kind}
	if untested(use) {
		runs = descriptions.ModelRuns
	}
	if len(use) > 0 {
		keywords, sources = append(keywords, "vllm", "gpu"), append(sources, "https://github.com/vllm-project/vllm")
		license += "; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms"
		dependencies = append(dependencies, map[string]string{"name": Engine, "version": on.Chart})
	}
	switch {
	case m.CPU == nil:
		annotations[requires.Annotation] = requires.GPU
	case len(use) > 0:
		runs = descriptions.ModelRunsOnBoth
		dependencies[0]["condition"] = Engine + ".enabled"
		dependencies = append(dependencies, map[string]string{"name": CPUEngine, "version": on.CPU.Chart, "condition": CPUEngine + ".enabled"})
	default:
		runs, version = descriptions.ModelRunsOnCPU, on.CPU.EngineVersion
		dependencies = append(dependencies, map[string]string{"name": CPUEngine, "version": on.CPU.Chart})
	}
	if m.CPU != nil {
		keywords, sources = append(keywords, "llama.cpp", "cpu"), append(sources, "https://github.com/ggml-org/llama.cpp")
		license += "; llama.cpp MIT"
	}
	annotations[constants.LicenseAnnotationKey] = license
	how := fmt.Sprintf(runs[descriptions.English], m.DisplayName)
	if untested(use) {
		how = descriptions.ModelUntested[descriptions.English] + " " + how
	}
	desc := strings.Join([]string{sentence(m.Description), how, descriptions.ModelVolume[descriptions.English]}, " ")
	head := map[string]interface{}{
		"apiVersion": "v2", "name": m.Name, "description": desc, "type": "application", "version": m.ChartVersion,
		"appVersion": version, "kubeVersion": m.Requirements.Kubernetes + "-0",
		"home":         "https://huggingface.co/" + m.source().ID,
		"sources":      sources,
		"keywords":     keywords,
		"dependencies": dependencies,
		"annotations":  annotations,
		"maintainers":  []map[string]string{{"name": "Petasus", "url": "https://github.com/petasus-ai/kaas-app-catalog"}},
	}
	return fmt.Sprintf(generated, m.Name) + marshal(head) + "icon: " + icon + "\n"
}

func sentence(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

// profile is the option as charts/vllm has it.
func (o Option) profile() map[string]interface{} {
	gpu := map[string]interface{}{"deviceClass": o.Class.DeviceClass}
	if n := o.Profile.GPU.PodGroups[0].GPUsPerPod; n != 1 {
		gpu["count"] = n
	}
	if len(o.Class.Selectors) > 0 {
		gpu["selectors"] = o.Class.Selectors
	}
	out := o.Profile.Values.toMap()
	out["gpu"] = gpu
	return out
}

func (s Settings) toMap() map[string]interface{} {
	data, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	out := map[string]interface{}{}
	if err := json.Unmarshal(data, &out); err != nil {
		panic(err)
	}
	return out
}

// exclude is model.exclude of the app, for a model with files that the engine does not read: a list in values replaces
// that of charts/vllm, so it has those too.
func (m *Model) exclude(on On) string {
	if len(m.Source.Exclude) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("    # Files of the repository that are not downloaded: vLLM does not read them.\n    exclude:\n")
	for _, file := range append(slices.Clone(on.Exclude), m.Source.Exclude...) {
		fmt.Fprintf(&b, "    - %q\n", file)
	}
	return b.String()
}

func (m *Model) valuesYAML(on On, use []Option) string {
	profiles := map[string]interface{}{}
	var list strings.Builder
	for _, o := range use {
		profiles[o.Name] = o.profile()
		fmt.Fprintf(&list, "  #   %s: %s\n", o.Name, o.Title)
	}
	token := "  # tokenSecret: a Secret of the project with a Hugging Face token. This model needs none.\n"
	secret := ""
	if m.Source.TokenRequired {
		token = "  # tokenSecret: a Secret of the project with a token of Hugging Face, of an account that has agreed\n" +
			"  # to the model's terms.\n"
		secret = "    tokenSecret:\n      name: \"\"\n      key: token\n"
	}
	way, commit, change := "The way to run the model, each tested on the GPU it names:", "at the commit that was tested",
		"What you change is not tested."
	if untested(use) {
		way, commit, change = "The way to run the model, and the GPU. One that is not tested yet has settings that are worked out, not\n"+
			"  # measured: it may not fit on the GPU, or be slow.", "at a fixed commit", "What you change is not what is tested."
	}
	tokenizer := ""
	if m.Source.Tokenizer != "" {
		tokenizer = "    tokenizer: " + m.Source.Tokenizer + "\n"
	}
	enabled := ""
	if m.CPU != nil {
		enabled = "  # Off, with llama-cpp.enabled on, the model runs on processors alone.\n  enabled: true\n"
	}
	return fmt.Sprintf(`# %[1]s, with vLLM. The values are those of the app vllm, under vllm.
vllm:
%[20]s  # %[15]s
%[2]s  profile: %[3]s
  # Your own changes to the profile, such as maxModelLen: 32768. %[17]s
  overrides: {}

  # The model, %[16]s.
%[4]s  model:
    id: %[5]s
    revision: %[6]s
%[18]s    kind: %[7]s
%[19]s%[8]s
  # The model's volume, which stays when the app is deleted. The weights have %[9]s GB.
  persistence:
    size: %[10]s
    # Empty: the cluster's default storage class.
    storageClass: ""

  # The cluster's model gateway offers the model, once an administrator has approved the project.
  gateway:
    register: true
  # The gateway is the only way to the model, with its keys and limits: a pod of the project reaches it
  # no other way.
  networkPolicy:
    sameProject: false
  # The key of the project's models. The first model app of the project makes the Secret.
  apiKeySecret:
    name: %[11]s

  # The image of the app vllm, again: a site that mirrors the catalog's images has its mirror put before
  # the registry here.
  image:
    registry: %[12]s
    repository: %[13]s
    tag: %[14]s

  # What the profiles have in common, and the profiles. Change neither: use overrides.
`, m.DisplayName, list.String(), use[0].Name, token, m.Source.ID, m.Source.Revision, m.Kind, secret,
		strings.TrimSuffix(gb(m.Source.WeightsGB), ".0"), m.volumeSize(), KeySecret,
		on.Image.Registry, on.Image.Repository, on.Image.Tag, way, commit, change, tokenizer, m.exclude(on), enabled) +
		indent(marshal(map[string]interface{}{
			"modelDefaults": m.Engines[Engine].Settings.toMap(),
			"profiles":      profiles,
		}), "  ") + m.distributed()
}

// distributed are the values with which the app dynamo-model spreads the model over several workers, "" for a model
// that has no settings of that engine. The model's own app has no use for them: the console installs the other app with
// them, and adds how the model is spread and on which GPU.
func (m *Model) distributed() string {
	e, ok := m.Engines[Distributed]
	if !ok {
		return ""
	}
	model := object{"id": m.Source.ID, "revision": m.Source.Revision}
	if m.Source.TokenRequired {
		model["tokenSecret"] = object{"name": "", "key": "token"}
	}
	return "\n# Not this app's: the values with which the console installs the app dynamo-model instead, where the model is to be\n" +
		"# spread over several workers. Not tested on a GPU yet.\n" +
		marshal(object{"distributed": object{
			"model":         model,
			"persistence":   object{"size": m.volumeSize()},
			"extraArgs":     e.ExtraArgs,
			"gateway":       object{"register": true},
			"networkPolicy": object{"sameProject": false},
			"apiKeySecret":  object{"name": KeySecret},
		}})
}

func indent(s, by string) string {
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	return by + strings.Join(lines, "\n"+by) + "\n"
}

type object = map[string]interface{}

// schema is values.schema.json. The console makes its short form of the values marked form.
func (m *Model) schema(use []Option) (string, error) {
	properties := object{}
	if m.CPU != nil {
		properties[CPUEngine] = m.cpuSchema(len(use) > 0)
	}
	if len(use) > 0 {
		properties[Engine] = m.gpuSchema(use)
	}
	data, err := json.MarshalIndent(object{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"title":   m.DisplayName, "type": "object",
		"properties": properties,
	}, "", "  ")
	return string(data) + "\n", err
}

// gpuSchema is the part for vLLM.
func (m *Model) gpuSchema(use []Option) object {
	var names []string
	var options []object
	for _, o := range use {
		names = append(names, o.Name)
		options = append(options, object{"label": o.Title, "value": o.Name})
	}
	about := "How the model runs, and on which GPU. Each has passed its test on that GPU."
	if untested(use) {
		about = "How the model runs, and on which GPU. One that is not tested yet may not fit on it, or be slow."
	}
	vllm := object{
		"profile": object{
			"type": "string", "form": true, "render": "select", "title": "Profile",
			"description": about,
			"enum":        names, "options": options, "defaultValue": names[0],
		},
		"persistence": object{"type": "object", "properties": object{
			"size": object{"type": "string", "form": true, "title": "Volume Size",
				"description": fmt.Sprintf("The model takes %s GB. The volume stays when the app is deleted.", gb(m.Source.WeightsGB))},
			"storageClass": object{"type": "string", "form": true, "title": "Storage Class",
				"description": "Leave it empty for the cluster's default."},
		}},
	}
	if m.Source.TokenRequired {
		vllm["model"] = object{"type": "object", "properties": object{"tokenSecret": object{"type": "object", "properties": object{
			"name": object{"type": "string", "form": true, "title": "Hugging Face Token",
				"description": "The Secret of this project whose key token holds the token of an account that has agreed to the model's terms."},
		}}}}
	}
	return object{"type": "object", "properties": vllm}
}

// readme is the app's page in the console.
func (m *Model) readme(options []Option) string {
	var b strings.Builder
	source := m.source()
	fmt.Fprintf(&b, "# %s\n\n%s\n\n", m.DisplayName, sentence(m.Description))
	fmt.Fprintf(&b, "| | |\n|---|---|\n| Model | [%[1]s](https://huggingface.co/%[1]s/tree/%[2]s), commit `%[3]s` |\n", source.ID, source.Revision, source.Revision[:12])
	needs := "Kubernetes " + m.Requirements.Kubernetes
	if !m.onlyCPU() {
		needs += ", NVIDIA driver " + m.Requirements.NvidiaDriver
		if m.CPU != nil {
			needs += " for a GPU"
		}
	}
	fmt.Fprintf(&b, "| License | [%s](%s) |\n| Weights | %s GB |\n| Most tokens | %s |\n| Needs | %s |\n",
		m.License.Name, m.License.URL, gb(source.WeightsGB), thousands(m.ContextLength), needs)
	if !m.onlyCPU() {
		b.WriteString(m.gpuReadme(options))
	}
	setting := "`vllm.overrides`, as in `maxModelLen: 32768`."
	if m.CPU != nil {
		b.WriteString(m.cpuReadme())
		if setting = "`llama-cpp.overrides`, as in `contextLength: 4096`."; !m.onlyCPU() {
			setting = "`vllm.overrides`, as in `maxModelLen: 32768`, or under `llama-cpp.overrides`, as in `contextLength: 4096`."
		}
	}
	b.WriteString("\n## Use it\n\nInstall the app in a project that an administrator has approved for models. " +
		"Once the model answers, the model gateway offers it, and a key of the gateway calls it. " +
		"The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.\n\n" +
		"To change a setting, put it under " + setting)
	if !untested(options) {
		b.WriteString(" That is no longer what was tested.")
	}
	b.WriteString("\n")
	return b.String()
}

// gpuReadme is the part of the app's page on GPUs.
func (m *Model) gpuReadme(options []Option) string {
	var b strings.Builder
	intro := "A profile has been tested on the GPU it names, with these results."
	if untested(options) {
		intro = "A profile that says \"not yet\" has not been tested on its GPU: its settings and the memory it needs are worked out, not\n" +
			"measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested."
	}
	b.WriteString("\n## Profiles\n\n" + intro + "\n\n" +
		"| Profile | GPU | Tokens | Memory used | First start | Tested |\n|---|---|---|---|---|---|\n")
	var not []Option
	for _, o := range options {
		if o.Why != "" {
			not = append(not, o)
			continue
		}
		if o.Untested {
			name := strings.TrimPrefix(o.Name, o.Profile.Intent+"-")
			fmt.Fprintf(&b, "| `%s` | %s | %s | about %d GB | - | not yet |\n", o.Name, gpuTitle(name), thousands(o.Profile.Values.MaxModelLen), o.Profile.GPU.MinMemoryGB)
			continue
		}
		t := o.Class.Test
		start := "-"
		if t.StartSeconds > 0 {
			start = fmt.Sprintf("%d s", t.StartSeconds)
		}
		memory := "-"
		if t.MemoryGB > 0 {
			memory = gb(t.MemoryGB) + " GB"
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s | %s, vLLM %s |\n", o.Name, t.GPU, thousands(o.Profile.Values.MaxModelLen), memory, start, t.Date, t.EngineVersion)
	}
	if text := unavailable(not); text != "" {
		b.WriteString("\nNot offered yet:\n\n" + text)
	}
	return b.String()
}

// unavailable lists the profiles the model file marks so. Those that wait for a test are not for users.
func unavailable(options []Option) string {
	var b strings.Builder
	for _, o := range options {
		if o.Profile.Unavailable != "" {
			fmt.Fprintf(&b, "- %s: %s\n", intentTitle(o.Profile.Intent), o.Profile.Unavailable)
		}
	}
	return b.String()
}

// card is model.yaml of the chart: what the console and the platform know of the model without a
// look into its values.
func (m *Model) card(on On, options []Option) string {
	profiles := []object{}
	for _, o := range options {
		if o.Why != "" && o.Profile.Unavailable == "" {
			continue
		}
		p := object{"name": o.Name, "intent": o.Profile.Intent, "title": o.Title, "engine": o.Profile.Engine}
		if o.Why != "" {
			p["unavailable"] = o.Why
			profiles = append(profiles, p)
			continue
		}
		p["maxModelLen"] = o.Profile.Values.MaxModelLen
		p["gpu"] = object{"deviceClass": o.Class.DeviceClass, "podGroups": o.Profile.GPU.PodGroups, "minMemoryGB": o.Profile.GPU.MinMemoryGB}
		p["test"] = o.Class.Test
		if o.Untested {
			// What another test found, of other settings, is not of this app.
			p["test"] = Test{Status: Pending}
		} else if measured := o.Class.measured(); len(measured) > 0 {
			p["performance"] = measured
		}
		profiles = append(profiles, p)
	}
	card := object{
		"name": m.Name, "displayName": m.DisplayName, "kind": m.Kind, "contextLength": m.ContextLength, "source": m.source(),
		"license": m.License, "requirements": m.Requirements,
		"engine": object{"name": Engine, "version": on.EngineVersion, "chart": on.Chart}, "profiles": profiles,
		"use": m.Use, "descriptions": m.Descriptions, "order": m.Order,
	}
	if m.CPU != nil && !slices.ContainsFunc(options, func(o Option) bool { return o.Why == "" }) {
		card["engine"] = object{"name": CPUEngine, "version": on.CPU.EngineVersion, "chart": on.CPU.Chart}
	}
	if m.CPU != nil {
		card["cpu"] = m.cpuCard(on)
	}
	if m.Parameters > 0 {
		card["parameters"] = m.Parameters
	}
	if m.Featured {
		card["featured"] = true
	}
	if m.Languages != nil {
		card["languages"] = m.Languages
	}
	if m.Reasoning != nil {
		card["reasoning"] = m.Reasoning
	}
	if input := m.Engines[Engine].ImageInput; input != nil && input.Offered {
		card["imageInput"] = true
	}
	if c := on.APIs.of(m); c != nil {
		card["apis"] = object{"date": on.APIs.Date, "gateway": on.APIs.Gateway, "engineVersion": on.APIs.Version, "paths": c.APIs}
	} else if paths := on.APIs.byEngine(m); paths != nil {
		card["apis"] = object{"date": on.APIs.Date, "gateway": on.APIs.Gateway, "engineVersion": on.APIs.Version, "byEngine": true, "paths": paths}
	}
	return fmt.Sprintf(generated, m.Name) + marshal(card)
}

// Paths lists the files in order, for whoever writes or compares them.
func Paths(files map[string]string) []string {
	out := make([]string, 0, len(files))
	for name := range files {
		out = append(out, path.Clean(name))
	}
	sort.Strings(out)
	return out
}
