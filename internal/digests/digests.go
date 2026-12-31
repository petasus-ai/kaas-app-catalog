// Package digests reads and writes release/image-digests.yaml: the digest of each image the catalog
// names by its tag. A tag can be moved to another image, and a digest cannot.
//
// The charts name tags alone. A site's mirror may push fewer platforms than an image has, and its
// index then has another digest: a pod that asked the mirror for the first one would get nothing.
// So the file says what each tag has to be, a site can copy the image by its digest (images.yaml of the
// add-on's chart), and the check of hack/images finds a tag that was moved.
package digests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"sigs.k8s.io/yaml"
)

const (
	// File is the list, from the repository's top.
	File = "release/image-digests.yaml"
	// RebuiltFile lists the images that have no digest there, by hand.
	RebuiltFile = "release/rebuilt-images.yaml"
	// Own is what the images begin with that this repository's workflows publish once a branch is
	// pushed. They alone may be without a digest until then.
	Own = "quay.io/petasus-ai/"
)

var pattern = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

// ErrNotThere is an image that its registry does not have, or not without a login.
var ErrNotThere = errors.New("the registry does not have it")

// List maps an image, by its tag, to its digest: that of the index where there are several platforms.
type List map[string]string

type file struct {
	Images List `json:"images"`
}

// Load reads the list of the repository at root.
func Load(root string) (List, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(File)))
	if errors.Is(err, os.ErrNotExist) {
		return List{}, nil
	}
	if err != nil {
		return nil, err
	}
	f := file{}
	if err := yaml.UnmarshalStrict(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	for image, digest := range f.Images {
		if !pattern.MatchString(digest) {
			return nil, fmt.Errorf("%s: %s has %q, which is no digest", File, image, digest)
		}
	}
	if f.Images == nil {
		f.Images = List{}
	}
	return f.Images, nil
}

// Rebuilt maps the repository of an image whose maker moves its tags all the time to the reason that it is taken by
// its tag all the same.
type Rebuilt map[string]string

// LoadRebuilt reads RebuiltFile of the repository at root.
func LoadRebuilt(root string) (Rebuilt, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(RebuiltFile)))
	if errors.Is(err, os.ErrNotExist) {
		return Rebuilt{}, nil
	}
	if err != nil {
		return nil, err
	}
	f := struct {
		Images Rebuilt `json:"images"`
	}{}
	if err := yaml.UnmarshalStrict(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", RebuiltFile, err)
	}
	for repository, why := range f.Images {
		if why == "" {
			return nil, fmt.Errorf("%s: %s does not say why", RebuiltFile, repository)
		}
	}
	return f.Images, nil
}

// Has says whether the image, named by its tag, is of one of the repositories.
func (r Rebuilt) Has(image string) bool {
	i := strings.LastIndex(image, ":")
	return i > 0 && !strings.Contains(image, "@") && r[image[:i]] != ""
}

// Split parts the images into those that have a digest and those that are rebuilt.
func (r Rebuilt) Split(images []string) (pinned, rebuilt []string) {
	for _, image := range images {
		if r.Has(image) {
			rebuilt = append(rebuilt, image)
		} else {
			pinned = append(pinned, image)
		}
	}
	return pinned, rebuilt
}

// There says of each image that its registry does not have.
func There(ctx context.Context, images []string, lookup Lookup) error {
	var errs []error
	for _, a := range ask(ctx, images, lookup) {
		if a.err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", a.image, a.err))
		}
	}
	return errors.Join(errs...)
}

// Marshal writes the list, with a header saying how it is made.
func (l List) Marshal() ([]byte, error) {
	data, err := yaml.Marshal(file{Images: l})
	if err != nil {
		return nil, err
	}
	header := "# The digest of each image the catalog names by its tag, as it was when the tag was first named here.\n" +
		"# make images adds those of new images and never changes one that is here: to take what a tag was\n" +
		"# moved to, once you know why it was, delete the line and run it again. make verify-digests asks the\n" +
		"# registries whether each tag still has its digest. The images of release/rebuilt-images.yaml have none.\n"
	return append([]byte(header), data...), nil
}

// Lookup asks a registry for the digest of an image, without a login, as a cluster does.
type Lookup func(ctx context.Context, image string) (string, error)

// Remote is the Lookup of the image's registry.
func Remote(ctx context.Context, image string) (string, error) {
	ref, err := name.ParseReference(image, name.StrictValidation)
	if err != nil {
		return "", err
	}
	desc, err := remote.Head(ref, remote.WithAuth(authn.Anonymous), remote.WithContext(ctx))
	var refused *transport.Error
	if errors.As(err, &refused) {
		switch refused.StatusCode {
		// quay.io answers 401 both for a private repository and for one that is not there.
		case http.StatusNotFound, http.StatusUnauthorized, http.StatusForbidden:
			return "", ErrNotThere
		}
	}
	if err != nil {
		return "", err
	}
	return desc.Digest.String(), nil
}

// Fill is the list of images: the digests of l, and those of lookup for the images it lacks. later
// are those of Own that are not published yet. An image that l has and images do not is left out.
func (l List) Fill(ctx context.Context, images []string, lookup Lookup) (list List, later []string, err error) {
	list = List{}
	var missing []string
	for _, image := range images {
		if digest, ok := l[image]; ok {
			list[image] = digest
		} else if _, digest, ok := strings.Cut(image, "@"); ok {
			list[image] = digest
		} else {
			missing = append(missing, image)
		}
	}
	var errs []error
	for _, a := range ask(ctx, missing, lookup) {
		switch {
		case errors.Is(a.err, ErrNotThere) && strings.HasPrefix(a.image, Own):
			later = append(later, a.image)
		case a.err != nil:
			errs = append(errs, fmt.Errorf("%s: %w", a.image, a.err))
		default:
			list[a.image] = a.digest
		}
	}
	return list, later, errors.Join(errs...)
}

// Verify says of each image that has no digest in l, or another at its registry.
func (l List) Verify(ctx context.Context, images []string, lookup Lookup) error {
	var errs []error
	var tagged []string
	for _, image := range images {
		if l[image] == "" {
			errs = append(errs, fmt.Errorf("%s: no digest in %s: run make images", image, File))
		} else if !strings.Contains(image, "@") {
			tagged = append(tagged, image)
		}
	}
	for _, a := range ask(ctx, tagged, lookup) {
		if a.err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", a.image, a.err))
		} else if a.digest != l[a.image] {
			errs = append(errs, fmt.Errorf("%s: the tag was moved: it is %s, not %s", a.image, a.digest, l[a.image]))
		}
	}
	return errors.Join(errs...)
}

type answer struct {
	image, digest string
	err           error
}

// ask looks up the images, eight at a time, and gives the answers in the images' order.
func ask(ctx context.Context, images []string, lookup Lookup) []answer {
	images = append([]string(nil), images...)
	sort.Strings(images)
	out := make([]answer, len(images))
	slots := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, image := range images {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			digest, err := lookup(ctx, image)
			out[i] = answer{image, digest, err}
		}()
	}
	wg.Wait()
	return out
}
