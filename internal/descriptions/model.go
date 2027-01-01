package descriptions

import (
	"strings"

	"helm.sh/helm/v3/pkg/chart"
	"sigs.k8s.io/yaml"
)

// modelFile is, in the chart of a model, its record, which says in one line what the model is for, in
// Languages.
const modelFile = "model.yaml"

// The description of a model app is what the model is for, and these, which are of every model. %s is the
// model's name. The English is in the chart (internal/models), so a change of it is a new version of each.
var (
	ModelRuns = map[string]string{
		English: "The app runs %s with vLLM, and offers it to the cluster's model gateway.",
		"ko":    "앱은 %s 모델을 vLLM으로 실행하고, 클러스터의 모델 게이트웨이에서 사용할 수 있게 합니다.",
		"zh":    "应用使用 vLLM 运行 %s，并通过集群的模型网关提供该模型。",
		"tc":    "應用程式使用 vLLM 執行 %s，並透過叢集的模型閘道提供該模型。",
		"ja":    "アプリは%sをvLLMで実行し、クラスターのモデルゲートウェイで使用できるようにします。",
	}
	ModelRunsTested = map[string]string{
		English: "The app runs %s with vLLM on the GPUs of a tested profile, and offers it to the cluster's model gateway.",
		"ko":    "앱은 테스트를 마친 프로필의 GPU에서 %s 모델을 vLLM으로 실행하고, 클러스터의 모델 게이트웨이에서 사용할 수 있게 합니다.",
		"zh":    "应用使用 vLLM 运行 %s，所用的 GPU 由经过测试的配置文件指定，并通过集群的模型网关提供该模型。",
		"tc":    "應用程式使用 vLLM 執行 %s，所用的 GPU 由經過測試的設定檔指定，並透過叢集的模型閘道提供該模型。",
		"ja":    "アプリは、テスト済みのプロファイルのGPUで%sをvLLMで実行し、クラスターのモデルゲートウェイで使用できるようにします。",
	}
	ModelRunsOnCPU = map[string]string{
		English: "The app runs %s with llama.cpp on CPUs only, and offers it to the cluster's model gateway.",
		"ko":    "앱은 GPU 없이 CPU에서 %s 모델을 llama.cpp로 실행하고, 클러스터의 모델 게이트웨이에서 사용할 수 있게 합니다.",
		"zh":    "应用仅使用 CPU，通过 llama.cpp 运行 %s，并通过集群的模型网关提供该模型。",
		"tc":    "應用程式僅使用 CPU，透過 llama.cpp 執行 %s，並透過叢集的模型閘道提供該模型。",
		"ja":    "アプリは、GPUを使わずCPUだけで%sをllama.cppで実行し、クラスターのモデルゲートウェイで使用できるようにします。",
	}
	ModelRunsOnBoth = map[string]string{
		English: "The app runs %s with vLLM on a GPU, or with llama.cpp on CPUs only, and offers it to the cluster's model gateway.",
		"ko":    "앱은 %s 모델을 GPU에서는 vLLM으로, CPU에서는 llama.cpp로 실행하고, 클러스터의 모델 게이트웨이에서 사용할 수 있게 합니다.",
		"zh":    "应用在 GPU 上使用 vLLM，或仅用 CPU 时使用 llama.cpp 运行 %s，并通过集群的模型网关提供该模型。",
		"tc":    "應用程式在 GPU 上使用 vLLM，或僅用 CPU 時使用 llama.cpp 執行 %s，並透過叢集的模型閘道提供該模型。",
		"ja":    "アプリは%sを、GPUではvLLMで、CPUだけの場合はllama.cppで実行し、クラスターのモデルゲートウェイで使用できるようにします。",
	}
	ModelUntested = map[string]string{
		English: "Not tested on a GPU yet: what it needs of one is an estimate.",
		"ko":    "아직 GPU에서 테스트하지 않았으므로, 필요한 GPU 사양은 추정한 값입니다.",
		"zh":    "尚未在 GPU 上测试，因此所需的 GPU 规格为估算值。",
		"tc":    "尚未在 GPU 上測試，因此所需的 GPU 規格為預估值。",
		"ja":    "GPUではまだテストしていないため、必要なGPUの仕様は推定値です。",
	}
	ModelVolume = map[string]string{
		English: "The model comes from Hugging Face, once, to a volume that stays when the app is deleted.",
		"ko":    "모델은 Hugging Face에서 볼륨으로 한 번만 다운로드하며, 앱을 삭제해도 이 볼륨은 남습니다.",
		"zh":    "模型只需从 Hugging Face 下载到卷中一次，删除应用后，该卷会保留。",
		"tc":    "模型只需從 Hugging Face 下載到磁碟區一次，刪除應用程式後，該磁碟區會保留。",
		"ja":    "モデルはHugging Faceからボリュームに1回だけダウンロードされ、アプリを削除してもこのボリュームは残ります。",
	}
)

// ofModel are the texts of a model's chart, of its record and of the sentences above, in the order of the
// chart's own; none for another chart.
func ofModel(chrt *chart.Chart) Text {
	record := struct {
		DisplayName  string            `json:"displayName"`
		Descriptions map[string]string `json:"descriptions"`
	}{}
	for _, f := range chrt.Files {
		if f.Name == modelFile {
			if err := yaml.Unmarshal(f.Data, &record); err != nil {
				return Text{}
			}
		}
	}
	if len(record.Descriptions) == 0 {
		return Text{}
	}
	own := strings.Join(strings.Fields(chrt.Metadata.Description), " ")
	what, _, more := strings.Cut(own, ". ")
	if more {
		what += "."
	}
	short := map[string]string{English: what}
	for _, language := range Languages {
		short[language] = record.Descriptions[language]
	}
	t := Text{Summaries: short, Descriptions: map[string]string{English: own}}
	if !strings.HasSuffix(own, " "+ModelVolume[English]) {
		// A chart from before these sentences, or another's: its summary is all that is translated.
		for _, language := range Languages {
			t.Descriptions[language] = short[language]
		}
		return t
	}
	runs := ModelRunsTested
	untested := strings.Contains(own, ModelUntested[English])
	if untested {
		runs = ModelRuns
	}
	for _, where := range []map[string]string{ModelRunsOnCPU, ModelRunsOnBoth} {
		if strings.Contains(own, strings.ReplaceAll(where[English], "%s", record.DisplayName)) {
			runs = where
		}
	}
	for language, text := range short {
		if strings.TrimSpace(text) == "" {
			continue
		}
		space := ""
		if language == English || language == "ko" {
			space = " "
		}
		if untested {
			text += space + ModelUntested[language]
		}
		text += space + strings.ReplaceAll(runs[language], "%s", record.DisplayName)
		t.Descriptions[language] = text + "\n\n" + ModelVolume[language]
	}
	return t
}
