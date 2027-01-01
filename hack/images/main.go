// images writes release/catalog-images.yaml, the images of the catalog's charts at their own
// registries; release/image-digests.yaml, the digest of each; and the add-on chart's images.yaml,
// those a site mirrors (make images).
//
//	images [<root>]
//	images -verify [<root>]
//
// It asks a registry only for the digest of an image that is new here. A copy of one of Docker Hub's that is not
// made yet gets the digest it will have (mirror.yml makes it once the branch is pushed). The image that
// images/litellm makes may not be there yet: images then says so, and has to run again after that. -verify writes nothing, and asks the registries whether each tag still has its digest
// (make verify-digests).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/petasus-ai/kaas-app-catalog/internal/catalog"
	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
	"github.com/petasus-ai/kaas-app-catalog/internal/digests"
	"github.com/petasus-ai/kaas-app-catalog/internal/dockerhub"
)

func main() {
	verify := flag.Bool("verify", false, "only check that each tag still has its digest")
	flag.Parse()
	root := "."
	if flag.NArg() > 0 {
		root = flag.Arg(0)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, root, *verify); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// lookup is digests.Remote, and for a copy that is not there yet the digest it will have.
func lookup(ctx context.Context, image string) (string, error) {
	digest, err := digests.Remote(ctx, image)
	if name, ok := strings.CutPrefix(image, dockerhub.Home); ok && errors.Is(err, digests.ErrNotThere) {
		return dockerhub.Copy{From: dockerhub.Host + name, To: image}.Digest(ctx)
	}
	return digest, err
}

func run(ctx context.Context, root string, verify bool) error {
	c, err := catalog.Load(root)
	if err != nil {
		return err
	}
	list, err := c.ImageList("")
	if err != nil {
		return err
	}
	pinned, rebuilt := c.Rebuilt.Split(list.All())
	if verify {
		if err := errors.Join(c.Digests.Verify(ctx, pinned, digests.Remote), digests.There(ctx, rebuilt, digests.Remote)); err != nil {
			return err
		}
		fmt.Printf("all %d images have their digests, and %d that are rebuilt are there\n", len(pinned), len(rebuilt))
		return nil
	}

	// What was found is written even if another image failed: the next run then asks for that one alone.
	found, later, failed := c.Digests.Fill(ctx, pinned, lookup)
	c.Digests = found
	for _, image := range later {
		fmt.Fprintf(os.Stderr, "%s is not published yet: push the branch, and run make images again once it is\n", image)
	}
	mirror, err := c.MirrorList()
	if err != nil {
		return err
	}
	for file, marshal := range map[string]func() ([]byte, error){
		"release/catalog-images.yaml": list.Marshal,
		digests.File:                  c.Digests.Marshal,
		charts.MirrorFile:             mirror.Marshal,
	} {
		data, err := marshal()
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(file)), data, 0o644); err != nil {
			return err
		}
	}
	return failed
}
