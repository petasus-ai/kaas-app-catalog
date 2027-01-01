package descriptions

import (
	"os"
	"path/filepath"
	"strings"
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
	write(t, dir, "valkey.yaml", "summary: {en: Keeps values., ko: 값을 둡니다.}\nen: |-\n  A cache.\n\n  It has a password.\nko: 캐시입니다.\nja: \"\"\n")
	texts, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	model := []*chart.File{{Name: "model.yaml", Data: []byte("descriptions: {ko: 대화 모델., fr: Un modèle.}\n")}}
	for name, tc := range map[string]struct {
		chart, description string
		files              []*chart.File
		want, summaries    string
	}{
		"of its file, in one line":    {"valkey", "A cache. It has a password.", nil, `{"ko":"캐시입니다."}`, `{"en":"Keeps values.","ko":"값을 둡니다."}`},
		"of another English":          {"valkey", "A cache, and more.", nil, "", ""},
		"without a file":              {"gitea", "Git.", nil, "", ""},
		"a model, of its own record":  {"qwen", "A model.", model, `{"ko":"대화 모델."}`, `{"en":"A model.","ko":"대화 모델."}`},
		"a model's record is no YAML": {"qwen", "A model.", []*chart.File{{Name: "model.yaml", Data: []byte("{")}}, "", ""},
	} {
		chrt := &chart.Chart{Metadata: &chart.Metadata{Name: tc.chart, Description: tc.description}, Files: tc.files}
		got, err := Annotation(texts.Of(chrt))
		if err != nil || got != tc.want {
			t.Errorf("%s: %q, %v, want %q", name, got, err, tc.want)
		}
		if got, err = Annotation(texts.Summaries(chrt)); err != nil || got != tc.summaries {
			t.Errorf("%s: the summaries %q, %v, want %q", name, got, err, tc.summaries)
		}
	}
}

// A file whose English is better than the released chart's says which words of the chart it is for.
func TestTheEnglishOfAChart(t *testing.T) {
	t.Parallel()
	texts := Texts{
		"valkey": {OfChart: "A cache, it is.", Descriptions: map[string]string{"en": "Valkey is a cache.", "ko": "캐시입니다."}},
		"gitea":  {Descriptions: map[string]string{"en": "Git.", "ko": "Git입니다."}},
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

// A model's chart has one English text; its page shows it in two paragraphs, in each language, with the
// record's line first, which alone is its summary.
func TestTheTextsOfAModel(t *testing.T) {
	t.Parallel()
	chrt := &chart.Chart{
		Metadata: &chart.Metadata{Name: "qwen3.8-27b", Description: "Qwen3.8-27B is a model. " + ModelUntested[English] +
			" The app runs Qwen3.8-27B with vLLM, and offers it to the cluster's model gateway. " + ModelVolume[English]},
		Files: []*chart.File{{Name: "model.yaml", Data: []byte("displayName: Qwen3.8-27B\ndescriptions: {ko: 대화 모델., ja: チャットモデル。}\n")}},
	}
	texts := Texts{}
	first, second, _ := strings.Cut(texts.English(chrt), "\n\n")
	if !Same(first+" "+second, chrt.Metadata.Description) || second != ModelVolume[English] {
		t.Errorf("the English %q", texts.English(chrt))
	}
	of := texts.Of(chrt)
	if want := "대화 모델. " + ModelUntested["ko"] + " 앱은 Qwen3.8-27B 모델을 vLLM으로 실행하고, 클러스터의 모델 게이트웨이에서 사용할 수 있게 합니다.\n\n" + ModelVolume["ko"]; of["ko"] != want || of["zh"] != "" {
		t.Errorf("the others %q", of)
	}
	if short := texts.Summaries(chrt); short[English] != "Qwen3.8-27B is a model." || short["ja"] != "チャットモデル。" || len(short) != 3 {
		t.Errorf("the summaries %q", short)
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
	write(t, dir, "valkey.yaml", "en: A cache.\nfr: Un cache.\n")
	if _, err := Load(dir); err == nil {
		t.Error("a language that the console does not have was read")
	}
}
