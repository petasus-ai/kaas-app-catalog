package models

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"sigs.k8s.io/yaml"
)

// APIsDir holds a file for each version of an engine, <engine>-<version>.yaml: which of the gateway's APIs
// each model answers to behind it (hack/models/check-apis.sh, make check-apis).
const APIsDir = "catalog/apis"

// poolingArg runs a model that makes vectors.
const poolingArg = "--runner=pooling"

// APIChecks is such a file. Gateway is the tag of LiteLLM's image.
type APIChecks struct {
	Engine  string     `json:"engine"`
	Version string     `json:"version"`
	Gateway string     `json:"gateway"`
	Date    string     `json:"date"`
	Checks  []APICheck `json:"checks"`
}

// APIRequest is a model with the arguments of its first profile, to ask through the gateway. Name and
// Kind are how the gateway knows it.
type APIRequest struct {
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	EngineRequest `json:",inline"`
	// File is the one that CPUEngine reads, "" for the other.
	File string `json:"file,omitempty"`
}

// APICheck is what a model showed. It had random weights, so that is no test of what it answers.
type APICheck struct {
	EngineRequest `json:",inline"`
	APIs          []API `json:"apis"`
}

// API is one of the gateway's APIs.
type API struct {
	Path    string `json:"path"`
	Answers bool   `json:"answers"`
	// Features are those of the API that were tried, by name: stream, tools, json and followUp.
	Features map[string]bool `json:"features,omitempty"`
	// Limits are those of a key that refuse a call over them: requests and tokens of a minute, and the
	// budget of a month.
	Limits map[string]bool `json:"limits,omitempty"`
}

// apiRequest is what the model is asked with, or nil when it has no profile to run.
func (m *Model) apiRequest() *APIRequest {
	for i := range m.Profiles {
		if p := &m.Profiles[i]; p.Unavailable == "" {
			return &APIRequest{Name: m.Name, Kind: m.Kind, EngineRequest: m.engineRequest(p)}
		}
	}
	return nil
}

// APIRequests are the models to ask, each once: the length and the GPUs of a profile change no API.
func APIRequests(all []*Model) []APIRequest {
	var out []APIRequest
	for _, m := range all {
		if r := m.apiRequest(); r != nil {
			out = append(out, *r)
		}
	}
	return out
}

// GatewayImage is the image of LiteLLM in charts/litellm.
func GatewayImage(root string) (string, error) {
	file := filepath.Join(root, "charts", "litellm", "values.yaml")
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	var v struct {
		Image Image `json:"image"`
	}
	if err := yaml.Unmarshal(data, &v); err != nil {
		return "", fmt.Errorf("%s: %w", file, err)
	}
	if v.Image.Repository == "" || v.Image.Tag == "" {
		return "", fmt.Errorf("%s has no image", file)
	}
	return strings.TrimPrefix(v.Image.Registry+"/"+v.Image.Repository+":"+v.Image.Tag, "/"), nil
}

// LoadAPIs reads the checks behind the engine at the version, nil when there are none: a model can be
// offered before them, and the console says that they are missing.
func LoadAPIs(root, engine, version string) (*APIChecks, error) {
	file := filepath.Join(root, filepath.FromSlash(APIsDir), engine+"-"+version+".yaml")
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c := &APIChecks{}
	if err := yaml.UnmarshalStrict(data, c); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if c.Engine != engine || c.Version != version {
		return nil, fmt.Errorf("%s is of %s %s", file, c.Engine, c.Version)
	}
	return c, nil
}

// of is what was found of the model as its file is now, nil when that was not asked.
func (c *APIChecks) of(m *Model) *APICheck {
	want := m.apiRequest()
	if want == nil {
		return nil
	}
	return c.find(want.EngineRequest)
}

// find is what was found of the request, nil when that was not asked.
func (c *APIChecks) find(want EngineRequest) *APICheck {
	if c == nil {
		return nil
	}
	for i := range c.Checks {
		if reflect.DeepEqual(c.Checks[i].EngineRequest, want) {
			return &c.Checks[i]
		}
	}
	return nil
}

// byEngine is what the gateway answers for a model of this kind on this engine, as it was found of another: for a model
// that could not be asked, as it does not run on a processor. Whether it calls tools is its own. nil when none was asked.
func (c *APIChecks) byEngine(m *Model) []API {
	want := m.apiRequest()
	if c == nil || want == nil {
		return nil
	}
	tools := false
	for _, arg := range want.Args {
		tools = tools || strings.HasPrefix(arg, "--tool-call-parser=")
	}
	pooling := slices.Contains(want.Args, poolingArg)
	var best []API
	most := -1
	for _, check := range c.Checks {
		if slices.Contains(check.Args, poolingArg) != pooling {
			continue
		}
		// The one of which most was found.
		found := 0
		for _, api := range check.APIs {
			for _, yes := range api.Features {
				if yes {
					found++
				}
			}
		}
		if found > most {
			most, best = found, check.APIs
		}
	}
	out := make([]API, len(best))
	for i, api := range best {
		api.Features = maps.Clone(api.Features)
		if _, asked := api.Features["tools"]; asked {
			api.Features["tools"] = tools
		}
		out[i] = api
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
