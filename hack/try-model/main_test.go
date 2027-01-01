package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/petasus-ai/kaas-app-catalog/internal/models"
)

// server is a vLLM that answers well but where broken says not. A word is a token.
func server(t *testing.T, limit int, broken string) client {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Model, Prompt, Input string
			Messages             []struct{ Content string }
			Tools                []interface{}
		}
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.Model != "o/m" || r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		text := b.Input
		if len(b.Messages) > 0 {
			text = b.Messages[0].Content
		}
		n := len(strings.Fields(text))
		message := map[string]interface{}{"content": "It is Seoul.", "reasoning": "Let me see."}
		switch {
		case r.URL.Path == "/tokenize":
			fmt.Fprintf(w, `{"count": %d}`, len(strings.Fields(b.Prompt)))
			return
		case n > limit && broken == "memory":
			w.WriteHeader(http.StatusInternalServerError)
			return
		case n > limit && broken != "short":
			w.WriteHeader(http.StatusBadRequest)
			return
		case r.URL.Path == "/v1/embeddings":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": []interface{}{map[string]interface{}{"embedding": make([]float64, 64)}}, "usage": map[string]int{"prompt_tokens": n}})
			return
		case len(b.Tools) > 0 && broken != "tools":
			message = map[string]interface{}{"content": nil, "tool_calls": []interface{}{map[string]interface{}{"function": map[string]string{"name": "get_weather", "arguments": `{"city": "Seoul"}`}}}}
		case broken == "chat":
			message["content"] = "It is Paris."
		case broken == "reasoning":
			message = map[string]interface{}{"content": "Let me see.</think>It is Seoul."}
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"choices": []interface{}{map[string]interface{}{"message": message}}, "usage": map[string]int{"prompt_tokens": n, "completion_tokens": 3}})
	}))
	t.Cleanup(s.Close)
	return client{address: s.URL, key: "k", model: "o/m"}
}

func TestTheChecks(t *testing.T) {
	const limit = 8192
	model := func(kind string, args ...string) (*models.Model, *models.Profile) {
		m := &models.Model{Kind: kind, Engines: map[string]models.EngineSettings{"vllm": {Settings: models.Settings{ExtraArgs: args}}}}
		return m, &models.Profile{Engine: "vllm", Values: models.Settings{MaxModelLen: limit}}
	}
	all := []string{"--tool-call-parser=x", "--reasoning-parser=x"}
	for name, c := range map[string]struct {
		kind, broken string
		args         []string
		want         map[string]string
	}{
		"a chat model":     {"chat", "", all, map[string]string{"chat": "passed", "tools": "passed", "reasoning": "passed", "max-length": "passed"}},
		"without parsers":  {"chat", "", nil, map[string]string{"chat": "passed", "tools": "not-applicable", "reasoning": "not-applicable", "max-length": "passed"}},
		"a wrong answer":   {"chat", "chat", all, map[string]string{"chat": "failed"}},
		"no call":          {"chat", "tools", all, map[string]string{"tools": "failed", "chat": "passed"}},
		"reasoning in it":  {"chat", "reasoning", all, map[string]string{"reasoning": "failed"}},
		"out of memory":    {"chat", "memory", all, map[string]string{"max-length": "failed"}},
		"too long, taken":  {"chat", "short", all, map[string]string{"max-length": "failed"}},
		"embeddings":       {"embedding", "", nil, map[string]string{"embedding": "passed", "max-length": "passed", "chat": "", "tools": ""}},
		"embeddings, gone": {"embedding", "memory", nil, map[string]string{"embedding": "passed", "max-length": "failed"}},
	} {
		t.Run(name, func(t *testing.T) {
			m, p := model(c.kind, c.args...)
			got := map[string]string{}
			err := server(t, limit, c.broken).checks(m, p, false, got)
			for check, want := range c.want {
				if got[check] != want {
					t.Errorf("%s is %q, not %q (%v)", check, got[check], want, err)
				}
			}
			if (err != nil) != (c.broken != "") {
				t.Errorf("the error is %v", err)
			}
		})
	}
}

func TestReadGPUs(t *testing.T) {
	r := &models.Test{}
	if err := readGPUs("NVIDIA H100 80GB HBM3, 580.95.05, 70000\nNVIDIA H100 80GB HBM3, 580.95.05, 72000\n", r); err != nil {
		t.Fatal(err)
	}
	if r.GPU != "NVIDIA H100 80GB HBM3" || r.Driver != "580.95.05" || r.MemoryGB != 75.5 {
		t.Errorf("got %+v", r)
	}
	if err := readGPUs("No devices were found", r); err == nil {
		t.Error("no GPU is taken for one")
	}
}

func TestTheStateOfThePods(t *testing.T) {
	const ready = `"conditions":[{"type":"Ready","status":"True"}]`
	container := func(list, name, state string) string {
		return fmt.Sprintf(`"%s":[{"name":%q,"restartCount":3,%s}]`, list, name, state)
	}
	const ended = `"state":{"terminated":{"exitCode":1,"reason":"Error","message":"no"}}`
	for name, c := range map[string]struct {
		pod         string
		ready, over bool
		// verdict: what is said is of the model, and no fault of the cluster's.
		verdict bool
		why     string
	}{
		"ready":                      {`{"status":{` + ready + `}}`, true, false, false, ""},
		"ready, and it ends":         {`{"metadata":{"name":"p","deletionTimestamp":"2026-12-31T00:00:00Z"},"status":{` + ready + `}}`, false, false, false, "still ends"},
		"no GPU":                     {`{"status":{"conditions":[{"type":"PodScheduled","status":"False","message":"cannot allocate all claims"}]}}`, false, false, false, "cannot allocate all claims"},
		"a claim refused by a quota": {`{"metadata":{"name":"p"},"status":{"phase":"Pending"}}`, false, false, false, "p waits"},
		"refused by the check":       {`{"status":{` + container("initContainerStatuses", "check", ended) + `}}`, false, true, true, "check ended with 1"},
		"no download":                {`{"status":{` + container("initContainerStatuses", "download", ended) + `}}`, false, true, false, "download ended with 1"},
		"vLLM ends":                  {`{"status":{` + container("containerStatuses", "vllm", ended) + `}}`, false, true, true, "vllm ended with 1"},
		"vLLM starts":                {`{"status":{` + container("containerStatuses", "vllm", `"state":{"running":{}}`) + `}}`, false, false, true, "vllm is at work"},
		"the image does not come":    {`{"status":{` + container("containerStatuses", "vllm", `"state":{"waiting":{"reason":"ImagePullBackOff","message":"no such image"}}`) + `}}`, false, false, false, "no such image"},
		"the download is under way":  {`{"status":{` + container("initContainerStatuses", "download", `"state":{"running":{}}`) + `}}`, false, false, false, "download is at work"},
	} {
		t.Run(name, func(t *testing.T) {
			p := &pods{}
			if err := json.Unmarshal([]byte(`{"items":[`+c.pod+`]}`), p); err != nil {
				t.Fatal(err)
			}
			ready, over, why := p.state()
			var beside notTried
			if ready != c.ready || over != c.over || why != nil && errors.As(why, &beside) == c.verdict || !strings.Contains(fmt.Sprint(why), c.why) {
				t.Errorf("ready %v, over %v: %v", ready, over, why)
			}
		})
	}
}

// commands puts a kubectl and a helm first in the PATH, which do what the shell script says.
func commands(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"kubectl", "helm"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\ncd '"+dir+"'\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	before := pause
	pause = 10 * time.Millisecond
	t.Cleanup(func() { pause = before })
}

func TestThePodOfBeforeIsNotTheApps(t *testing.T) {
	// Each look at the Deployment is one step on: the old pod, no pod, the new one.
	commands(t, `
if [ "$2" = pods ]; then echo '{"items":[{"status":{"conditions":[{"type":"Ready","status":"True"}]}}]}'; exit; fi
echo x >> looks
case $(wc -l < looks | tr -d ' ') in
1) echo '{"metadata":{"generation":2},"status":{"observedGeneration":1,"replicas":1,"updatedReplicas":1,"readyReplicas":1}}';;
2) echo '{"metadata":{"generation":2},"status":{"observedGeneration":2,"replicas":1,"readyReplicas":1}}';;
*) echo '{"metadata":{"generation":2},"status":{"observedGeneration":2,"replicas":1,"updatedReplicas":1,"readyReplicas":1}}'; touch new;;
esac
`)
	if err := waitReady(options{project: "p", wait: 10 * time.Second}); err != nil {
		t.Fatal(err)
	}
	dir, _, _ := strings.Cut(os.Getenv("PATH"), string(os.PathListSeparator))
	if _, err := os.Stat(filepath.Join(dir, "new")); err != nil {
		t.Error("the pod of before was taken for the new one")
	}
}

func TestAClusterThatIsGoneIsNoResult(t *testing.T) {
	commands(t, "echo connection refused >&2; exit 1\n")
	err := waitReady(options{project: "p", wait: 50 * time.Millisecond})
	var beside notTried
	if !errors.As(err, &beside) || !strings.Contains(err.Error(), "connection refused") {
		t.Errorf("got %v", err)
	}
}

func TestTheGatewayIsAskedFirst(t *testing.T) {
	commands(t, "touch installed\n")
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte("wrong\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := server(t, 10, "")
	err := try(options{project: "p", gateway: s.address, gatewayKey: key}, nil, nil, nil, models.On{}, nil)
	var beside notTried
	if !errors.As(err, &beside) || !strings.Contains(err.Error(), "401") {
		t.Errorf("got %v", err)
	}
}

func TestASimulationDoesNotReplaceATest(t *testing.T) {
	root := t.TempDir()
	put := func(name, text string) {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("charts/vllm/Chart.yaml", "version: 1.0.0\nappVersion: 0.36.0\n")
	put("charts/vllm/values.yaml", "image: {registry: r, repository: v, tag: t}\n")
	put("charts/llama-cpp/Chart.yaml", "version: 1.0.0\nappVersion: b1\n")
	put("charts/llama-cpp/values.yaml", "image: {registry: r, repository: l, tag: server-b1}\n")
	text, err := os.ReadFile("../../catalog/models/a.x-4.0-light.yaml")
	if err != nil {
		t.Fatal(err)
	}
	passed, err := models.Record(string(text), "standard", "h100-80gb", models.Test{Status: models.Passed, Of: "x", Date: "2026-12-31", Chart: "1.0.0",
		EngineVersion: "0.36.0", GPU: "g", Driver: "d", StartSeconds: 1, MemoryGB: 1,
		Checks: map[string]string{"chat": "passed", "gateway": "passed", "max-length": "passed", "reasoning": "not-applicable", "tools": "passed"}})
	if err != nil {
		t.Fatal(err)
	}
	put("catalog/models/a.x-4.0-light.yaml", passed)
	t.Chdir(root)
	err = run(options{simulate: true}, "a.x-4.0-light", "standard-h100-80gb")
	if err == nil || !strings.Contains(err.Error(), "has passed its test") {
		t.Errorf("got %v", err)
	}
}

func TestASimulatedCallMayBeCut(t *testing.T) {
	for _, c := range []struct {
		name, finish, arguments string
		simulate, ok            bool
	}{
		{"cut, simulated", "length", "Infinity", true, true},
		{"cut", "length", "Infinity", false, false},
		{"broken, simulated", "stop", "Infinity", true, false},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprintf(w, `{"choices":[{"finish_reason":%q,"message":{"tool_calls":[{"function":{"name":"get_weather","arguments":%q}}]}}]}`, c.finish, c.arguments)
		}))
		err := client{address: s.URL}.tools(c.simulate)
		s.Close()
		if (err == nil) != c.ok {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}
