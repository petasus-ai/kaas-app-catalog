// icons writes the files of catalog/icons into the charts and the stack templates (internal/icons).
package main

import (
	"fmt"
	"os"

	"github.com/petasus-ai/kaas-app-catalog/internal/icons"
)

func main() {
	files, err := icons.Files(".")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for file, text := range files {
		old, err := os.ReadFile(file)
		if err == nil && string(old) != text {
			err = os.WriteFile(file, []byte(text), 0o644)
			fmt.Println(file)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
