package requires

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The console names the operator that a template waits for.
func TestEveryCRDOfTheTemplatesHasAnOperator(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("../../catalog/templates/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("%d templates, %v", len(files), err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`(?m)^ *`+regexp.QuoteMeta(Annotation)+`: (.*)$`).FindAllStringSubmatch(string(data), -1) {
			for _, crd := range Parse(m[1]).CRDs() {
				if Operator(crd) == crd {
					t.Errorf("%s: %s is in no list of the operators (requires.go)", file, crd)
				}
			}
		}
	}
	if got := Operator("new.example.io"); got != "new.example.io" {
		t.Errorf("one that the catalog does not know: %q", got)
	}
}
