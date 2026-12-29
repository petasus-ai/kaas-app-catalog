// images writes release/catalog-images.yaml, the images of the catalog's charts at their own
// registries, and the add-on chart's images.yaml, those a site mirrors (make images).
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/petasus-ai/kaas-app-catalog/internal/catalog"
	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
)

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	c, err := catalog.Load(root)
	if err != nil {
		fail(err)
	}
	list, err := c.ImageList("")
	if err != nil {
		fail(err)
	}
	mirror, err := c.MirrorList()
	if err != nil {
		fail(err)
	}
	for file, marshal := range map[string]func() ([]byte, error){
		"release/catalog-images.yaml": list.Marshal,
		charts.MirrorFile:             mirror.Marshal,
	} {
		data, err := marshal()
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(file)), data, 0o644); err != nil {
			fail(err)
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
