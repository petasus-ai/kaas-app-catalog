package models

import (
	"strings"
	"testing"
)

func TestRecord(t *testing.T) {
	const text = `# The first line.
name: m-1b
displayName: M 1B
description: M 1B, a model.
descriptions: {ko: 모델., zh: 模型。, tc: 模型。, ja: モデル。}
chartVersion: 1.0.0
kind: chat
use: chat
order: 10
icon: qwen
level: minimal
contextLength: 65536
source: {id: o/M-1B, revision: 0123456789abcdef0123456789abcdef01234567, architecture: A, weightsGB: 30.87}
license: {name: Apache-2.0, url: https://example.com, commercialUse: true}
requirements: {kubernetes: ">=1.34.0", nvidiaDriver: ">=580"}
engines:
  vllm: {minVersion: 0.35.0}   # as it is
profiles:
- intent: standard
  engine: vllm
  values: {maxModelLen: 32768}
  gpu:
    podGroups: [{pods: 1, gpusPerPod: 1}]
    minMemoryGB: 40
    classes:
    - deviceClass: h100-80gb.gpu.nvidia.com
      test: {status: pending}
    - deviceClass: b200-180gb.gpu.nvidia.com   # the second
      test: {status: pending}
# The last line.
`
	m := parse(t, text)
	pass(m, 0, 1)
	want := m.Profiles[0].GPU.Classes[1].Test
	got, err := Record(text, "standard", "b200-180gb", want)
	if err != nil {
		t.Fatal(err)
	}
	pending := "      test: {status: pending}\n# The last line.\n"
	if !strings.HasPrefix(got, strings.TrimSuffix(text, pending)) || !strings.HasSuffix(got, "\n# The last line.\n") {
		t.Fatalf("more than the test has changed:\n%s", got)
	}
	if names := usable(parse(t, got), on); len(names) != 1 || names[0] != "standard-b200-180gb" {
		t.Errorf("the app has %v", names)
	}
	// Again over a result, which has lines of its own.
	failed := Test{Status: Failed, Of: want.Of, Date: want.Date, Chart: "1.2.0", EngineVersion: "0.36.0", Reason: "it ran\nout of memory"}
	again, err := Record(got, "standard", "b200-180gb", failed)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(again, "startSeconds") || !strings.HasSuffix(again, "\n# The last line.\n") || parse(t, again).Profiles[0].GPU.Classes[1].Test.Reason != failed.Reason {
		t.Errorf("the second result is\n%s", again)
	}
	for name, c := range map[string]struct {
		text, intent, class string
		result              Test
	}{
		"no such GPU":           {text, "standard", "l40s-48gb", want},
		"no such profile":       {text, "many-users", "b200-180gb", want},
		"a class on one line":   {file, "standard", "b200-180gb", want},
		"a result without data": {text, "standard", "b200-180gb", Test{Status: Passed}},
	} {
		if _, err := Record(c.text, c.intent, c.class, c.result); err == nil {
			t.Errorf("%s: it is written", name)
		}
	}
}
