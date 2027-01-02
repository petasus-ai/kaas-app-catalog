// publish makes the site that the catalog publishes of itself, for the workflow Publish to put on GitHub Pages
// (docs/architecture/publishing.md):
//
//	publish -out dist/site            the site of this commit, with what the published one has
//	publish -out dist/site -first     the first one, when nothing is published yet
//	publish -check                    whether a published version has another content here
//	publish -verify                   whether all that is published can be read, and is what the signed list says
//	publish -new-key <file>           a new key to sign with, into the file; its public half goes to internal/feed/keys.pem
//
// The key that signs is in the environment, CATALOG_SIGNING_KEY, in PEM.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/petasus-ai/kaas-catalog/internal/feed"
	"github.com/petasus-ai/kaas-catalog/internal/publish"
)

// address is where the catalog is published.
const address = "https://petasus-ai.github.io/kaas-catalog"

const keyEnv = "CATALOG_SIGNING_KEY"

func main() {
	var (
		out    = flag.String("out", "", "the directory to put the site in; it must not be there, or be empty")
		at     = flag.String("address", address, "where the site is published")
		first  = flag.Bool("first", false, "nothing is published yet")
		check  = flag.Bool("check", false, "only look for published versions with another content here")
		verify = flag.Bool("verify", false, "only read what is published")
		newKey = flag.String("new-key", "", "only make a new key, into this file")
	)
	flag.Parse()
	ctx := context.Background()
	var err error
	switch {
	case flag.NArg() > 0:
		err = fmt.Errorf("%s: no such argument", flag.Arg(0))
	case *newKey != "":
		err = makeKey(*newKey)
	case *check:
		err = unchanged(ctx, *at)
	case *verify:
		err = verified(ctx, *at)
	case *out != "":
		err = build(ctx, *out, *at, *first)
	default:
		err = errors.New("say what to do: -out, -check, -verify or -new-key")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func client(at string) (*feed.Client, error) {
	keys, err := feed.Keys()
	if err != nil {
		return nil, err
	}
	return feed.NewClient(at, keys)
}

func build(ctx context.Context, out, at string, first bool) error {
	if there, err := os.ReadDir(out); err == nil && len(there) > 0 {
		return fmt.Errorf("%s is not empty", out)
	}
	key, err := feed.ParsePrivateKey([]byte(os.Getenv(keyEnv)))
	if err != nil {
		return fmt.Errorf("%s: %w", keyEnv, err)
	}
	before, err := client(at)
	if err != nil {
		return err
	}
	commit, when, err := head()
	if err != nil {
		return err
	}
	list, err := before.List(ctx)
	switch {
	case first && err == nil:
		return fmt.Errorf("%s has a catalog already, whose old versions a first one would take away", at)
	case first && !errors.Is(err, feed.ErrNotThere):
		return fmt.Errorf("whether %s has a catalog: %w", at, err)
	case first:
		before = nil
	case errors.Is(err, feed.ErrNotThere):
		return fmt.Errorf("%w: if nothing was ever published, say -first", err)
	case err != nil:
		return err
	case list.Commit != commit && exec.Command("git", "merge-base", "--is-ancestor", commit, list.Commit).Run() == nil:
		// The checks of an older commit may end after those of a newer one.
		fmt.Printf("%.7s is published, which is newer than %.7s\n", list.Commit, commit)
		return output("changed=false")
	}
	b := &publish.Builder{Root: ".", Out: out, Address: at, Commit: commit, CommitTime: when, Now: time.Now(), Key: key, Before: before}
	r, err := b.Build(ctx)
	if err != nil {
		return err
	}
	for _, name := range append(r.Charts, r.Templates...) {
		fmt.Println("new:", name)
	}
	fmt.Printf("%d new charts and %d new templates; the repository has %d versions, the site %.1f MB, its index %.2f MB packed\n",
		len(r.Charts), len(r.Templates), r.Versions, float64(r.Size)/1e6, float64(r.IndexSize)/1e6)
	if r.Size > publish.MaxSite*7/10 {
		fmt.Printf("::warning::The site has %.0f MB, and GitHub Pages takes 1 GB (docs/architecture/publishing.md).\n", float64(r.Size)/1e6)
	}
	if r.IndexSize > publish.MaxIndex*7/10 {
		fmt.Printf("::warning::The index has %.2f MB packed; over 1 MB a console may not keep it (docs/architecture/publishing.md).\n", float64(r.IndexSize)/1e6)
	}
	return output(fmt.Sprintf("changed=%t", r.Changed))
}

// head is the commit that is checked out, and its time.
func head() (string, time.Time, error) {
	text, err := exec.Command("git", "log", "-1", "--format=%H %cI").Output()
	if err != nil {
		return "", time.Time{}, fmt.Errorf("git log: %w", err)
	}
	commit, date, _ := strings.Cut(strings.TrimSpace(string(text)), " ")
	when, err := time.Parse(time.RFC3339, date)
	return commit, when, err
}

// output tells the workflow.
func output(line string) error {
	fmt.Println(line)
	file := os.Getenv("GITHUB_OUTPUT")
	if file == "" {
		return nil
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(f, line); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func unchanged(ctx context.Context, at string) error {
	c, err := client(at)
	if err != nil {
		return err
	}
	err = publish.Unchanged(ctx, ".", c)
	if errors.Is(err, feed.ErrNotThere) {
		// Only the list: a file that the list names and that is not there has an error of its own below.
		if _, lerr := c.List(ctx); errors.Is(lerr, feed.ErrNotThere) {
			fmt.Printf("nothing is published at %s yet\n", at)
			return nil
		}
	}
	return err
}

func verified(ctx context.Context, at string) error {
	c, err := client(at)
	if err != nil {
		return err
	}
	list, err := publish.Verify(ctx, c)
	if err != nil {
		return err
	}
	fmt.Printf("%s is whole: the commit %.7s, of %s, with %d stack templates\n", at, list.Commit, list.GeneratedAt.Format(time.RFC3339), len(list.Templates))
	return nil
}

func makeKey(file string) error {
	public, private, err := feed.NewKey()
	if err != nil {
		return err
	}
	// Never over a key that is there.
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(private); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Printf("%s", public)
	return nil
}
