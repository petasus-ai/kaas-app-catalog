package catalog

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

// TestTrainingRecord runs the script with which a training job of the stack training-platform records the files of its
// model. ks-apiserver makes the same sum of the same files in TestWeightsSum of pkg/models/modelimports.
func TestTrainingRecord(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join(root, "catalog", "templates", "training-platform-*.yaml"))
	if err != nil || len(files) != 1 {
		t.Fatalf("%v %v", files, err)
	}
	text, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`(?s)        apiVersion: v1\n        kind: ConfigMap\n        metadata: \{name: record-model\}\n.*?\n        ---\n`).Find(text)
	config := struct {
		Data map[string]string `json:"data"`
	}{}
	if err := yaml.Unmarshal([]byte(strings.TrimSuffix(strings.ReplaceAll("\n"+string(found), "\n        ", "\n"), "---\n")), &config); err != nil || config.Data["record_model.py"] == "" {
		t.Fatalf("%v: %s", err, found)
	}
	// The engine of the stacks fills in {{ }} and ${ } of a manifest.
	if script := config.Data["record_model.py"]; strings.Contains(script, "{{") || strings.Contains(script, "${") {
		t.Error("the script has what a stack fills in")
	}
	dir := t.TempDir()
	write := func(name, content string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	script := write("record_model.py", config.Data["record_model.py"])
	write("model/model-00001-of-00002.safetensors", "one")
	write("model/model-00002-of-00002.safetensors", "two")
	write("model/a/\u00fc.safetensors", "three")
	write("model/config.json", "{}")
	write("none/config.json", "{}")

	run := func(model string, env ...string) (string, error) {
		t.Helper()
		log := write("log", "")
		cmd := exec.Command("python3", script, filepath.Join(dir, model))
		cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "TERMINATION_LOG=" + log}, env...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return string(out), err
		}
		left, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		return string(left), nil
	}
	const want = `{"petasusModel": {"files": 3, "bytes": 11, "digest": "44564135a2a99828b1057e0375bdc2ebb86ba712ca3d6a60c604747e9a8f2cb2"}}` + "\n"
	for _, env := range [][]string{nil, {"RANK=0", "PET_NODE_RANK=1"}, {"PET_NODE_RANK=0"}, {"JOB_COMPLETION_INDEX=0"}} {
		if got, err := run("model", env...); err != nil || got != want {
			t.Errorf("%v: it left %q, %v", env, got, err)
		}
	}
	// Only one of several processes has the model.
	for _, env := range []string{"RANK=1", "PET_NODE_RANK=1", "JOB_COMPLETION_INDEX=2"} {
		if got, err := run("none", env); err != nil || got != "" {
			t.Errorf("%s: it left %q, %v", env, got, err)
		}
	}
	if got, err := run("none"); err == nil || !strings.Contains(got, "no safetensors file") {
		t.Errorf("a folder without a model: %q, %v", got, err)
	}
}
