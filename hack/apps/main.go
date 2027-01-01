// apps writes docs/apps.md, the list of the catalog's Helm apps (make apps).
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/petasus-ai/kaas-app-catalog/internal/catalog"
	"github.com/petasus-ai/kaas-app-catalog/internal/descriptions"
)

func main() {
	if err := write(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func write() error {
	c, err := catalog.Load(".")
	if err != nil {
		return err
	}
	texts, err := descriptions.Load(filepath.Join("catalog", "descriptions"))
	if err != nil {
		return err
	}
	text, err := c.AppsDoc(texts)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join("docs", "apps.md"), []byte(text), 0o644)
}
