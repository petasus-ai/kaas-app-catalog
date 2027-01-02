// Package descriptions reads the apps' summaries and descriptions in the console's languages
// (catalog/descriptions, a file for each chart). A summary is one line, for the app's card and the
// head of its page; a description is the text of its page, in one paragraph or two: what the app is
// and runs, then its data, the connection to it and how to go on. They are beside the charts and not in them, as
// they are how the App Store shows an app and not what a version installs: a better translation
// is no new version of the chart, and the apps a cluster has get it with the next import.
package descriptions

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"helm.sh/helm/v3/pkg/chart"
	"sigs.k8s.io/yaml"
)

const (
	// English is the language that the others are translated from, and the one the App Store shows
	// where it has no other.
	English = "en"
)

// Languages are the console's others, by its names of them: zh is Simplified Chinese and tc
// Traditional Chinese.
var Languages = []string{"ko", "zh", "tc", "ja"}

// Text is what the App Store says of a chart.
type Text struct {
	// OfChart is the description in the Chart.yaml, word for word, where English says it better: a
	// version that is out keeps its words, and its next one takes those of English.
	OfChart string
	// Descriptions and Summaries are by language, English too.
	Descriptions, Summaries map[string]string
}

// Texts are those of each chart, by the chart's name. They are for the chart whose own description
// they have, as OfChart or else as English, by which a check finds those of another text.
type Texts map[string]Text

// file is catalog/descriptions/<chart>.yaml.
type file struct {
	Chart   string            `json:"chart"`
	Summary map[string]string `json:"summary"`
	En      string            `json:"en"`
	Ko      string            `json:"ko"`
	Zh      string            `json:"zh"`
	Tc      string            `json:"tc"`
	Ja      string            `json:"ja"`
}

// Load reads the files of dir, <chart>.yaml, and refuses a key it does not know.
func Load(dir string) (Texts, error) { return load(dir, yaml.UnmarshalStrict) }

// LoadPublished reads files that may be newer than this program.
func LoadPublished(dir string) (Texts, error) { return load(dir, yaml.Unmarshal) }

func load(dir string, read func([]byte, interface{}, ...yaml.JSONOpt) error) (Texts, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%s has no descriptions", dir)
	}
	out := Texts{}
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		f := file{}
		if err := read(data, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out[strings.TrimSuffix(filepath.Base(name), ".yaml")] = Text{OfChart: f.Chart, Summaries: f.Summary,
			Descriptions: map[string]string{English: f.En, "ko": f.Ko, "zh": f.Zh, "tc": f.Tc, "ja": f.Ja}}
	}
	return out, nil
}

// Describe says whether the texts are of the description the chart has.
func (t Texts) Describe(chrt *chart.Chart) bool {
	own := t[chrt.Name()].OfChart
	if own == "" {
		own = t[chrt.Name()].Descriptions[English]
	}
	return own != "" && Same(own, chrt.Metadata.Description)
}

// Same says whether two texts have the same words, whatever their lines and paragraphs: a Chart.yaml
// has its description in one line.
func Same(a, b string) bool { return slices.Equal(strings.Fields(a), strings.Fields(b)) }

// of is the chart's text: that of its file, when it is of the description the chart has, and a model's.
func (t Texts) of(chrt *chart.Chart) Text {
	if t.Describe(chrt) {
		return t[chrt.Name()]
	}
	return ofModel(chrt)
}

// English is how the App Store describes the chart in English: as its file does, and without one as
// the chart does.
func (t Texts) English(chrt *chart.Chart) string {
	if text := strings.TrimSpace(t.of(chrt).Descriptions[English]); text != "" {
		return text
	}
	return chrt.Metadata.Description
}

// Of are the chart's descriptions in Languages, nil where it has none.
func (t Texts) Of(chrt *chart.Chart) map[string]string {
	return in(Languages, t.of(chrt).Descriptions)
}

// Summaries are the chart's summaries, English too, nil where it has none.
func (t Texts) Summaries(chrt *chart.Chart) map[string]string {
	return in(append([]string{English}, Languages...), t.of(chrt).Summaries)
}

// in are the texts of the languages, without those that are empty.
func in(languages []string, texts map[string]string) map[string]string {
	var out map[string]string
	for _, language := range languages {
		if text := strings.TrimSpace(texts[language]); text != "" {
			if out == nil {
				out = map[string]string{}
			}
			out[language] = text
		}
	}
	return out
}

// Annotation is what an annotation of an app holds: the texts as a JSON object by language, ""
// where there are none.
func Annotation(texts map[string]string) (string, error) {
	if len(texts) == 0 {
		return "", nil
	}
	data, err := json.Marshal(texts)
	return string(data), err
}
