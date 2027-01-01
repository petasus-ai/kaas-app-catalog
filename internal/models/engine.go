package models

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/Masterminds/semver/v3"
	"sigs.k8s.io/yaml"
)

// EnginesDir holds a file for each version of an engine, <engine>-<version>.yaml: what that engine
// itself said of each model and its arguments (hack/models/check-engine.py, make check-engine).
const EnginesDir = "catalog/engines"

// EngineChecks is such a file.
type EngineChecks struct {
	Engine  string        `json:"engine"`
	Version string        `json:"version"`
	Checks  []EngineCheck `json:"checks"`
	Knows   EngineKnows   `json:"knows"`
}

// EngineKnows are the names that the engine has, for the platform's checks of a model that is not in the catalog.
// The file is in the package of each chart with that engine, as EngineFile.
type EngineKnows struct {
	Architectures []string `json:"architectures"`
	// WithoutAdapters are those of Architectures that take no LoRA adapter.
	WithoutAdapters []string `json:"withoutAdapters"`
	// Transformers are the architectures of that library which are not the engine's own. It runs many with it.
	Transformers     []string `json:"transformers"`
	Arguments        []string `json:"arguments"`
	ToolCallParsers  []string `json:"toolCallParsers"`
	ReasoningParsers []string `json:"reasoningParsers"`
}

// EngineFile is a copy of the engine's file in a chart, for ks-apiserver to read in the app's package.
const EngineFile = "files/engine.yaml"

// EngineRequest is a model with the arguments of a profile, to ask the engine of.
type EngineRequest struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
	// Tokenizer is the directory of the model's files with the tokenizer, "" for the first. It is no argument here, as
	// the path before it is another in each place.
	Tokenizer string   `json:"tokenizer,omitempty"`
	Args      []string `json:"args"`
}

// EngineCheck is a request with its answer. The engine has read the model's configuration, tokenizer
// and arguments. It has not loaded the weights, so this is no test of the model.
type EngineCheck struct {
	EngineRequest `json:",inline"`
	// ConfigArchitecture is the first in config.json. Architecture is what the engine makes of it.
	ConfigArchitecture string `json:"configArchitecture"`
	Architecture       string `json:"architecture,omitempty"`
	Supported          bool   `json:"supported"`
	Reason             string `json:"reason,omitempty"`
}

func (m *Model) engineRequest(p *Profile) EngineRequest {
	return EngineRequest{ID: m.Source.ID, Revision: m.Source.Revision, Tokenizer: m.Source.Tokenizer, Args: m.Args(p)}
}

// EngineRequests are what the engine has to be asked for the models: each profile that is not
// unavailable, those with the same arguments once.
func EngineRequests(all []*Model) []EngineRequest {
	var out []EngineRequest
	for _, m := range all {
		for i := range m.Profiles {
			p := &m.Profiles[i]
			if p.Unavailable != "" {
				continue
			}
			r := m.engineRequest(p)
			known := false
			for _, o := range out {
				known = known || reflect.DeepEqual(o, r)
			}
			if !known {
				out = append(out, r)
			}
		}
	}
	return out
}

// FirstModel is the model that a chart runs by its own values, to ask an engine of.
func FirstModel(root, chart string) (EngineRequest, error) {
	data, err := os.ReadFile(filepath.Join(root, "charts", chart, "values.yaml"))
	if err != nil {
		return EngineRequest{}, err
	}
	var values struct {
		Model struct {
			ID       string `json:"id"`
			Revision string `json:"revision"`
		} `json:"model"`
	}
	if err := yaml.Unmarshal(data, &values); err != nil {
		return EngineRequest{}, err
	}
	return EngineRequest{ID: values.Model.ID, Revision: values.Model.Revision, Args: []string{}}, nil
}

// LoadEngine reads the checks of the engine at the version.
func LoadEngine(root, engine, version string) (*EngineChecks, error) {
	file := filepath.Join(root, filepath.FromSlash(EnginesDir), engine+"-"+version+".yaml")
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s is not there: run make check-engine where Docker is", file)
	}
	if err != nil {
		return nil, err
	}
	c := &EngineChecks{}
	if err := yaml.UnmarshalStrict(data, c); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if c.Engine != engine || c.Version != version {
		return nil, fmt.Errorf("%s is of %s %s", file, c.Engine, c.Version)
	}
	return c, nil
}

// Refuses says why the engine cannot run the model as its file wants, or nil. A model the engine
// does not support has no place in the catalog but in a profile marked unavailable.
func (c *EngineChecks) Refuses(m *Model) error {
	var bad []error
	version, err := semver.NewVersion(c.Version)
	if err != nil {
		return err
	}
	for i := range m.Profiles {
		p := &m.Profiles[i]
		if p.Unavailable != "" {
			continue
		}
		where := fmt.Sprintf("%s, profile %s", m.Name, p.Intent)
		if least, err := semver.NewVersion(m.Engines[p.Engine].MinVersion); err != nil || version.LessThan(least) {
			bad = append(bad, fmt.Errorf("%s: it needs %s %s, and the chart has %s", where, p.Engine, m.Engines[p.Engine].MinVersion, c.Version))
			continue
		}
		want := m.engineRequest(p)
		var got *EngineCheck
		for j := range c.Checks {
			if reflect.DeepEqual(c.Checks[j].EngineRequest, want) {
				got = &c.Checks[j]
			}
		}
		switch {
		case got == nil:
			bad = append(bad, fmt.Errorf("%s: %s %s was not asked about %s@%s with %s: run make check-engine where Docker is",
				where, c.Engine, c.Version, want.ID, want.Revision[:12], strings.Join(want.Args, " ")))
		case !got.Supported:
			bad = append(bad, fmt.Errorf("%s: %s %s does not run it: %s", where, c.Engine, c.Version, got.Reason))
		case got.ConfigArchitecture != m.Source.Architecture:
			bad = append(bad, fmt.Errorf("%s: source.architecture is %s, and config.json of that commit has %s", where, m.Source.Architecture, got.ConfigArchitecture))
		}
	}
	return errors.Join(bad...)
}
