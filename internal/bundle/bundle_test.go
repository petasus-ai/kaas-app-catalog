package bundle

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
)

func mirrored(image, digest, level string, gpu bool) charts.MirrorImage {
	return charts.MirrorImage{Image: image, Digest: digest, Need: charts.Need{Level: level, GPU: gpu}}
}

func TestChanged(t *testing.T) {
	before := &charts.MirrorList{Images: []charts.MirrorImage{
		mirrored("quay.io/a/same:1", "sha256:1", "minimal", false),
		mirrored("quay.io/a/moved:1", "sha256:1", "minimal", false),
		mirrored("quay.io/a/full:1", "sha256:1", "full", false),
	}}
	now := &charts.MirrorList{
		Images: []charts.MirrorImage{
			mirrored("quay.io/a/same:1", "sha256:1", "minimal", false),
			mirrored("quay.io/a/moved:1", "sha256:2", "minimal", false),
			mirrored("quay.io/a/new:1", "sha256:3", "standard", false),
			mirrored("quay.io/a/new:1", "sha256:3", "minimal", true),
			mirrored("quay.io/a/gpu:1", "sha256:4", "minimal", true),
			mirrored("quay.io/a/full:1", "sha256:1", "standard", false),
		},
		Kept: []charts.MirrorImage{mirrored("docker.io/a/kept:1", "sha256:5", "minimal", false)},
	}
	for _, tc := range []struct {
		site Site
		want []string
	}{
		{Site{Level: "standard", Before: before}, []string{"quay.io/a/moved:1", "quay.io/a/new:1", "quay.io/a/full:1"}},
		{Site{Level: "minimal", Before: before}, []string{"quay.io/a/moved:1"}},
		{Site{Level: "minimal", GPU: true, Before: before}, []string{"quay.io/a/moved:1", "quay.io/a/new:1", "quay.io/a/gpu:1"}},
		{Site{Level: "minimal"}, []string{"quay.io/a/same:1", "quay.io/a/moved:1"}},
	} {
		entries, err := Changed(now, tc.site)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range entries {
			got = append(got, e.Image)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%+v: %v, not %v", tc.site, got, tc.want)
		}
	}
	if _, err := Changed(now, Site{Level: "some"}); err == nil {
		t.Error("a level that is none is taken")
	}
	now.Images[0].Digest = ""
	if _, err := Changed(now, Site{Level: "minimal"}); err == nil {
		t.Error("an image without a digest is taken")
	}
	now.Images[0].Rebuilt = true
	entries, err := Changed(now, Site{Level: "minimal"})
	if err != nil || len(entries) != 2 || entries[0] != (Entry{Image: "quay.io/a/same:1"}) {
		t.Errorf("one that is rebuilt: %v, %v", entries, err)
	}
}

// An image that is rebuilt is taken by its tag, and the bundle has the digest that it had then.
func TestABundleSaysWhatWasRebuilt(t *testing.T) {
	net := network{}
	host := net.add(t, "quay.io")
	img, err := random.Image(64, 1)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := name.ParseReference(host+"/a/nightly:1", name.StrictValidation)
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(ref, img, remote.WithTransport(net)); err != nil {
		t.Fatal(err)
	}
	entries := []Entry{{Image: "quay.io/a/nightly:1"}}
	dir := filepath.Join(t.TempDir(), "bundle")
	if err := Write(context.Background(), dir, entries, func(string) {}, remote.WithTransport(net)); err != nil {
		t.Fatal(err)
	}
	list, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := img.Digest()
	if len(list.Images) != 1 || list.Images[0].Digest != want.String() {
		t.Errorf("got %v, want %s", list.Images, want)
	}
}

// network has a registry behind each host, as a site's name has no port.
type network map[string]string

func (n network) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme = "http"
	// The registry of the test says where an upload goes on by its own address.
	if host, ok := n[req.URL.Host]; ok {
		req.URL.Host = host
	}
	return http.DefaultTransport.RoundTrip(req)
}

func (n network) add(t *testing.T, host string) string {
	s := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(s.Close)
	n[host] = strings.TrimPrefix(s.URL, "http://")
	return host
}

// A bundle has the images as they are at their registry, and the site gets them so.
func TestABundleGoesOver(t *testing.T) {
	ctx := context.Background()
	net := network{}
	through := remote.WithTransport(net)
	outside, site := net.add(t, "quay.test"), net.add(t, "harbor.test")
	index, err := random.Index(100, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	image, err := random.Image(100, 2)
	if err != nil {
		t.Fatal(err)
	}
	app, own := outside+"/team/app:1.2.3", outside+"/edgestack/kaas-app-catalog:v9.9.9"
	appRef, _ := name.NewTag(app)
	ownRef, _ := name.NewTag(own)
	if err := remote.WriteIndex(appRef, index, through); err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(ownRef, image, through); err != nil {
		t.Fatal(err)
	}
	appDigest, _ := index.Digest()
	ownDigest, _ := image.Digest()
	entries := []Entry{{Image: app, Digest: appDigest.String()}, {Image: own, Digest: ownDigest.String(), Platform: true}}
	// The tag has moved since: the digest counts.
	if err := remote.Write(appRef, image, through); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(t.TempDir(), "bundle")
	silent := func(string) {}
	if err := Write(ctx, dir, entries, silent, through); err != nil {
		t.Fatal(err)
	}
	if err := Write(ctx, dir, entries, silent, through); err == nil {
		t.Error("a bundle is written over another")
	}
	to := Target{Apps: site + "/kaas-catalog/", Platform: site + "/library/"}
	if err := Load(ctx, dir, Target{Apps: to.Apps}, silent, through); err == nil {
		t.Error("the platform's own image goes nowhere, without a word")
	}
	if err := Load(ctx, dir, to, silent, through); err != nil {
		t.Fatal(err)
	}
	for ref, want := range map[string]string{site + "/kaas-catalog/" + app: appDigest.String(), site + "/library/kaas-app-catalog:v9.9.9": ownDigest.String()} {
		tag, err := name.NewTag(ref)
		if err != nil {
			t.Fatal(err)
		}
		if head, err := remote.Head(tag, through); err != nil || head.Digest.String() != want {
			t.Errorf("%s is %v (%v), not %s", ref, head, err, want)
		}
	}

	// One layer is damaged on the way: nothing is pushed.
	manifests, _ := index.IndexManifest()
	child, _ := index.Image(manifests.Manifests[0].Digest)
	layers, _ := child.Layers()
	hash, _ := layers[0].Digest()
	if err := os.WriteFile(filepath.Join(dir, "images", "blobs", "sha256", hash.Hex), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := net.add(t, "empty.test")
	err = Load(ctx, dir, Target{Apps: empty + "/kaas-catalog/", Platform: empty + "/library/"}, silent, through)
	if err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("a damaged bundle: %v", err)
	}
	if tag, _ := name.NewTag(empty + "/library/kaas-app-catalog:v9.9.9"); tag.Name() != "" {
		if _, err := remote.Head(tag, through); err == nil {
			t.Error("half a bundle was pushed")
		}
	}
}
