// Package dockerhub reads release/docker-hub-images.yaml: the images of Docker Hub that the catalog
// uses, the license of each, and whether the catalog keeps a copy of it at quay.io.
package dockerhub

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"sigs.k8s.io/yaml"
)

const (
	// Host is Docker Hub's, as the charts name it.
	Host = "docker.io/"
	// Home is what the copies have before their repository at Docker Hub.
	Home = "quay.io/petasus-ai/catalog/"
	// File is the list, from the repository's top.
	File = "release/docker-hub-images.yaml"
)

// Image is what the list says of a repository, or of one tag of it.
type Image struct {
	Copy    bool     `json:"copy"`
	License string   `json:"license"`
	Source  string   `json:"source"`
	Why     string   `json:"why,omitempty"`
	Tags    []string `json:"tags,omitempty"`
}

// List is the file.
type List struct {
	Images map[string]Image `json:"images"`
}

// Load reads the list of the repository at root.
func Load(root string) (*List, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(File)))
	if err != nil {
		return nil, err
	}
	l := &List{}
	if err := yaml.UnmarshalStrict(data, l); err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	for name, img := range l.Images {
		if img.License == "" || !strings.HasPrefix(img.Source, "https://") {
			return nil, fmt.Errorf("%s: %s needs a license and the address of its source", File, name)
		}
		if !img.Copy && img.Why == "" {
			return nil, fmt.Errorf("%s: %s is not copied and does not say why", File, name)
		}
	}
	return l, nil
}

// For is the key and the entry of the image of the repository and tag: the tag's own, or else the
// repository's.
func (l *List) For(repository, tag string) (string, Image, bool) {
	for _, key := range []string{repository + ":" + tag, repository} {
		if img, ok := l.Images[key]; ok {
			return key, img, true
		}
	}
	return "", Image{}, false
}

// Copy is an image to copy, and where to.
type Copy struct{ From, To string }

// Copies are the copies the catalog needs: those that images names at Home, and those of the
// list's own tags. It refuses an image the list does not let it copy.
func (l *List) Copies(images []string) ([]Copy, error) {
	to := map[string]bool{}
	for _, img := range images {
		name, ok := strings.CutPrefix(img, Home)
		if !ok {
			continue
		}
		repository, tag, ok := strings.Cut(name, ":")
		if !ok || tag == "" || strings.Contains(tag, "@") {
			return nil, fmt.Errorf("%s: a copy is named by its tag", img)
		}
		if _, entry, ok := l.For(repository, tag); !ok || !entry.Copy {
			return nil, fmt.Errorf("%s: %s does not let the catalog copy it", img, File)
		}
		to[name] = true
	}
	for repository, entry := range l.Images {
		for _, tag := range entry.Tags {
			if !entry.Copy {
				return nil, fmt.Errorf("%s: %s has tags to copy and is not copied", File, repository)
			}
			to[repository+":"+tag] = true
		}
	}
	out := make([]Copy, 0, len(to))
	for name := range to {
		out = append(out, Copy{From: Host + name, To: Home + name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].To < out[j].To })
	return out, nil
}
