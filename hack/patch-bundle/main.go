// patch-bundle carries a patch to a site without the Internet (docs/maintaining/patches.md).
//
//	patch-bundle make [-before <images.yaml>] [-level standard] [-gpu] [-image <image>@<digest>]... [-n] -out <dir>
//	patch-bundle load -from <dir> -apps <registry/project/> [-platform <registry/project/>] [-http] [-n]
//
// make puts the images that this release of the catalog has, and that images.yaml of the release at the site does
// not, into a directory, by their digests. -image adds one of the platform's own, such as the catalog's. load looks
// the directory through and pushes them to the site's registry, with docker login's login. -n only lists them.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/petasus-ai/kaas-catalog/internal/bundle"
	"github.com/petasus-ai/kaas-catalog/internal/charts"
)

type images []bundle.Entry

func (i *images) String() string { return "" }

func (i *images) Set(value string) error {
	image, digest, ok := strings.Cut(value, "@")
	if !ok {
		return fmt.Errorf("%s has no digest", value)
	}
	*i = append(*i, bundle.Entry{Image: image, Digest: digest, Platform: true})
	return nil
}

// label is the image with its digest, and with its tag alone where it is one that its maker builds again all the time.
func label(e bundle.Entry) string {
	if e.Digest == "" {
		return e.Image
	}
	return e.Image + "@" + e.Digest
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func say(line string) { fmt.Println(line) }

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("patch-bundle make or patch-bundle load")
	}
	flags := flag.NewFlagSet(args[0], flag.ExitOnError)
	list := flags.Bool("n", false, "only list the images")
	switch args[0] {
	case "make":
		before := flags.String("before", "", "images.yaml of the chart petasus-kaas-catalog at the site; without it, every image is taken")
		of := flags.String("level", "standard", "the site's level")
		gpu := flags.Bool("gpu", false, "the site has the GPU apps")
		out := flags.String("out", "", "the directory to make")
		var platform images
		flags.Var(&platform, "image", "one of the platform's own images, with its digest; may be given again")
		_ = flags.Parse(args[1:])
		now, err := bundle.ReadMirrorList(filepath.FromSlash(charts.MirrorFile))
		if err != nil {
			return err
		}
		site := bundle.Site{Level: *of, GPU: *gpu}
		if *before != "" {
			if site.Before, err = bundle.ReadMirrorList(*before); err != nil {
				return err
			}
		}
		entries, err := bundle.Changed(now, site)
		if err != nil {
			return err
		}
		entries = append(platform, entries...)
		if *list {
			for _, e := range entries {
				say(label(e))
			}
			return nil
		}
		if *out == "" {
			return fmt.Errorf("-out is missing")
		}
		return bundle.Write(ctx, *out, entries, say, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	case "load":
		from := flags.String("from", "", "the bundle's directory")
		to := bundle.Target{}
		flags.StringVar(&to.Apps, "apps", "", "the add-on's value imageRegistry, such as harbor.example.org/kaas-catalog/")
		flags.StringVar(&to.Platform, "platform", "", "the place of the platform's own images, such as harbor.example.org/library/")
		flags.BoolVar(&to.Insecure, "http", false, "the registry has no TLS")
		_ = flags.Parse(args[1:])
		if *list {
			l, err := bundle.Read(*from)
			if err != nil {
				return err
			}
			for _, e := range l.Images {
				say(label(e))
			}
			return nil
		}
		return bundle.Load(ctx, *from, to, say, remote.WithAuthFromKeychain(authn.DefaultKeychain))
	}
	return fmt.Errorf("patch-bundle has make and load, not %s", args[0])
}
