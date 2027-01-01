package catalog

import (
	"fmt"
	"strings"
	"testing"

	"github.com/petasus-ai/kaas-app-catalog/internal/catalog"
	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
	"github.com/petasus-ai/kaas-app-catalog/internal/models"
)

const chatCPU = "llm-chat-cpu"

// chatOnCPUs renders the template with the parameters, and gives the objects of each of its tasks.
func chatOnCPUs(t *testing.T, samples map[string]interface{}) map[string][]charts.Object {
	t.Helper()
	c := load(t)
	for _, tpl := range c.Templates {
		if tpl.SpecName() != chatCPU {
			continue
		}
		rendered, err := c.RenderTemplate(tpl, catalog.SampleValues, samples)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string][]charts.Object{}
		for _, r := range rendered {
			if r.Project != chatCPU {
				t.Errorf("the task %s is in the project %s", r.Task.Name, r.Project)
			}
			out[r.Task.Name] = r.Objects
		}
		return out
	}
	t.Fatal("no template " + chatCPU)
	return nil
}

// Its model, and each size that it offers, are those of the model file, which were measured: what the docs say of the speed holds
// for nothing else. A new commit or size there is a new version of the template.
func TestTheChatOnCPUsRunsWhatWasMeasured(t *testing.T) {
	t.Parallel()
	all, err := models.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	var cpu *models.CPU
	for _, m := range all {
		if m.Name == "gemma-4-e2b-it" {
			cpu = m.CPU
		}
	}
	if cpu == nil || len(cpu.Sizes) == 0 {
		t.Fatal("no model gemma-4-e2b-it for processors")
	}
	for i, size := range cpu.Sizes {
		samples := map[string]interface{}{"cpuCores": size.CPU}
		if i == 0 {
			samples = nil
		}
		objs := chatOnCPUs(t, samples)["llamacpp"]
		if got := at(t, container(t, objs), "resources", "requests"); fmt.Sprint(got) != fmt.Sprint(map[string]interface{}{"cpu": fmt.Sprint(size.CPU), "memory": size.Memory}) {
			t.Errorf("with %d cores the pod gets %v, and the measured one %s", size.CPU, got, size.Memory)
		}
		args := serveArgs(t, objs)
		for _, want := range []string{
			fmt.Sprintf("--threads %d ", size.CPU), fmt.Sprintf("--ctx-size %d ", cpu.Values.ContextLength), fmt.Sprintf("--parallel %d ", cpu.Values.Parallel),
			fmt.Sprintf("--batch-size %d ", cpu.Values.BatchSize), cpu.Source.ID + "/" + cpu.Source.File + " ",
		} {
			if !strings.Contains(args, want) {
				t.Errorf("with %d cores it has no %s: %s", size.CPU, want, args)
			}
		}
		if got := downloads(t, objs); got["MODEL_REVISION"] != cpu.Source.Revision || got["MODEL_SHA256"] != cpu.Source.SHA256 {
			t.Errorf("it downloads %v", got)
		}
	}
}

// Of another model nobody knows the commit and the sum: with those of the default one its download would fail.
func TestTheChatOnCPUsTakesAnotherModel(t *testing.T) {
	t.Parallel()
	for name, samples := range map[string]map[string]interface{}{
		"another repository":           {"model": "o/m-GGUF", "modelFile": "q4/m.gguf"},
		"another file of the same one": {"modelFile": "m.gguf"},
	} {
		got := downloads(t, chatOnCPUs(t, samples)["llamacpp"])
		if got["MODEL_REVISION"] != "main" || got["MODEL_SHA256"] != "" || got["MODEL_FILE"] != samples["modelFile"] {
			t.Errorf("%s: it downloads %v", name, got)
		}
	}
}

func downloads(t *testing.T, objs []charts.Object) values {
	t.Helper()
	return env(t, at(t, one(t, objs, "Deployment"), "spec", "template", "spec", "initContainers", 0))
}

// Each of these has the model read or write more than the question and its answer, and on processors that is time.
func TestTheChatOnCPUsAsksForTheAnswerAlone(t *testing.T) {
	t.Parallel()
	got := env(t, container(t, chatOnCPUs(t, nil)["chat"]))
	for _, name := range []string{"ENABLE_TITLE_GENERATION", "ENABLE_TAGS_GENERATION", "ENABLE_FOLLOW_UP_GENERATION", "ENABLE_RETRIEVAL_QUERY_GENERATION"} {
		if got[name] != "false" {
			t.Errorf("%s is %v", name, got[name])
		}
	}
	if meta := fmt.Sprint(got["DEFAULT_MODEL_METADATA"]); !strings.Contains(meta, `"builtin_tools": false`) || !strings.Contains(meta, `"vision": false`) {
		t.Errorf("a question brings the tools or pictures with it: %s", meta)
	}
}
