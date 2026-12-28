package level

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEachLevelHoldsTheOnesBeforeIt(t *testing.T) {
	want := map[Level][]Level{
		Minimal:  {Minimal},
		Standard: {Minimal, Standard},
		Full:     {Minimal, Standard, Full},
	}
	for l, held := range want {
		n := 0
		for _, item := range order {
			if l.Holds(item) {
				n++
			}
		}
		for _, item := range held {
			if !l.Holds(item) {
				t.Errorf("%s does not hold %s", l, item)
			}
		}
		if n != len(held) {
			t.Errorf("%s holds %d levels, want %v", l, n, held)
		}
		if l.Holds("") || l.Holds("medium") {
			t.Errorf("%s holds an unknown level", l)
		}
	}
}

func TestParse(t *testing.T) {
	for _, l := range order {
		if got, err := Parse(string(l)); err != nil || got != l {
			t.Errorf("Parse(%q) = %q, %v", l, got, err)
		}
	}
	for _, bad := range []string{"", "medium", "Full"} {
		if _, err := Parse(bad); err == nil || !strings.Contains(err.Error(), "minimal, standard, full") {
			t.Errorf("Parse(%q): %v", bad, err)
		}
	}
}

func TestLoadRefusesWhatItDoesNotKnow(t *testing.T) {
	cases := map[string]string{
		"an unknown level": "charts: {a: medium}",
		"an empty level":   "templates: {a: \"\"}",
		"an unknown key":   "chart: {a: full}",
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "levels.yaml")
			if err := os.WriteFile(file, []byte(doc), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(file); err == nil {
				t.Fatal("loaded")
			}
		})
	}
}

func TestFilter(t *testing.T) {
	f := &Filter{Level: Standard, Levels: &Levels{
		Charts:    map[string]Level{"a": Minimal, "b": Full},
		Templates: map[string]Level{"a": Full},
	}}
	if why, err := f.Chart("a"); why != "" || err != nil {
		t.Errorf("a minimal chart: %q, %v", why, err)
	}
	if why, err := f.Chart("b"); why != "it is of the level full, and the cluster's is standard" || err != nil {
		t.Errorf("a full chart: %q, %v", why, err)
	}
	if why, err := f.Template("a"); why == "" || err != nil {
		t.Errorf("a full template: %q, %v", why, err)
	}
	if _, err := f.Template("b"); err == nil {
		t.Error("no error for a template without a level")
	}
	var all *Filter
	if why, err := all.Chart("b"); why != "" || err != nil {
		t.Errorf("without a filter: %q, %v", why, err)
	}
}
