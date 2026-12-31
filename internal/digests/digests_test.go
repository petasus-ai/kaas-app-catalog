package digests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	a = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	b = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// registry answers with b for each image but those that are not there.
func registry(asked *[]string, notThere ...string) Lookup {
	return func(_ context.Context, image string) (string, error) {
		if asked != nil {
			*asked = append(*asked, image)
		}
		for _, n := range notThere {
			if n == image {
				return "", ErrNotThere
			}
		}
		return b, nil
	}
}

func TestFillAsksForNewImagesAlone(t *testing.T) {
	var asked []string
	l := List{"x.io/old:1": a, "x.io/gone:1": a}
	got, later, err := l.Fill(context.Background(), []string{"x.io/new:1", "x.io/old:1", "x.io/fixed:1@" + a}, registry(&asked))
	if err != nil || len(later) != 0 {
		t.Fatal(later, err)
	}
	if want := (List{"x.io/old:1": a, "x.io/new:1": b, "x.io/fixed:1@" + a: a}); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if !reflect.DeepEqual(asked, []string{"x.io/new:1"}) {
		t.Errorf("asked for %v", asked)
	}
}

func TestOnlyOurOwnImagesMayComeLater(t *testing.T) {
	ours, theirs := Own+"litellm:2", "x.io/app:2"
	got, later, err := List{}.Fill(context.Background(), []string{ours, theirs}, registry(nil, ours, theirs))
	if !errors.Is(err, ErrNotThere) || !strings.Contains(err.Error(), theirs) || strings.Contains(err.Error(), ours) {
		t.Errorf("got the error %v", err)
	}
	if len(got) != 0 || !reflect.DeepEqual(later, []string{ours}) {
		t.Errorf("got %v and later %v", got, later)
	}
	if err := (List{}).Verify(context.Background(), []string{ours}, registry(nil)); err == nil {
		t.Error("Verify takes an image without a digest")
	}
}

func TestVerifyFindsATagThatWasMoved(t *testing.T) {
	l := List{"x.io/same:1": b, "x.io/moved:1": a, "x.io/gone:1": b}
	images := []string{"x.io/same:1", "x.io/moved:1", "x.io/gone:1"}
	err := l.Verify(context.Background(), images, registry(nil, "x.io/gone:1"))
	if err == nil || strings.Contains(err.Error(), "same") || !strings.Contains(err.Error(), "x.io/moved:1: the tag was moved") || !strings.Contains(err.Error(), "x.io/gone:1") {
		t.Errorf("got %v", err)
	}
	if err := l.Verify(context.Background(), images[:1], registry(nil)); err != nil {
		t.Error(err)
	}
}

func TestLoadReadsWhatMarshalWrites(t *testing.T) {
	root := t.TempDir()
	if l, err := Load(root); err != nil || l == nil || len(l) != 0 {
		t.Errorf("without a file: %v, %v", l, err)
	}
	path := filepath.Join(root, filepath.FromSlash(File))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	want := List{"x.io/a:1": a}
	data, err := want.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		text string
		ok   bool
	}{{string(data), true}, {"images: {x: latest}", false}} {
		if err := os.WriteFile(path, []byte(c.text), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := Load(root)
		if (err == nil) != c.ok || c.ok && !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v, %v", c.text, got, err)
		}
	}
}

func TestRebuiltImagesAreAskedForAlone(t *testing.T) {
	r := Rebuilt{"x.io/nightly": "why"}
	images := []string{"x.io/nightly:1", "x.io/nightly:1@" + a, "x.io/nightly-not:1", "x.io/nightly"}
	pinned, rebuilt := r.Split(images)
	if !reflect.DeepEqual(rebuilt, images[:1]) || !reflect.DeepEqual(pinned, images[1:]) {
		t.Errorf("got %v and %v", pinned, rebuilt)
	}
	if err := There(context.Background(), rebuilt, registry(nil)); err != nil {
		t.Error(err)
	}
	if err := There(context.Background(), rebuilt, registry(nil, "x.io/nightly:1")); !errors.Is(err, ErrNotThere) {
		t.Errorf("one that is gone: %v", err)
	}
}

func TestLoadRebuiltWantsAReason(t *testing.T) {
	root := t.TempDir()
	if r, err := LoadRebuilt(root); err != nil || len(r) != 0 {
		t.Errorf("without a file: %v, %v", r, err)
	}
	path := filepath.Join(root, filepath.FromSlash(RebuiltFile))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	for text, ok := range map[string]bool{"images: {x.io/a: why}": true, "images: {x.io/a: ''}": false, "others: {}": false} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadRebuilt(root); (err == nil) != ok {
			t.Errorf("%q: %v", text, err)
		}
	}
}
