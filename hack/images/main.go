// images writes release/catalog-images.yaml, the images of the catalog's charts at their own
// registries (make images).
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/petasus-ai/kaas-app-catalog/internal/catalog"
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
	data, err := list.Marshal()
	if err != nil {
		fail(err)
	}
	if err := os.WriteFile(filepath.Join(root, "release", "catalog-images.yaml"), data, 0o644); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
