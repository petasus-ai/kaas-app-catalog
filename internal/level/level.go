// Package level reads the catalog's levels (catalog/levels.yaml): how much of the catalog a
// cluster's App Store gets. Each level holds the ones before it: minimal, standard, full.
//
// The levels are in a file of their own, not in the charts and the templates: a released
// version never changes, and an item may move to another level without a new one.
package level

import (
	"fmt"
	"os"
	"strings"

	"sigs.k8s.io/yaml"
)

// Level is how much of the catalog a cluster gets, and the least of them an item is in.
type Level string

const (
	Minimal  Level = "minimal"
	Standard Level = "standard"
	Full     Level = "full"
)

// order lists the levels, each after those it holds.
var order = []Level{Minimal, Standard, Full}

// Parse reads a level's name.
func Parse(name string) (Level, error) {
	if l := Level(name); l.rank() >= 0 {
		return l, nil
	}
	names := make([]string, len(order))
	for i, l := range order {
		names[i] = string(l)
	}
	return "", fmt.Errorf("no level %q: it is one of %s", name, strings.Join(names, ", "))
}

func (l Level) rank() int {
	for i, o := range order {
		if l == o {
			return i
		}
	}
	return -1
}

// Holds says whether a cluster of level l gets an item of level item.
func (l Level) Holds(item Level) bool { return item.rank() >= 0 && item.rank() <= l.rank() }

// Levels is levels.yaml: the level of each item, whatever its version.
type Levels struct {
	// Charts maps a chart's name to its level.
	Charts map[string]Level `json:"charts"`
	// Templates maps a stack template's name (spec.name) to its level.
	Templates map[string]Level `json:"templates"`
}

// Load reads levels.yaml, and refuses a level or a key it does not know.
func Load(path string) (*Levels, error) { return load(path, true) }

// LoadPublished reads a levels.yaml that may be newer than this program. An item of a level that it does not know has none.
func LoadPublished(path string) (*Levels, error) { return load(path, false) }

func load(path string, strict bool) (*Levels, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ls := &Levels{}
	read := yaml.UnmarshalStrict
	if !strict {
		read = yaml.Unmarshal
	}
	if err := read(data, ls); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, items := range []map[string]Level{ls.Charts, ls.Templates} {
		for name, l := range items {
			if _, err := Parse(string(l)); err != nil && !strict {
				delete(items, name)
			} else if err != nil {
				return nil, fmt.Errorf("%s: %s: %w", path, name, err)
			}
		}
	}
	return ls, nil
}

// Filter chooses the items of a cluster's level. A nil Filter chooses every item.
type Filter struct {
	Level  Level
	Levels *Levels
}

// Chart says why the cluster does not get the chart, "" when it does. A chart without a level
// is an error.
func (f *Filter) Chart(name string) (string, error) {
	if f == nil {
		return "", nil
	}
	return f.why("chart", name, f.Levels.Charts)
}

// Template says why the cluster does not get the template of the name, "" when it does. A
// template without a level is an error.
func (f *Filter) Template(name string) (string, error) {
	if f == nil {
		return "", nil
	}
	return f.why("stack template", name, f.Levels.Templates)
}

func (f *Filter) why(kind, name string, items map[string]Level) (string, error) {
	l, ok := items[name]
	if !ok {
		return "", fmt.Errorf("the %s %s has no level in levels.yaml", kind, name)
	}
	if f.Level.Holds(l) {
		return "", nil
	}
	return fmt.Sprintf("it is of the level %s, and the cluster's is %s", l, f.Level), nil
}
