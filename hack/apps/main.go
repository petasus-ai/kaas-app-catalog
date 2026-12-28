// apps writes docs/apps.md, the list of the catalog's Helm apps (make apps).
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/petasus-ai/kaas-app-catalog/internal/catalog"
)

func main() {
	c, err := catalog.Load(".")
	if err == nil {
		var text string
		if text, err = c.AppsDoc(); err == nil {
			err = os.WriteFile(filepath.Join("docs", "apps.md"), []byte(text), 0o644)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
