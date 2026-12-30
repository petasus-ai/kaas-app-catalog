package models

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// Record puts the result of a test into the text of a model file, at the class of the profile, and leaves
// everything else as it is, its comments too. It refuses a result that the file may not have.
func Record(text, intent, class string, result Test) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return "", err
	}
	if len(doc.Content) != 1 {
		return "", fmt.Errorf("it is no model file")
	}
	var found *yaml.Node
	for _, p := range list(value(doc.Content[0], "profiles")) {
		if v := value(p, "intent"); v == nil || v.Value != intent {
			continue
		}
		for _, c := range list(value(value(p, "gpu"), "classes")) {
			var is Class
			if err := c.Decode(&struct {
				DeviceClass *string   `yaml:"deviceClass"`
				Name        *string   `yaml:"name"`
				MemoryGB    *int      `yaml:"memoryGB"`
				Selectors   *[]string `yaml:"selectors"`
			}{&is.DeviceClass, &is.Name, &is.MemoryGB, &is.Selectors}); err != nil {
				return "", err
			}
			if name, _, err := is.is(); err == nil && name == class {
				found = c
			}
		}
	}
	if found == nil {
		return "", fmt.Errorf("it has no profile %s on %s", intent, class)
	}
	if found.Style&yaml.FlowStyle != 0 {
		return "", fmt.Errorf("the class %s is on one line: give each of its keys a line, for the result", class)
	}
	var key, test *yaml.Node
	for i := 0; i+1 < len(found.Content); i += 2 {
		if found.Content[i].Value == "test" {
			key, test = found.Content[i], found.Content[i+1]
		}
	}
	if test == nil {
		return "", fmt.Errorf("the class %s has no test: write test: {status: pending}", class)
	}
	lines := strings.Split(text, "\n")
	by := strings.Repeat(" ", key.Column-1)
	head := lines[key.Line-1][:key.Column-1]
	out := append([]string{}, lines[:key.Line-1]...)
	out = append(out, head+"test:")
	out = append(out, strings.Split(strings.TrimSuffix(indent(marshal(result), by+"  "), "\n"), "\n")...)
	out = append(out, lines[last(test):]...)
	text = strings.Join(out, "\n")
	_, err := Parse([]byte(text))
	return text, err
}

func value(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func list(n *yaml.Node) []*yaml.Node {
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	return n.Content
}

// last is the last line of the node, one-based.
func last(n *yaml.Node) int {
	line := n.Line + strings.Count(n.Value, "\n")
	for _, c := range n.Content {
		line = max(line, last(c))
	}
	return line
}
