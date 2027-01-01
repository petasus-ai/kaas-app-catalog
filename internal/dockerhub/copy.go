package dockerhub

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
)

// Exists says whether the registry has the image. Without a login (authn.Anonymous) it says whether
// a cluster can pull it.
func Exists(ctx context.Context, image string, auth remote.Option) (bool, error) {
	ref, err := name.ParseReference(image, name.StrictValidation)
	if err != nil {
		return false, err
	}
	_, err = remote.Head(ref, auth, remote.WithContext(ctx))
	var refused *transport.Error
	if errors.As(err, &refused) {
		switch refused.StatusCode {
		// quay.io answers 401 both for a private repository and for one that is not there.
		case http.StatusNotFound, http.StatusUnauthorized, http.StatusForbidden:
			return false, nil
		}
	}
	return err == nil, err
}

// Run copies the image for linux/amd64 and linux/arm64, those of the two that it has. The images stay as
// they are, digest and all; the index over them is new, without the other platforms: a cluster does
// not need them, and Windows' layers have a license of their own.
func (c Copy) Run(ctx context.Context) error {
	to, err := name.ParseReference(c.To, name.StrictValidation)
	if err != nil {
		return err
	}
	img, idx, err := c.read(ctx)
	if err != nil {
		return err
	}
	opts := options(ctx)
	if idx == nil {
		return remote.Write(to, img, opts...)
	}
	return remote.WriteIndex(to, idx, opts...)
}

// Digest is the one that the copy has, or will have once it is made.
func (c Copy) Digest(ctx context.Context) (string, error) {
	img, idx, err := c.read(ctx)
	if err != nil {
		return "", err
	}
	var d v1.Hash
	if idx == nil {
		d, err = img.Digest()
	} else {
		d, err = idx.Digest()
	}
	return d.String(), err
}

func options(ctx context.Context) []remote.Option {
	return []remote.Option{remote.WithContext(ctx), remote.WithAuthFromKeychain(authn.DefaultKeychain)}
}

// read gives what the copy is made of: an image, or an index over those for the wanted platforms.
func (c Copy) read(ctx context.Context) (v1.Image, v1.ImageIndex, error) {
	from, err := name.ParseReference(c.From, name.StrictValidation)
	if err != nil {
		return nil, nil, err
	}
	desc, err := remote.Get(from, options(ctx)...)
	if err != nil {
		return nil, nil, err
	}
	if !desc.MediaType.IsIndex() {
		img, err := desc.Image()
		return img, nil, err
	}
	idx, err := desc.ImageIndex()
	if err != nil {
		return nil, nil, err
	}
	idx = mutate.RemoveManifests(idx, func(d v1.Descriptor) bool { return !wanted(d.Platform) })
	m, err := idx.IndexManifest()
	if err != nil {
		return nil, nil, err
	}
	if len(m.Manifests) == 0 {
		return nil, nil, fmt.Errorf("%s has no image for linux/amd64 or linux/arm64", c.From)
	}
	return nil, idx, nil
}

func wanted(p *v1.Platform) bool {
	return p != nil && p.OS == "linux" && (p.Architecture == "amd64" || p.Architecture == "arm64")
}
