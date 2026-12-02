// package-charts packages every chart of a directory into another, as the image carries them
// (the Dockerfile): package-charts <charts> <out>.
package main

import (
	"fmt"
	"os"
	"sort"

	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: package-charts <charts> <out>")
		os.Exit(2)
	}
	all, err := charts.LoadAll(os.Args[1])
	if err != nil {
		fail(err)
	}
	if err := os.MkdirAll(os.Args[2], 0o755); err != nil {
		fail(err)
	}
	names := make([]string, 0, len(all))
	for name := range all {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if found := charts.Bitnami(all[name]); len(found) > 0 {
			fail(fmt.Errorf("%s holds Bitnami's: %v", name, found))
		}
		file, err := charts.Package(all[name], os.Args[2])
		if err != nil {
			fail(err)
		}
		fmt.Println(file)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
