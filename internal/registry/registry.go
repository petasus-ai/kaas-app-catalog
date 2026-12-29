// Package registry puts a site's registry before the catalog's images. The repository names
// each image at its own registry (quay.io/edgestack/postgres, docker.gitea.com/gitea); a site
// mirrors them all under one prefix, such as its Harbor's project kaas-catalog, and names the
// prefix once, in the add-on's value imageRegistry. The import writes it into each chart's
// values.yaml before the chart goes into the App Store, so the app pulls from the mirror
// whether a user installs it or a stack does, and sync-templates fills ${IMAGE_REGISTRY} with
// it.
//
// The images at docker.io keep their address (Kept): their licenses let nobody but their owners hand
// them out, so no site gets them mirrored.
package registry

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// prefixPattern is a registry host, its port and a path, ending with a slash: characters that
// need no quoting in YAML, whatever the style of the value they go into.
var prefixPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?(:[0-9]+)?(/[A-Za-z0-9._-]+)*/$`)

// Normalize checks the prefix and ends it with a slash. An empty one stays empty: the images
// come from their own registries.
func Normalize(prefix string) (string, error) {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return "", nil
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	if !prefixPattern.MatchString(prefix) {
		return "", fmt.Errorf("%q is not a registry and path, such as harbor.example:32443/kaas-catalog/", prefix)
	}
	return prefix, nil
}

// Kept says whether the image, or the registry, stays at its own address whatever the prefix: one at
// docker.io. The catalog names an image of Docker Hub at its copy, quay.io/petasus-ai/catalog, and
// at docker.io only when its license does not let others give it away
// (release/docker-hub-images.yaml).
func Kept(image string) bool {
	return image == dockerHub || strings.HasPrefix(image, dockerHub+"/")
}

const dockerHub = "docker.io"

// Values returns values.yaml with the prefix before the registry of each image but the Kept, and how
// many it changed. An image is a map with both registry and repository, as the catalog's charts and
// Gitea's give one. Nothing else of the file changes, its comments included: the console shows
// it to a user who installs the app.
//
// paths are the places of other values that begin with a registry (ImagePaths): a whole image, a
// repository with its registry in it, or a registry that an operator puts before its images.
func Values(data []byte, prefix string, paths ...string) ([]byte, int, error) {
	prefix, err := Normalize(prefix)
	if err != nil || prefix == "" {
		return data, 0, err
	}
	regs, err := registries(data, paths)
	if err != nil {
		return nil, 0, err
	}
	if len(regs) == 0 {
		return data, 0, nil
	}
	want := make([]string, len(regs))
	for i, n := range regs {
		if n.Value == "" {
			return nil, 0, fmt.Errorf("line %d: an image without a registry; name it, such as docker.io", n.Line)
		}
		if n.ShortTag() != "!!str" || n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
			return nil, 0, fmt.Errorf("line %d: the registry %q is not a one-line string", n.Line, n.Value)
		}
		want[i] = prefix + n.Value
	}

	// The prefix goes in where each value starts in the text, the last first, so the
	// places of the others stay as the parser gave them.
	lines := strings.SplitAfter(string(data), "\n")
	order := append([]*yaml.Node(nil), regs...)
	sort.Slice(order, func(i, j int) bool {
		if order[i].Line != order[j].Line {
			return order[i].Line > order[j].Line
		}
		return order[i].Column > order[j].Column
	})
	for _, n := range order {
		line := []rune(lines[n.Line-1])
		at := n.Column - 1
		if n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
			at++
		}
		if at > len(line) || !strings.HasPrefix(string(line[at:]), n.Value) {
			return nil, 0, fmt.Errorf("line %d: cannot find the registry %q in the text", n.Line, n.Value)
		}
		lines[n.Line-1] = string(line[:at]) + prefix + string(line[at:])
	}
	out := []byte(strings.Join(lines, ""))

	// The file read again has every registry prefixed, and nothing else changed.
	got, err := registries(out, paths)
	if err != nil {
		return nil, 0, fmt.Errorf("the values with the prefix: %w", err)
	}
	if len(got) != len(want) {
		return nil, 0, fmt.Errorf("the values with the prefix have %d images, not %d", len(got), len(want))
	}
	for i := range got {
		if got[i].Value != want[i] {
			return nil, 0, fmt.Errorf("line %d: the registry is %q with the prefix, not %q", got[i].Line, got[i].Value, want[i])
		}
	}
	return out, len(regs), nil
}

// registries are the value nodes of the registries of the images in values.yaml that the prefix goes
// before, in the order of the file.
func registries(data []byte, paths []string) ([]*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	var out []*yaml.Node
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.MappingNode {
			var reg *yaml.Node
			repo := false
			for i := 0; i+1 < len(n.Content); i += 2 {
				switch v := n.Content[i+1]; n.Content[i].Value {
				case "registry":
					if v.Kind == yaml.ScalarNode {
						reg = v
					}
				case "repository":
					repo = v.Kind == yaml.ScalarNode
				}
			}
			if reg != nil && repo {
				out = append(out, reg)
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(&doc)
	for _, p := range paths {
		n, err := at(&doc, p)
		if err != nil {
			return nil, err
		}
		for _, seen := range out {
			if seen == n {
				return nil, fmt.Errorf("%s: the path %s is of an image that has its registry apart, which needs no path", ImagePaths, p)
			}
		}
		if !hostPattern.MatchString(n.Value) {
			return nil, fmt.Errorf("line %d: %s, at %s, does not begin with a registry", n.Line, n.Value, p)
		}
		out = append(out, n)
	}
	moved := out[:0]
	for _, n := range out {
		if !Kept(n.Value) {
			moved = append(moved, n)
		}
	}
	return moved, nil
}

// ImagePaths, an annotation of a chart, lists the values that name a registry without being an
// image's map of registry, repository and tag, as many published charts have them: one path a
// line, keys and list indexes joined by slashes, such as trino/image/repository.
const ImagePaths = "catalog.petasus.io/image-paths"

// hostPattern is a value that begins with a registry's host: one with a dot or a port.
var hostPattern = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+(:[0-9]+)?(/|$)|^localhost(:[0-9]+)?(/|$)`)

// Paths reads ImagePaths from a chart's annotations.
func Paths(annotations map[string]string) []string {
	return strings.Fields(annotations[ImagePaths])
}

// at is the scalar at the path.
func at(doc *yaml.Node, p string) (*yaml.Node, error) {
	n := doc
	if n.Kind == yaml.DocumentNode && len(n.Content) == 1 {
		n = n.Content[0]
	}
	for _, key := range strings.Split(p, "/") {
		var next *yaml.Node
		switch n.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				if n.Content[i].Value == key {
					next = n.Content[i+1]
				}
			}
		case yaml.SequenceNode:
			if i, err := strconv.Atoi(key); err == nil && i >= 0 && i < len(n.Content) {
				next = n.Content[i]
			}
		}
		if next == nil {
			return nil, fmt.Errorf("%s: values.yaml has nothing at %s", ImagePaths, p)
		}
		n = next
	}
	if n.Kind != yaml.ScalarNode {
		return nil, fmt.Errorf("%s: %s is not one value", ImagePaths, p)
	}
	return n, nil
}

// Package returns the chart package (.tgz) with Values applied to the chart's own values.yaml,
// and how many registries it changed. A subchart's values.yaml stays: the chart sets the
// subchart's images in its own.
func Package(pkg []byte, prefix string) ([]byte, int, error) {
	prefix, err := Normalize(prefix)
	if err != nil || prefix == "" {
		return pkg, 0, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(pkg))
	if err != nil {
		return nil, 0, err
	}
	tr := tar.NewReader(zr)
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	zw.Header = zr.Header
	tw := tar.NewWriter(zw)
	paths, err := pathsOf(pkg)
	if err != nil {
		return nil, 0, err
	}
	changed, found := 0, false
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, 0, err
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			return nil, 0, err
		}
		if parts := strings.Split(path.Clean(h.Name), "/"); len(parts) == 2 && parts[1] == "values.yaml" {
			if found {
				return nil, 0, fmt.Errorf("the package has two charts' values.yaml")
			}
			found = true
			if body, changed, err = Values(body, prefix, paths...); err != nil {
				return nil, 0, fmt.Errorf("%s: %w", h.Name, err)
			}
			h.Size = int64(len(body))
		}
		if err := tw.WriteHeader(h); err != nil {
			return nil, 0, err
		}
		if _, err := tw.Write(body); err != nil {
			return nil, 0, err
		}
	}
	if !found {
		return nil, 0, fmt.Errorf("the package has no values.yaml")
	}
	if err := tw.Close(); err != nil {
		return nil, 0, err
	}
	if err := zw.Close(); err != nil {
		return nil, 0, err
	}
	return out.Bytes(), changed, nil
}

// pathsOf reads ImagePaths from the package's Chart.yaml.
func pathsOf(pkg []byte) ([]string, error) {
	zr, err := gzip.NewReader(bytes.NewReader(pkg))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if parts := strings.Split(path.Clean(h.Name), "/"); len(parts) != 2 || parts[1] != "Chart.yaml" {
			continue
		}
		var md struct {
			Annotations map[string]string `yaml:"annotations"`
		}
		if err := yaml.NewDecoder(tr).Decode(&md); err != nil {
			return nil, fmt.Errorf("%s: %w", h.Name, err)
		}
		return Paths(md.Annotations), nil
	}
}
