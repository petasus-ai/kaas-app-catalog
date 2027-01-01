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
