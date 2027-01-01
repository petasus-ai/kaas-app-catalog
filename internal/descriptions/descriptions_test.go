package descriptions

import (
	"os"
	"path/filepath"
	"testing"

	"helm.sh/helm/v3/pkg/chart"
)

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTheDescriptionsOfAChart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "valkey.yaml", "en: A cache.\nko: 캐시입니다.\nja: \"\"\n")
	texts, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	model := []*chart.File{{Name: "model.yaml", Data: []byte("descriptions: {ko: 대화 모델., fr: Un modèle.}\n")}}
	for name, tc := range map[string]struct {
		chart, description string
		files              []*chart.File
		want               string
	}{
		"of its file":                 {"valkey", "A cache.", nil, `{"ko":"캐시입니다."}`},
		"of another English":          {"valkey", "A cache, and more.", nil, ""},
		"without a file":              {"gitea", "Git.", nil, ""},
		"a model, of its own record":  {"qwen", "A model.", model, `{"ko":"대화 모델."}`},
		"a model's record is no YAML": {"qwen", "A model.", []*chart.File{{Name: "model.yaml", Data: []byte("{")}}, ""},
	} {
		got, err := texts.Annotation(&chart.Chart{Metadata: &chart.Metadata{Name: tc.chart, Description: tc.description}, Files: tc.files})
		if err != nil || got != tc.want {
			t.Errorf("%s: %q, %v, want %q", name, got, err, tc.want)
		}
	}
}

// A file whose English is better than the released chart's says which words of the chart it is for.
func TestTheEnglishOfAChart(t *testing.T) {
	t.Parallel()
	texts := Texts{
		"valkey": {"chart": "A cache, it is.", "en": "Valkey is a cache.", "ko": "캐시입니다."},
		"gitea":  {"en": "Git.", "ko": "Git입니다."},
	}
	for name, tc := range map[string]struct {
		chart, description, want string
		translated               bool
	}{
		"better than the chart's":     {"valkey", "A cache, it is.", "Valkey is a cache.", true},
		"of another text":             {"valkey", "A cache, and more.", "A cache, and more.", false},
		"of a chart that took it":     {"valkey", "Valkey is a cache.", "Valkey is a cache.", false},
		"the chart's own":             {"gitea", "Git.", "Git.", true},
		"of a chart without any file": {"memos", "Notes.", "Notes.", false},
	} {
		chrt := &chart.Chart{Metadata: &chart.Metadata{Name: tc.chart, Description: tc.description}}
		if got := texts.English(chrt); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
		if got := len(texts.Of(chrt)) > 0; got != tc.translated {
			t.Errorf("%s: translated %t, want %t", name, got, tc.translated)
		}
	}
}

func TestLoadRefusesWhatIsNoDescriptions(t *testing.T) {
	t.Parallel()
	if _, err := Load(t.TempDir()); err == nil {
		t.Error("a folder without descriptions was read")
	}
	dir := t.TempDir()
	write(t, dir, "valkey.yaml", "ko: [a, b]\n")
	if _, err := Load(dir); err == nil {
		t.Error("a list was read as a description")
	}
}
