// Package bundle makes and loads the patch bundle of a site without the Internet: the images that a release of the
// catalog has and the one at the site does not, in one directory that a person carries over. The images are taken by
// the digests of release/image-digests.yaml, as images.yaml of the add-on's chart gives them, and pushed at the
// site only when they still have them. One that is rebuilt (release/rebuilt-images.yaml) has the digest of the day.
package bundle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/layout"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"sigs.k8s.io/yaml"

	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
	"github.com/petasus-ai/kaas-app-catalog/internal/level"
)

const (
	// listFile says what is in a bundle, and imageDir has the images, as an OCI image layout.
	listFile = "bundle.yaml"
	imageDir = "images"

	refAnnotation = "org.opencontainers.image.ref.name"
)

// Entry is an image of a bundle.
type Entry struct {
	Image  string `json:"image"`
	Digest string `json:"digest"`
	// Platform: the image is one of the catalog's own, for the site's project library/ and not for the apps'.
	Platform bool `json:"platform,omitempty"`
}

// List is what a bundle has.
type List struct {
	Images []Entry `json:"images"`
}

// Site is what a site has.
type Site struct {
	// Level and GPU are the add-on's values level and gpu.enabled.
	Level string
	GPU   bool
	// Before is images.yaml of the add-on's chart at the site; nil bundles everything.
	Before *charts.MirrorList
}

// Changed are the images the site needs after the upgrade and does not have: those that are new, and those whose tag
// stands for another image now. The images whose licenses let nobody give a copy away are not among them (kept).
func Changed(now *charts.MirrorList, site Site) ([]Entry, error) {
	of, err := level.Parse(site.Level)
	if err != nil {
		return nil, err
	}
	needs := func(m charts.MirrorImage) bool { return of.Holds(level.Level(m.Level)) && (site.GPU || !m.GPU) }
	has := map[string]string{}
	if site.Before != nil {
		for _, m := range site.Before.Images {
			if needs(m) {
				has[m.Image] = m.Digest
			}
		}
	}
	var out []Entry
	added := map[string]bool{}
	for _, m := range now.Images {
		if !needs(m) || added[m.Image] {
			continue
		}
		if m.Digest == "" && !m.Rebuilt {
			return nil, fmt.Errorf("%s has no digest: make images looks it up", m.Image)
		}
		if digest, there := has[m.Image]; there && digest == m.Digest {
			continue
		}
		added[m.Image] = true
		out = append(out, Entry{Image: m.Image, Digest: m.Digest})
	}
	return out, nil
}

// ReadMirrorList reads an images.yaml.
func ReadMirrorList(file string) (*charts.MirrorList, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	list := &charts.MirrorList{}
	if err := yaml.UnmarshalStrict(data, list); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return list, nil
}

// Write gets each image by its digest and puts it into the directory, with every platform it has. Layers that images
// share are there once. An image without a digest is one that its maker builds again all the time: it is taken by its
// tag, and the bundle lists the digest it had.
func Write(ctx context.Context, dir string, entries []Entry, log func(string), options ...remote.Option) error {
	if left, err := os.ReadDir(dir); err == nil && len(left) > 0 {
		return fmt.Errorf("%s is not empty", dir)
	}
	path, err := layout.Write(filepath.Join(dir, imageDir), empty.Index)
	if err != nil {
		return err
	}
	options = append(options, remote.WithContext(ctx))
	entries = append([]Entry(nil), entries...)
	for i, e := range entries {
		ref, err := source(e)
		if err != nil {
			return err
		}
		log(fmt.Sprintf("%d of %d: %s", i+1, len(entries), e.Image))
		desc, err := remote.Get(ref, options...)
		if err != nil {
			return fmt.Errorf("%s: %w", ref, err)
		}
		entries[i].Digest = desc.Digest.String()
		annotate := layout.WithAnnotations(map[string]string{refAnnotation: e.Image})
		if desc.MediaType.IsIndex() {
			var index v1.ImageIndex
			if index, err = desc.ImageIndex(); err == nil {
				err = path.AppendIndex(index, annotate)
			}
		} else {
			var image v1.Image
			if image, err = desc.Image(); err == nil {
				err = path.AppendImage(image, annotate)
			}
		}
		if err != nil {
			return fmt.Errorf("%s: %w", ref, err)
		}
	}
	data, err := yaml.Marshal(List{Images: entries})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, listFile), data, 0o644)
}

// source is where to get the image: by its digest, or by its tag where it has none.
func source(e Entry) (name.Reference, error) {
	tag, err := name.NewTag(e.Image, name.StrictValidation)
	if err != nil || e.Digest == "" {
		return tag, err
	}
	return tag.Digest(e.Digest), nil
}

// Read reads what a bundle has.
func Read(dir string) (*List, error) {
	data, err := os.ReadFile(filepath.Join(dir, listFile))
	if err != nil {
		return nil, err
	}
	list := &List{}
	if err := yaml.UnmarshalStrict(data, list); err != nil {
		return nil, fmt.Errorf("%s: %w", listFile, err)
	}
	return list, nil
}

// Target is where the images go at the site.
type Target struct {
	// Apps is the add-on's value imageRegistry, such as harbor.example.org/kaas-catalog/.
	Apps string
	// Platform is the prefix of the platform's own images, such as harbor.example.org/library/.
	Platform string
	// Insecure pushes over http.
	Insecure bool
}

func (t Target) ref(e Entry) (name.Tag, error) {
	prefix := t.Apps
	image := e.Image
	if e.Platform {
		// As edgespray has it: the last part of the name alone.
		prefix, image = t.Platform, image[strings.LastIndex(image, "/")+1:]
	}
	if prefix == "" {
		return name.Tag{}, fmt.Errorf("no place is given for %s", e.Image)
	}
	options := []name.Option{name.StrictValidation}
	if t.Insecure {
		options = append(options, name.Insecure)
	}
	return name.NewTag(strings.TrimSuffix(prefix, "/")+"/"+image, options...)
}

// Load pushes a bundle's images to the site's registry, each under its own name and tag. It first looks through the
// whole bundle: nothing is pushed of one that is damaged, or in which an image is not the one listed.
func Load(ctx context.Context, dir string, to Target, log func(string), options ...remote.Option) error {
	list, err := Read(dir)
	if err != nil {
		return err
	}
	path, err := layout.FromPath(filepath.Join(dir, imageDir))
	if err != nil {
		return err
	}
	index, err := path.ImageIndex()
	if err != nil {
		return err
	}
	refs := make([]name.Tag, len(list.Images))
	var errs []error
	for i, e := range list.Images {
		if refs[i], err = to.ref(e); err != nil {
			errs = append(errs, err)
		} else if err := check(path, e.Digest, map[string]bool{}); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", e.Image, err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	options = append(options, remote.WithContext(ctx))
	for i, e := range list.Images {
		log(fmt.Sprintf("%d of %d: %s", i+1, len(list.Images), refs[i]))
		hash, err := v1.NewHash(e.Digest)
		if err != nil {
			return err
		}
		if child, err := index.ImageIndex(hash); err == nil {
			if err := remote.WriteIndex(refs[i], child, options...); err != nil {
				return fmt.Errorf("%s: %w", refs[i], err)
			}
			continue
		}
		image, err := index.Image(hash)
		if err != nil {
			return err
		}
		if err := remote.Write(refs[i], image, options...); err != nil {
			return fmt.Errorf("%s: %w", refs[i], err)
		}
	}
	return nil
}

// check reads the image, or the index, and everything it names, and says so when one is missing or is not what its
// digest says: a copy on a disk that was carried around can be damaged.
func check(path layout.Path, digest string, seen map[string]bool) error {
	if seen[digest] {
		return nil
	}
	seen[digest] = true
	hash, err := v1.NewHash(digest)
	if err != nil {
		return err
	}
	blob, err := path.Blob(hash)
	if err != nil {
		return fmt.Errorf("%s is not in the bundle: %w", digest, err)
	}
	defer blob.Close()
	// A manifest is small. Of anything larger only the digest counts.
	const manifestLimit = 4 << 20
	head := &bytes.Buffer{}
	sum := sha256.New()
	if _, err := io.Copy(io.MultiWriter(sum, head), io.LimitReader(blob, manifestLimit)); err != nil {
		return err
	}
	if _, err := io.Copy(sum, blob); err != nil {
		return err
	}
	if got := "sha256:" + hex.EncodeToString(sum.Sum(nil)); got != digest {
		return fmt.Errorf("%s is damaged: it is %s", digest, got)
	}
	manifest := struct {
		Manifests []v1.Descriptor `json:"manifests"`
		Config    *v1.Descriptor  `json:"config"`
		Layers    []v1.Descriptor `json:"layers"`
	}{}
	// A layer or a configuration is no manifest, and names nothing.
	if head.Len() == manifestLimit || json.Unmarshal(head.Bytes(), &manifest) != nil {
		return nil
	}
	children := append(manifest.Manifests, manifest.Layers...)
	if manifest.Config != nil && len(manifest.Layers) > 0 {
		children = append(children, *manifest.Config)
	}
	for _, child := range children {
		if child.Digest.Hex == "" {
			continue
		}
		if err := check(path, child.Digest.String(), seen); err != nil {
			return err
		}
	}
	return nil
}
