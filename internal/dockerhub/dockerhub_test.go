package dockerhub

import (
	"context"
	"io"
	"log"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

func TestCopiesAreThoseTheListAllows(t *testing.T) {
	l := &List{Images: map[string]Image{
		"library/nginx": {Copy: true},
		"library/curl":  {Copy: true, Tags: []string{"8"}},
		"x/ray":         {Copy: true},
		"x/ray:1-gpu":   {Copy: false},
	}}
	got, err := l.Copies([]string{Home + "library/nginx:1", Home + "x/ray:1", Home + "library/nginx:1", "docker.io/x/ray:1-gpu", "ghcr.io/a/b:1"})
	if err != nil {
		t.Fatal(err)
	}
	want := []Copy{
		{Host + "library/curl:8", Home + "library/curl:8"},
		{Host + "library/nginx:1", Home + "library/nginx:1"},
		{Host + "x/ray:1", Home + "x/ray:1"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %v, want %v", got[i], want[i])
		}
	}
	for _, img := range []string{"x/ray:1-gpu", "x/unknown:1", "library/nginx"} {
		if _, err := l.Copies([]string{Home + img}); err == nil {
			t.Errorf("%s: no error", img)
		}
	}
}

// A copy has the two platforms of a cluster, each image with its digest, and not Windows'.
func TestRunCopiesTheLinuxImagesAsTheyAre(t *testing.T) {
	srv := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	ctx := context.Background()

	idx := v1.ImageIndex(empty.Index)
	want := map[string]bool{}
	for _, p := range []v1.Platform{{OS: "linux", Architecture: "amd64"}, {OS: "linux", Architecture: "arm64", Variant: "v8"},
		{OS: "linux", Architecture: "s390x"}, {OS: "windows", Architecture: "amd64"}, {OS: "unknown", Architecture: "unknown"}} {
		img, err := random.Image(64, 2)
		if err != nil {
			t.Fatal(err)
		}
		if wanted(&p) {
			d, _ := img.Digest()
			want[d.String()] = true
		}
		idx = mutate.AppendManifests(idx, mutate.IndexAddendum{Add: img, Descriptor: v1.Descriptor{Platform: &p}})
	}
	c := Copy{From: host + "/library/nats:1", To: host + "/petasus-ai/catalog/library/nats:1"}
	from, _ := name.ParseReference(c.From)
	if err := remote.WriteIndex(from, idx); err != nil {
		t.Fatal(err)
	}
	anyone := remote.WithAuth(authn.Anonymous)
	if there, err := Exists(ctx, c.To, anyone); there || err != nil {
		t.Fatalf("before: there %v, %v", there, err)
	}
	foretold, err := c.Digest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if there, err := Exists(ctx, c.To, anyone); !there || err != nil {
		t.Fatalf("after: there %v, %v", there, err)
	}
	to, _ := name.ParseReference(c.To)
	got, err := remote.Index(to)
	if err != nil {
		t.Fatal(err)
	}
	if d, err := got.Digest(); err != nil || d.String() != foretold {
		t.Errorf("the copy is %s, %v, and was to be %s", d, err, foretold)
	}
	m, err := got.IndexManifest()
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Manifests) != 2 {
		t.Fatalf("%d images, want 2", len(m.Manifests))
	}
	for _, d := range m.Manifests {
		if !want[d.Digest.String()] {
			t.Errorf("%s of %s is not the original's", d.Digest, d.Platform)
		}
	}
}
