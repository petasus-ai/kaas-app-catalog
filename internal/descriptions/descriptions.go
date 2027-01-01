// Package descriptions reads the apps' descriptions in the console's languages
// (catalog/descriptions, a file for each chart). They are beside the charts and not in them, as
// they are how the App Store shows an app and not what a version installs: a better translation
// is no new version of the chart, and the apps a cluster has get it with the next import.
package descriptions

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"helm.sh/helm/v3/pkg/chart"
	"sigs.k8s.io/yaml"
)

const (
	// English is the language that the others are translated from, and the one the App Store shows
	// where it has no other.
	English = "en"
	// ofChart is, beside the languages, the description in the Chart.yaml, word for word, where
	// English says it better: a version that is out keeps its words, and its next one takes those
	// of English.
	ofChart = "chart"
)

// Languages are the console's others, by its names of them: zh is Simplified Chinese and tc
// Traditional Chinese.
var Languages = []string{"ko", "zh", "tc", "ja"}

// modelFile is, in the chart of a model, its record, which has the description in Languages.
const modelFile = "model.yaml"

// Texts are the descriptions of each chart, by the chart's name and the language. They are for the
// chart whose own description they have, as ofChart or else as English, by which a check finds
// those of another text.
type Texts map[string]map[string]string

// Load reads the files of dir, <chart>.yaml.
func Load(dir string) (Texts, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%s has no descriptions", dir)
	}
	out := Texts{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		texts := map[string]string{}
		if err := yaml.UnmarshalStrict(data, &texts); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		out[strings.TrimSuffix(filepath.Base(file), ".yaml")] = texts
	}
	return out, nil
}

// Describe says whether the texts are of the description the chart has.
func (t Texts) Describe(chrt *chart.Chart) bool {
	texts := t[chrt.Name()]
	own := texts[ofChart]
	if own == "" {
		own = texts[English]
	}
	return own != "" && own == chrt.Metadata.Description
}

// English is how the App Store describes the chart in English: as its file does, and without one as
// the chart does.
func (t Texts) English(chrt *chart.Chart) string {
	if text := strings.TrimSpace(t[chrt.Name()][English]); text != "" && t.Describe(chrt) {
		return text
	}
	return chrt.Metadata.Description
}

// Of are the chart's descriptions in Languages, nil where it has none: those of its file, when
// they are of the description the chart has, and a model's those of its record.
func (t Texts) Of(chrt *chart.Chart) map[string]string {
	texts := t[chrt.Name()]
	if !t.Describe(chrt) {
		texts = nil
	}
	if texts == nil {
		for _, file := range chrt.Files {
			if file.Name == modelFile {
				record := struct {
					Descriptions map[string]string `json:"descriptions"`
				}{}
				if err := yaml.Unmarshal(file.Data, &record); err == nil {
					texts = record.Descriptions
				}
			}
		}
	}
	var out map[string]string
	for _, language := range Languages {
		if text := strings.TrimSpace(texts[language]); text != "" {
			if out == nil {
				out = map[string]string{}
			}
			out[language] = text
		}
	}
	return out
}

// Annotation is what the app's annotation holds: the descriptions as a JSON object by language,
// "" where the chart has none.
func (t Texts) Annotation(chrt *chart.Chart) (string, error) {
	texts := t.Of(chrt)
	if len(texts) == 0 {
		return "", nil
	}
	data, err := json.Marshal(texts)
	return string(data), err
}
