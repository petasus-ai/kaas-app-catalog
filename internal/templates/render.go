package templates

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"text/template"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/yaml"
)

// The renders below follow the console's stack controller closely enough for the catalog's
// checks (test/catalog) and image list (hack/images) to render a template's tasks without a
// cluster: Go templates over .Values (the parameters) and .Outputs (<task>.<output>), with the
// functions it allows (pkg/utils/stacktemplate/template.go), each string of a Helm task's values
// and of a manifest's objects on its own, and a string that is one reference alone keeping the referenced value's type.

// Task is a task of a template, as its spec has it.
type Task struct {
	Name      string
	DependsOn []string
	// Helm is set for a Helm task: the app, version, project, release name and values.
	Helm *HelmTask
	// Manifest is set for a manifest task: the project and the manifest's text.
	Manifest *ManifestTask
	Outputs  []Output
}

type HelmTask struct {
	App, Version, Project, ReleaseName, Values string
}

type ManifestTask struct {
	Project, Manifest string
}

// Output is a task's output read from an object (fromResource).
type Output struct {
	Name                                    string
	APIVersion, Kind, Namespace, ObjectName string
	JSONPath                                string
}

// Tasks reads the template's tasks, in an order where each comes after those it depends on.
func Tasks(obj *unstructured.Unstructured) ([]Task, error) {
	raw, _, _ := unstructured.NestedSlice(obj.Object, "spec", "tasks")
	byName := map[string]Task{}
	var names []string
	for _, r := range raw {
		m, _ := r.(map[string]interface{})
		t := Task{}
		t.Name, _, _ = unstructured.NestedString(m, "name")
		t.DependsOn, _, _ = unstructured.NestedStringSlice(m, "dependsOn")
		if h, ok := m["helm"].(map[string]interface{}); ok {
			t.Helm = &HelmTask{}
			t.Helm.App, _, _ = unstructured.NestedString(h, "app")
			t.Helm.Version, _, _ = unstructured.NestedString(h, "version")
			t.Helm.Project, _, _ = unstructured.NestedString(h, "project")
			t.Helm.ReleaseName, _, _ = unstructured.NestedString(h, "releaseName")
			t.Helm.Values, _, _ = unstructured.NestedString(h, "values")
		}
		if mf, ok := m["manifest"].(map[string]interface{}); ok {
			t.Manifest = &ManifestTask{}
			t.Manifest.Project, _, _ = unstructured.NestedString(mf, "project")
			t.Manifest.Manifest, _, _ = unstructured.NestedString(mf, "manifest")
		}
		outs, _, _ := unstructured.NestedSlice(m, "outputs")
		for _, o := range outs {
			om, _ := o.(map[string]interface{})
			out := Output{}
			out.Name, _, _ = unstructured.NestedString(om, "name")
			out.APIVersion, _, _ = unstructured.NestedString(om, "fromResource", "apiVersion")
			out.Kind, _, _ = unstructured.NestedString(om, "fromResource", "kind")
			out.Namespace, _, _ = unstructured.NestedString(om, "fromResource", "namespace")
			out.ObjectName, _, _ = unstructured.NestedString(om, "fromResource", "name")
			out.JSONPath, _, _ = unstructured.NestedString(om, "fromResource", "jsonPath")
			t.Outputs = append(t.Outputs, out)
		}
		if _, dup := byName[t.Name]; dup {
			return nil, fmt.Errorf("two tasks are named %s", t.Name)
		}
		byName[t.Name] = t
		names = append(names, t.Name)
	}
	var ordered []Task
	state := map[string]int{}
	var visit func(string) error
	visit = func(n string) error {
		switch state[n] {
		case 1:
			return fmt.Errorf("the tasks depend on each other in a cycle through %s", n)
		case 2:
			return nil
		}
		t, ok := byName[n]
		if !ok {
			return fmt.Errorf("a task depends on %s, which there is not", n)
		}
		state[n] = 1
		for _, d := range t.DependsOn {
			if err := visit(d); err != nil {
				return err
			}
		}
		state[n] = 2
		ordered = append(ordered, t)
		return nil
	}
	for _, n := range names {
		if err := visit(n); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}

// Upstream is the set of tasks t depends on, directly or not.
func Upstream(tasks []Task, t Task) map[string]bool {
	byName := map[string]Task{}
	for _, x := range tasks {
		byName[x.Name] = x
	}
	seen := map[string]bool{}
	var walk func(string)
	walk = func(n string) {
		for _, d := range byName[n].DependsOn {
			if !seen[d] {
				seen[d] = true
				walk(d)
			}
		}
	}
	walk(t.Name)
	return seen
}

// Data is what a task's templates see.
type Data struct {
	Values  map[string]interface{}
	Outputs map[string]map[string]interface{}
}

var funcs = template.FuncMap{
	"quote": func(v interface{}) string { return strconv.Quote(fmt.Sprint(v)) },
	"toJson": func(v interface{}) (string, error) {
		b, err := json.Marshal(v)
		return string(b), err
	},
}

// single matches a string that is one reference alone.
var single = regexp.MustCompile(`^\{\{-?\s*(\.Values\.([A-Za-z][A-Za-z0-9]*)|\.Outputs\.([A-Za-z0-9]+)\.([A-Za-z][A-Za-z0-9]*)|index \.Outputs "([^"]+)" "([^"]+)")\s*-?\}\}$`)

// RenderString renders one string.
func RenderString(s string, d Data) (interface{}, error) {
	if m := single.FindStringSubmatch(s); m != nil {
		switch {
		case m[2] != "":
			v, ok := d.Values[m[2]]
			if !ok {
				return nil, fmt.Errorf("%s: no parameter %s", s, m[2])
			}
			return v, nil
		case m[3] != "":
			return output(d, m[3], m[4], s)
		default:
			return output(d, m[5], m[6], s)
		}
	}
	if !strings.Contains(s, "{{") {
		return s, nil
	}
	tpl, err := template.New("").Option("missingkey=error").Funcs(funcs).Parse(s)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	if err := tpl.Execute(&b, d); err != nil {
		return nil, err
	}
	return b.String(), nil
}

func output(d Data, task, name, s string) (interface{}, error) {
	v, ok := d.Outputs[task][name]
	if !ok {
		return nil, fmt.Errorf("%s: no output %s of a task it depends on (%s)", s, name, task)
	}
	return v, nil
}

// RenderValues renders a Helm task's values: each string on its own.
func RenderValues(values string, d Data) (map[string]interface{}, error) {
	out := map[string]interface{}{}
	if err := yaml.Unmarshal([]byte(values), &out); err != nil {
		return nil, err
	}
	var firstErr error
	rendered := walkAny(out, func(s string) interface{} {
		v, err := RenderString(s, d)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		return v
	})
	if firstErr != nil {
		return nil, firstErr
	}
	return rendered.(map[string]interface{}), nil
}

// RenderManifest renders a manifest task's text: its documents are parsed first, and then each
// string of each on its own, as the stack controller does. So a template stands inside a string: a
// block ({{ if }}, {{ range }}) around lines of YAML does not parse, there as here, and what a
// parameter turns on or off is a chart's to do.
func RenderManifest(manifest string, d Data) (string, error) {
	var out strings.Builder
	reader := utilyaml.NewYAMLReader(bufio.NewReader(strings.NewReader(manifest)))
	for {
		doc, err := reader.Read()
		if err == io.EOF {
			return out.String(), nil
		}
		if err != nil {
			return "", err
		}
		obj, err := RenderValues(string(doc), d)
		if err != nil {
			return "", err
		}
		if len(obj) == 0 {
			continue
		}
		data, err := yaml.Marshal(obj)
		if err != nil {
			return "", err
		}
		out.WriteString("---\n")
		out.Write(data)
	}
}

func walkAny(node interface{}, f func(string) interface{}) interface{} {
	switch n := node.(type) {
	case string:
		return f(n)
	case map[string]interface{}:
		for k, v := range n {
			n[k] = walkAny(v, f)
		}
		return n
	case []interface{}:
		for i := range n {
			n[i] = walkAny(n[i], f)
		}
		return n
	}
	return node
}

// Parameters are the template's parameter values: each default, then the samples given.
func Parameters(obj *unstructured.Unstructured, samples map[string]interface{}) (map[string]interface{}, error) {
	out := map[string]interface{}{}
	params, _, _ := unstructured.NestedSlice(obj.Object, "spec", "parameters")
	for _, p := range params {
		m, _ := p.(map[string]interface{})
		name, _ := m["name"].(string)
		if v, ok := samples[name]; ok {
			out[name] = v
		} else if v, ok := m["default"]; ok {
			out[name] = v
		} else if req, _ := m["required"].(bool); req {
			return nil, fmt.Errorf("the parameter %s is required, has no default and no sample", name)
		} else {
			// The stack controller gives a parameter left out its type's zero value.
			switch m["type"] {
			case "integer":
				out[name] = int64(0)
			case "boolean":
				out[name] = false
			default:
				out[name] = ""
			}
		}
	}
	return out, nil
}
