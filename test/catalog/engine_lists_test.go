package catalog

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-app-catalog/internal/models"
)

// The platform reads in an app's package what its vLLM has (docs/model-server-values.md).
func TestEachEngineBringsItsList(t *testing.T) {
	t.Parallel()
	on, err := models.EngineChart(root)
	if err != nil {
		t.Fatal(err)
	}
	versions := map[string]string{"vllm": on.EngineVersion, "dynamo-model": ""}
	for chart, version := range versions {
		data, err := os.ReadFile(filepath.Join(root, "charts", chart, filepath.FromSlash(models.EngineFile)))
		if err != nil {
			t.Error(err)
			continue
		}
		list := &models.EngineChecks{}
		if err := yaml.UnmarshalStrict(data, list); err != nil {
			t.Errorf("%s: %v", chart, err)
			continue
		}
		if version != "" && list.Version != version {
			t.Errorf("%s has the list of vLLM %s, not %s", chart, list.Version, version)
		}
		if _, err := models.LoadEngine(root, models.Engine, list.Version); err != nil {
			t.Error(err)
			continue
		}
		original, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(models.EnginesDir), models.Engine+"-"+list.Version+".yaml"))
		if err != nil || !bytes.Equal(data, original) {
			t.Errorf("%s has not the list of catalog/engines: make check-engine and check-engine-dynamo copy it (%v)", chart, err)
		}
		k := list.Knows
		for name, names := range map[string][]string{"architectures": k.Architectures, "withoutAdapters": k.WithoutAdapters, "transformers": k.Transformers,
			"arguments": k.Arguments, "toolCallParsers": k.ToolCallParsers, "reasoningParsers": k.ReasoningParsers} {
			if len(names) < 10 {
				t.Errorf("%s: only %d %s", chart, len(names), name)
			}
		}
		for _, name := range []string{"Qwen3ForCausalLM", "TransformersForCausalLM"} {
			if !slices.Contains(k.Architectures, name) || slices.Contains(k.WithoutAdapters, name) {
				t.Errorf("%s: %s is not there, or takes no adapters", chart, name)
			}
		}
	}
	// The model that Dynamo's app runs by its own values is one that its vLLM was asked of.
	first, err := models.FirstModel(root, "dynamo-model")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "charts", "dynamo-model", filepath.FromSlash(models.EngineFile)))
	if err != nil {
		t.Fatal(err)
	}
	list := &models.EngineChecks{}
	if err := yaml.Unmarshal(data, list); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(list.Checks, func(c models.EngineCheck) bool {
		return c.ID == first.ID && c.Revision == first.Revision && c.Supported
	}) {
		t.Errorf("the vLLM of Dynamo was not asked of %s@%s, or does not run it: make check-engine-dynamo", first.ID, first.Revision)
	}
}
