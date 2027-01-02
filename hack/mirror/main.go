// mirror copies the catalog's images of Docker Hub to quay.io/petasus-ai/catalog, those that
// release/docker-hub-images.yaml lets it, so that a cluster does not run into Docker Hub's limit of
// pulls. The workflow mirror.yml runs it with the login of quay.io (docker login's).
//
//	mirror [-n]
//	mirror -has <image>
//	mirror -open <image>
//
// An image that is there already stays: a tag never changes. quay.io makes the repository of a first push
// private, so mirror makes it public, with the OAuth token in QUAY_API_TOKEN, and checks that the image
// can be pulled without a login, as a cluster does. -n only lists what is missing.
//
// -has and -open are for an image that the catalog makes itself and another tool pushes
// (.github/workflows/litellm.yml and image.yml): -has prints whether it can be pulled without a login, true or false,
// and -open makes its repository public in the same way.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/petasus-ai/kaas-catalog/internal/catalog"
	"github.com/petasus-ai/kaas-catalog/internal/dockerhub"
)

func main() {
	list := flag.Bool("n", false, "only list the copies that are missing")
	has := flag.String("has", "", "only say whether this `image` can be pulled without a login")
	public := flag.String("open", "", "only make this `image` public")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var err error
	switch {
	case *has != "":
		var there bool
		if there, err = dockerhub.Exists(ctx, *has, remote.WithAuth(authn.Anonymous)); err == nil {
			fmt.Println(there)
		}
	case *public != "":
		err = open(ctx, quay(), *public)
	default:
		err = run(ctx, *list)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, listOnly bool) error {
	c, err := catalog.Load(".")
	if err != nil {
		return err
	}
	images, err := c.ImageList("")
	if err != nil {
		return err
	}
	hub, err := dockerhub.Load(".")
	if err != nil {
		return err
	}
	var all []string
	for _, l := range images.Images {
		all = append(all, l...)
	}
	copies, err := hub.Copies(all)
	if err != nil {
		return err
	}

	login := remote.WithAuthFromKeychain(authn.DefaultKeychain)
	failed := each(copies, func(c dockerhub.Copy) error {
		public, err := dockerhub.Exists(ctx, c.To, remote.WithAuth(authn.Anonymous))
		if err != nil || public {
			return err
		}
		there, err := dockerhub.Exists(ctx, c.To, login)
		if err != nil {
			return err
		}
		switch {
		case listOnly && there:
			return fmt.Errorf("private")
		case listOnly:
			return fmt.Errorf("missing")
		case !there:
			start := time.Now()
			if err := c.Run(ctx); err != nil {
				return err
			}
			fmt.Printf("copied %s in %s\n", c.To, time.Since(start).Round(time.Second))
		}
		return open(ctx, quay(), c.To)
	})
	if failed > 0 {
		return fmt.Errorf("%d of %d images are not public at %s; run it again to go on", failed, len(copies), dockerhub.Home)
	}
	fmt.Printf("all %d images are there and public\n", len(copies))
	return nil
}

func quay() dockerhub.Quay {
	return dockerhub.Quay{API: "https://quay.io/api/v1", Token: os.Getenv("QUAY_API_TOKEN")}
}

// open makes the image's repository public, unless it is, and waits until the image can be pulled
// without a login.
func open(ctx context.Context, quay dockerhub.Quay, image string) error {
	anyone := remote.WithAuth(authn.Anonymous)
	if public, err := dockerhub.Exists(ctx, image, anyone); err != nil || public {
		return err
	}
	if quay.Token == "" {
		return fmt.Errorf("its repository is private: set QUAY_API_TOKEN, or make it public at quay.io")
	}
	if err := quay.Open(ctx, image); err != nil {
		return err
	}
	for range 10 {
		if public, err := dockerhub.Exists(ctx, image, anyone); err != nil || public {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return fmt.Errorf("still cannot be pulled without a login after its repository was made public")
}

// each runs do for each copy, four at a time, prints the errors and counts them.
func each(copies []dockerhub.Copy, do func(dockerhub.Copy) error) int {
	var wg sync.WaitGroup
	var mu sync.Mutex
	failed := 0
	slots := make(chan struct{}, 4)
	for _, c := range copies {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			if err := do(c); err != nil {
				mu.Lock()
				failed++
				mu.Unlock()
				fmt.Fprintf(os.Stderr, "%s: %v\n", c.To, err)
			}
		}()
	}
	wg.Wait()
	return failed
}
