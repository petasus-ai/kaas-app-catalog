// try-model installs the app of a model with one of its profiles on a cluster, tries it, and writes the
// result into the model's file (catalog/models), from where make models takes a profile into the app.
// Run it at the repository's top, with KUBECONFIG set to the cluster's file.
//
//	try-model [flags] <model> <profile>        such as qwen3.8-27b standard-h100-80gb
//
//	-project    the project to install in, m-test-<model> without one. The cluster's administrator has
//	            approved it for models (the ModelGateway)
//	-gateway    the address of the model gateway, such as http://127.0.0.1:4000, with -gateway-model,
//	            the name it gives the model, and -gateway-key, a file with a key for it
//	-values     a file of values over the app's, for the site alone: a storage class, a mirror. It is not for
//	            what the profile sets
//	-simulate   the cluster has no such GPU, and the values bring another image or a small model: the
//	            result is simulated, and puts nothing into an app
//	-wait       how long the first start may take, 2h without it
//	-keep       leave the app there
//
// A cluster or a gateway that cannot be reached, an app that cannot be installed, a pod that gets no GPU and
// a download that fails are no result, and change no file: they say nothing of the profile.
//
// It asks for a chat, a tool call, the reasoning apart from the answer, and a request as long as the profile
// allows, or for an embedding, then the same model through the gateway.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/petasus-ai/kaas-app-catalog/internal/icons"
	"github.com/petasus-ai/kaas-app-catalog/internal/models"
)

const release = "model"

type options struct {
	project, gateway, gatewayModel, gatewayKey, values string
	simulate, keep                                     bool
	wait                                               time.Duration
}

func main() {
	var o options
	flag.StringVar(&o.project, "project", "", "the project")
	flag.StringVar(&o.gateway, "gateway", "", "the gateway's address")
	flag.StringVar(&o.gatewayModel, "gateway-model", "", "the model's name there")
	flag.StringVar(&o.gatewayKey, "gateway-key", "", "a file with a key for it")
	flag.StringVar(&o.values, "values", "", "a file of values for the site")
	flag.BoolVar(&o.simulate, "simulate", false, "no such GPU is there")
	flag.BoolVar(&o.keep, "keep", false, "leave the app")
	flag.DurationVar(&o.wait, "wait", 2*time.Hour, "how long a first start may take")
	flag.Parse()
	if flag.NArg() != 2 || os.Getenv("KUBECONFIG") == "" || o.gateway == "" || o.gatewayModel == "" || o.gatewayKey == "" {
		fmt.Fprintln(os.Stderr, "usage: KUBECONFIG=... try-model -gateway <address> -gateway-model <name> -gateway-key <file> [flags] <model> <profile>")
		os.Exit(2)
	}
	if err := run(o, flag.Arg(0), flag.Arg(1)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(o options, name, profile string) error {
	on, err := models.EngineChart(".")
	if err != nil {
		return err
	}
	file := filepath.Join(filepath.FromSlash(models.Dir), name+".yaml")
	text, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	m, err := models.Parse(text)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	var option *models.Option
	all := m.Options(on)
	var names []string
	for i := range all {
		all[i].Why = "not this test's"
		if all[i].Class == nil || all[i].Profile.Unavailable != "" {
			continue
		}
		names = append(names, all[i].Name)
		if all[i].Name == profile {
			option = &all[i]
			option.Why = ""
		}
	}
	if option == nil {
		return fmt.Errorf("%s has the profiles %s, not %s", name, strings.Join(names, ", "), profile)
	}
	if o.simulate && option.Class.Test.Status == models.Passed {
		return fmt.Errorf("%s of %s has passed its test on the GPU: a simulation would take its place, and the profile out of the app", profile, name)
	}
	if o.project == "" {
		o.project = "m-test-" + strings.ReplaceAll(name, ".", "-")
	}

	result := models.Test{Status: models.Passed, Of: m.Digest(option.Profile, option.Class, on), Date: time.Now().UTC().Format("2006-01-02"),
		Chart: on.Chart, EngineVersion: on.EngineVersion, Checks: map[string]string{}}
	if o.simulate {
		result.Status = models.Simulated
	}
	err = try(o, m, option, all, on, &result)
	var broken notTried
	if errors.As(err, &broken) {
		return err
	}
	if err != nil {
		result.Status, result.Reason = models.Failed, err.Error()
	}
	class := strings.TrimPrefix(option.Name, option.Profile.Intent+"-")
	changed, werr := models.Record(string(text), option.Profile.Intent, class, result)
	if werr != nil {
		return errors.Join(err, fmt.Errorf("the result is not written: %w", werr))
	}
	if werr := os.WriteFile(file, []byte(changed), 0o644); werr != nil {
		return errors.Join(err, werr)
	}
	fmt.Printf("%s, %s: %s, in %s\n", name, profile, result.Status, file)
	return err
}

// notTried is what went wrong before or beside the model: it says nothing of the profile, and is no result.
type notTried struct{ error }

// try installs the app and fills in the result. An error is why the profile fails, but for notTried.
func try(o options, m *models.Model, option *models.Option, all []models.Option, on models.On, result *models.Test) error {
	// The gateway comes last, hours later for a large model: a wrong key or address shows before the install.
	secret, err := os.ReadFile(o.gatewayKey)
	if err != nil {
		return notTried{err}
	}
	through := client{address: strings.TrimSuffix(o.gateway, "/"), key: strings.TrimSpace(string(secret)), model: o.gatewayModel}
	if err := through.answers(); err != nil {
		return notTried{fmt.Errorf("the gateway: %w", err)}
	}
	dir, err := os.MkdirTemp("", "try-model")
	if err != nil {
		return notTried{err}
	}
	defer os.RemoveAll(dir)
	icon, err := icons.URI(".", "models", m.Icon)
	if err != nil {
		return notTried{err}
	}
	files, err := m.App(".", on, all, icon)
	if err != nil {
		return notTried{err}
	}
	for name, text := range files {
		file := filepath.Join(dir, m.Name, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return notTried{err}
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			return notTried{err}
		}
	}
	args := []string{"upgrade", "--install", release, filepath.Join(dir, m.Name), "-n", o.project, "--create-namespace", "--set", "vllm.profile=" + option.Name}
	if o.values != "" {
		args = append(args, "-f", o.values)
	}
	if _, err := out("helm", args...); err != nil {
		return notTried{err}
	}
	if !o.keep {
		defer func() {
			if _, err := out("helm", "uninstall", release, "-n", o.project, "--wait"); err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
		}()
	}
	fmt.Printf("installed as %s in %s; waiting for the model, %s at most\n", release, o.project, o.wait)
	if err := waitReady(o); err != nil {
		return err
	}
	if err := measure(o, result); err != nil {
		return notTried{err}
	}
	key, err := out("kubectl", "get", "secret", models.KeySecret, "-n", o.project, "-o", "go-template={{index .data \"api-key\" | base64decode}}")
	if err != nil {
		return notTried{errors.New("the project has no key for its models")}
	}
	address, stop, err := forward(o.project)
	if err != nil {
		return notTried{err}
	}
	defer stop()
	direct := client{address: address, key: key, model: m.Source.ID}
	if err := direct.checks(m, option.Profile, o.simulate, result.Checks); err != nil {
		// A model that does not answer has failed. One in a cluster that does not answer either has not.
		if _, gone := getPods(o); gone != nil {
			return notTried{errors.Join(err, gone)}
		}
		return err
	}
	if err := through.registered(m.Kind, result.Checks); err != nil {
		if gone := through.answers(); gone != nil {
			return notTried{errors.Join(err, gone)}
		}
		return err
	}
	return nil
}

// out runs a command and returns what it prints. An error never has the arguments of the output in it,
// which may be a key.
func out(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s %s: %v: %s", name, args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

type pods struct {
	Items []struct {
		Metadata struct {
			Name              string     `json:"name"`
			DeletionTimestamp *time.Time `json:"deletionTimestamp"`
		} `json:"metadata"`
		Status struct {
			Conditions []struct {
				Type, Status, Message string
				LastTransitionTime    time.Time
			} `json:"conditions"`
			InitContainerStatuses []containerStatus `json:"initContainerStatuses"`
			ContainerStatuses     []containerStatus `json:"containerStatuses"`
		} `json:"status"`
	} `json:"items"`
}

type containerStatus struct {
	Name  string `json:"name"`
	State struct {
		Waiting    *struct{ Reason, Message string } `json:"waiting"`
		Running    *struct{ StartedAt time.Time }    `json:"running"`
		Terminated *termination                      `json:"terminated"`
	} `json:"state"`
	LastState struct {
		Terminated *termination `json:"terminated"`
	} `json:"lastState"`
	RestartCount int `json:"restartCount"`
}

type termination struct {
	ExitCode        int
	Reason, Message string
}

func getPods(o options) (*pods, error) {
	text, err := out("kubectl", "get", "pods", "-n", o.project, "-l", "app.kubernetes.io/instance="+release, "-o", "json")
	if err != nil {
		return nil, err
	}
	p := &pods{}
	return p, json.Unmarshal([]byte(text), p)
}

// waitReady waits for the app's pod, and ends early where the model cannot start: the chart's check has
// refused it, or vLLM has ended three times. What keeps vLLM from starting at all is notTried.
func waitReady(o options) error {
	var why error = notTried{errors.New("there is no pod")}
	for end := time.Now().Add(o.wait); time.Now().Before(end); time.Sleep(pause) {
		p, err := getPods(o)
		if err != nil {
			why = notTried{err}
			continue
		}
		ready, over, now := p.state()
		if now != nil {
			why = now
		}
		if over {
			return why
		}
		if !ready {
			continue
		}
		// Right after an upgrade the pod of before is still there, and ready.
		if ready, err = rolledOut(o); err != nil {
			why = notTried{err}
		} else if ready {
			return nil
		}
	}
	err := fmt.Errorf("not ready after %s: %w", o.wait, why)
	var beside notTried
	if errors.As(why, &beside) {
		return notTried{err}
	}
	return err
}

// pause is between two looks at the pods.
var pause = 5 * time.Second

// state says of the app's pods whether one is ready, whether waiting longer is of no use, and why not. A pod
// that ends is not the app's any more, but answers for up to its grace period: it is waited for.
func (p *pods) state() (ready, over bool, why error) {
	for _, pod := range p.Items {
		if pod.Metadata.DeletionTimestamp != nil {
			return false, false, notTried{fmt.Errorf("the pod %s of before still ends", pod.Metadata.Name)}
		}
	}
	for _, pod := range p.Items {
		if len(pod.Status.Conditions) == 0 {
			// Where a quota refuses the claim of its GPU, only the pod's events say so.
			why = notTried{fmt.Errorf("the pod %s waits, and its events say why: a quota may refuse its GPU", pod.Metadata.Name)}
		}
		for _, c := range pod.Status.Conditions {
			if c.Type == "Ready" && c.Status == "True" {
				return true, false, nil
			}
			if c.Type == "PodScheduled" && c.Status == "False" {
				why = notTried{errors.New("no node takes the pod: " + c.Message)}
			}
		}
		for _, c := range append(pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses...) {
			// The check and vLLM speak of the model. The download, or an image that does not come, is the site's.
			said := func(format string, args ...interface{}) error {
				err := fmt.Errorf(format, args...)
				if c.Name == "download" {
					return notTried{err}
				}
				return err
			}
			for _, t := range []*termination{c.State.Terminated, c.LastState.Terminated} {
				if t == nil || t.ExitCode == 0 {
					continue
				}
				why = said("%s", strings.TrimSpace(fmt.Sprintf("the container %s ended with %d %s %s", c.Name, t.ExitCode, t.Reason, t.Message)))
				if c.Name == "check" || c.RestartCount >= 3 {
					return false, true, why
				}
			}
			if w := c.State.Waiting; w != nil && w.Message != "" && c.State.Terminated == nil && c.LastState.Terminated == nil {
				why = notTried{fmt.Errorf("the container %s waits: %s %s", c.Name, w.Reason, w.Message)}
			}
			if c.State.Running != nil {
				why = said("the container %s is at work", c.Name)
			}
		}
	}
	return false, false, why
}

// rolledOut says whether the pod that is ready is of the app as it was installed last.
func rolledOut(o options) (bool, error) {
	text, err := out("kubectl", "get", "deployment", release, "-n", o.project, "-o", "json")
	if err != nil {
		return false, err
	}
	var d struct {
		Metadata struct{ Generation int }
		Status   struct{ ObservedGeneration, Replicas, UpdatedReplicas, ReadyReplicas int }
	}
	if err := json.Unmarshal([]byte(text), &d); err != nil {
		return false, err
	}
	s := d.Status
	return s.ObservedGeneration == d.Metadata.Generation && s.Replicas == 1 && s.UpdatedReplicas == 1 && s.ReadyReplicas == 1, nil
}

// measure reads how long vLLM took from its start to the first ready, and what the GPU says of itself.
func measure(o options, result *models.Test) error {
	p, err := getPods(o)
	if err != nil {
		return err
	}
	for _, pod := range p.Items {
		var started, ready time.Time
		for _, c := range pod.Status.ContainerStatuses {
			if c.State.Running != nil {
				started = c.State.Running.StartedAt
			}
		}
		for _, c := range pod.Status.Conditions {
			if c.Type == "Ready" && c.Status == "True" {
				ready = c.LastTransitionTime
			}
		}
		if started.IsZero() || ready.IsZero() {
			continue
		}
		result.StartSeconds = max(1, int(ready.Sub(started).Seconds()))
		if o.simulate {
			result.GPU = "none, simulated"
			return nil
		}
		text, err := out("kubectl", "exec", "-n", o.project, pod.Metadata.Name, "-c", "vllm", "--",
			"nvidia-smi", "--query-gpu=name,driver_version,memory.used", "--format=csv,noheader,nounits")
		if err != nil {
			return err
		}
		return readGPUs(text, result)
	}
	return errors.New("no pod of the app is ready")
}

// readGPUs reads nvidia-smi's lines, one for each GPU of the pod: the most memory of one counts.
func readGPUs(text string, result *models.Test) error {
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		parts := strings.Split(line, ", ")
		if len(parts) != 3 {
			return fmt.Errorf("nvidia-smi says %q", line)
		}
		mib, err := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
		if err != nil {
			return fmt.Errorf("nvidia-smi says %q", line)
		}
		result.GPU, result.Driver = parts[0], parts[1]
		if gb := float64(int(mib*(1<<20)/1e8+0.5)) / 10; gb > result.MemoryGB {
			result.MemoryGB = gb
		}
	}
	return nil
}

// forward reaches the app's Service from here. It comes from the node, which the app's network policy lets in.
func forward(project string) (string, func(), error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	cmd := exec.Command("kubectl", "port-forward", "-n", project, "service/"+release, fmt.Sprintf("%d:8000", port))
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return "", nil, err
	}
	stop := func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }
	address := fmt.Sprintf("http://127.0.0.1:%d", port)
	for i := 0; i < 30; i++ {
		if c, err := net.DialTimeout("tcp", strings.TrimPrefix(address, "http://"), time.Second); err == nil {
			c.Close()
			return address, stop, nil
		}
		time.Sleep(time.Second)
	}
	stop()
	return "", nil, errors.New("kubectl port-forward does not answer")
}

type client struct{ address, key, model string }

type body = map[string]interface{}

// answers says whether the gateway takes calls with the key.
func (c client) answers() error {
	req, err := http.NewRequest(http.MethodGet, c.address+"/v1/models", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	resp, err := (&http.Client{Timeout: time.Minute}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("/v1/models answers %d", resp.StatusCode)
	}
	return nil
}

// post sends the request, and returns the answer with its status.
func (c client) post(path string, b body) (int, []byte, error) {
	b["model"] = c.model
	data, err := json.Marshal(b)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequest(http.MethodPost, c.address+path, bytes.NewReader(data))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.key)
	resp, err := (&http.Client{Timeout: 20 * time.Minute}).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	return resp.StatusCode, answer, err
}

type answer struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content string `json:"content"`
			// vLLM's name for it, and the one it had before.
			Reasoning        string `json:"reasoning"`
			ReasoningContent string `json:"reasoning_content"`
			ToolCalls        []struct {
				Function struct{ Name, Arguments string } `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
	Data []struct {
		Embedding []float64 `json:"embedding"`
	} `json:"data"`
}

func (c client) ask(path string, b body) (*answer, error) {
	status, data, err := c.post(path, b)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("%s answers %d: %.300s", path, status, data)
	}
	a := &answer{}
	if err := json.Unmarshal(data, a); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if strings.HasSuffix(path, "/chat/completions") && len(a.Choices) == 0 {
		return nil, fmt.Errorf("%s answers without a choice", path)
	}
	return a, nil
}

func user(text string) []body { return []body{{"role": "user", "content": text}} }

// checks fills in the checks of the model, and returns what failed.
func (c client) checks(m *models.Model, p *models.Profile, simulate bool, checks map[string]string) error {
	args := strings.Join(m.Args(p), " ")
	steps := map[string]func() error{}
	order := []string{"embedding"}
	if m.Kind == "embedding" {
		steps["embedding"] = func() error { return c.embed("What is the capital of Korea?") }
	} else {
		order = []string{"chat", "reasoning", "tools"}
		steps["chat"] = func() error { return c.chat(simulate) }
		checks["reasoning"], checks["tools"] = models.CheckNotApplicable, models.CheckNotApplicable
		if strings.Contains(args, "--reasoning-parser") {
			steps["reasoning"] = func() error { return c.reasoning(simulate) }
		}
		if strings.Contains(args, "--tool-call-parser") {
			steps["tools"] = func() error { return c.tools(simulate) }
		}
	}
	order = append(order, "max-length")
	steps["max-length"] = func() error { return c.longest(m.Kind, p.Values.MaxModelLen) }
	var bad []error
	for _, name := range order {
		if steps[name] == nil {
			continue
		}
		start := time.Now()
		err := steps[name]()
		checks[name] = models.CheckPassed
		if err != nil {
			checks[name] = models.CheckFailed
			bad = append(bad, fmt.Errorf("%s: %w", name, err))
		}
		fmt.Printf("%s: %s in %.1f s\n", name, checks[name], time.Since(start).Seconds())
	}
	return errors.Join(bad...)
}

// chat asks what a model that works knows. A small random one, of a simulation, has only to answer.
func (c client) chat(simulate bool) error {
	limit := 4096
	if simulate {
		limit = 32
	}
	a, err := c.ask("/v1/chat/completions", body{"messages": user("What is the capital of Korea? Answer with the city's name in English."), "max_tokens": limit, "temperature": 0})
	if err != nil {
		return err
	}
	if simulate {
		if a.Usage.CompletionTokens == 0 {
			return errors.New("the answer has no tokens")
		}
		return nil
	}
	if text := a.Choices[0].Message.Content; !strings.Contains(strings.ToLower(text), "seoul") {
		return fmt.Errorf("the capital of Korea is %.200q", text)
	}
	return nil
}

func (c client) reasoning(simulate bool) error {
	limit := 8192
	if simulate {
		limit = 32
	}
	a, err := c.ask("/v1/chat/completions", body{"messages": user("Is 9.11 larger than 9.9? Think it through, then answer yes or no."), "max_tokens": limit, "temperature": 0})
	if err != nil || simulate {
		return err
	}
	message := a.Choices[0].Message
	if message.Reasoning+message.ReasoningContent == "" {
		return errors.New("the answer has no reasoning apart from it")
	}
	if message.Content == "" || strings.Contains(message.Content, "</think>") || strings.Contains(message.Content, "<|channel|>") {
		return fmt.Errorf("the answer is %.200q", message.Content)
	}
	return nil
}

// tools asks for a call. A simulation names the tool, and its parameters as strict: vLLM then holds even a
// random model to their form, which it does not without strict.
func (c client) tools(simulate bool) error {
	const name = "get_weather"
	function := body{"name": name, "description": "The weather of a city now.",
		"parameters": body{"type": "object", "properties": body{"city": body{"type": "string", "enum": []string{"Seoul", "Busan"}}}, "required": []string{"city"}, "additionalProperties": false}}
	b := body{"messages": user("What is the weather in Seoul now? Use the tool."), "max_tokens": 4096, "temperature": 0, "tool_choice": "auto",
		"tools": []body{{"type": "function", "function": function}}}
	if simulate {
		b["tool_choice"] = body{"type": "function", "function": body{"name": name}}
		b["max_tokens"] = 256
		function["strict"] = true
	}
	a, err := c.ask("/v1/chat/completions", b)
	if err != nil {
		return err
	}
	calls := a.Choices[0].Message.ToolCalls
	if len(calls) == 0 {
		return fmt.Errorf("there is no call, but %.200q", a.Choices[0].Message.Content)
	}
	var arguments struct {
		City string `json:"city"`
	}
	// The form lets spaces in, and a random model may write them up to the limit: the call is cut there.
	if simulate && a.Choices[0].FinishReason == "length" && calls[0].Function.Name == name {
		return nil
	}
	if err := json.Unmarshal([]byte(calls[0].Function.Arguments), &arguments); err != nil {
		return fmt.Errorf("the call's arguments are %.200q: %w", calls[0].Function.Arguments, err)
	}
	if calls[0].Function.Name != name || !simulate && arguments.City != "Seoul" {
		return fmt.Errorf("the call is %s of %q", calls[0].Function.Name, arguments.City)
	}
	return nil
}

func (c client) embed(text string) error {
	a, err := c.ask("/v1/embeddings", body{"input": text})
	if err != nil {
		return err
	}
	if len(a.Data) != 1 || len(a.Data[0].Embedding) < 32 {
		return errors.New("the answer has no vector")
	}
	return nil
}

// longest sends a request of nearly as many tokens as the profile allows, which has to be answered, and one
// of more, which has to be refused as wrong: another answer is a server out of memory, or gone.
func (c client) longest(kind string, limit int) error {
	const word, room = " seoul", 64
	per, err := c.count(strings.Repeat(word, 1000))
	if err != nil {
		return err
	}
	text := func(tokens int) string { return strings.Repeat(word, tokens*1000/per) }
	ask := func(tokens int) (int, []byte, error) {
		if kind == "embedding" {
			return c.post("/v1/embeddings", body{"input": text(tokens)})
		}
		return c.post("/v1/chat/completions", body{"messages": user(text(tokens)), "max_tokens": 16})
	}
	// A chat's own words take some tokens: 200 are enough for the templates of today.
	status, data, err := ask(limit - room - 200)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return fmt.Errorf("a request of nearly %d tokens gets %d: %.300s", limit, status, data)
	}
	a := &answer{}
	if err := json.Unmarshal(data, a); err != nil {
		return err
	}
	if a.Usage.PromptTokens < limit*9/10 {
		return fmt.Errorf("the request had %d tokens, and not nearly %d", a.Usage.PromptTokens, limit)
	}
	if status, data, err = ask(limit + room); err != nil {
		return err
	}
	if status != http.StatusBadRequest {
		return fmt.Errorf("a request of over %d tokens gets %d: %.300s", limit, status, data)
	}
	return nil
}

// count asks vLLM how many tokens a text has.
func (c client) count(text string) (int, error) {
	status, data, err := c.post("/tokenize", body{"prompt": text, "add_special_tokens": false})
	if err != nil {
		return 0, err
	}
	var a struct{ Count int }
	if status != http.StatusOK || json.Unmarshal(data, &a) != nil || a.Count == 0 {
		return 0, fmt.Errorf("/tokenize answers %d: %.200s", status, data)
	}
	return a.Count, nil
}

// registered waits for the gateway to have the model, six minutes at most, and calls it there. LiteLLM keeps
// the address of a Service for five: where the app was there before, its calls go to the old one until then.
func (c client) registered(kind string, checks map[string]string) error {
	var err error
	for end := time.Now().Add(6 * time.Minute); time.Now().Before(end); time.Sleep(5 * time.Second) {
		if kind == "embedding" {
			err = c.embed("What is the capital of Korea?")
		} else {
			_, err = c.ask("/v1/chat/completions", body{"messages": user("Hello"), "max_tokens": 16})
		}
		if err == nil {
			checks["gateway"] = models.CheckPassed
			fmt.Println("gateway: passed")
			return nil
		}
	}
	checks["gateway"] = models.CheckFailed
	return fmt.Errorf("through the gateway: %w", err)
}
